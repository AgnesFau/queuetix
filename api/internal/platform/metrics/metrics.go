package metrics

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const scrapeTimeout = 5 * time.Second

var DefaultBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.2, 0.3, 0.5, 1, 2.5, 5, 10}

type Sample struct {
	Labels []string
	Value  float64
}

type collector interface {
	write(ctx context.Context, w *bufio.Writer) error
}

type Registry struct {
	mu         sync.Mutex
	names      map[string]bool
	collectors []collector
	log        *slog.Logger
}

func NewRegistry(log *slog.Logger) *Registry {
	return &Registry{names: map[string]bool{}, log: log}
}

func (r *Registry) add(name string, c collector) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.names[name] {
		panic("metrics: duplicate metric " + name)
	}
	r.names[name] = true
	r.collectors = append(r.collectors, c)
}

func (r *Registry) Counter(name, help string, labels ...string) *Counter {
	c := &Counter{family: newFamily(name, help, "counter", labels)}
	r.add(name, c)
	return c
}

func (r *Registry) Gauge(name, help string, labels ...string) *Gauge {
	g := &Gauge{family: newFamily(name, help, "gauge", labels)}
	r.add(name, g)
	return g
}

func (r *Registry) Histogram(name, help string, buckets []float64, labels ...string) *Histogram {
	if !slices.IsSorted(buckets) || len(buckets) == 0 {
		panic("metrics: buckets of " + name + " must be sorted and not empty")
	}
	h := &Histogram{family: newFamily(name, help, "histogram", labels), buckets: slices.Clone(buckets)}
	r.add(name, h)
	return h
}

func (r *Registry) GaugeFunc(name, help string, labels []string, fn func(ctx context.Context) ([]Sample, error)) {
	r.add(name, &gaugeFunc{family: newFamily(name, help, "gauge", labels), fn: fn})
}

func (r *Registry) Write(ctx context.Context, w io.Writer) {
	r.mu.Lock()
	collectors := slices.Clone(r.collectors)
	r.mu.Unlock()

	bw := bufio.NewWriter(w)
	for _, c := range collectors {
		if err := c.write(ctx, bw); err != nil && r.log != nil {
			r.log.ErrorContext(ctx, "metric collection failed", "err", err)
		}
	}
	_ = bw.Flush()
}

func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), scrapeTimeout)
		defer cancel()
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		r.Write(ctx, w)
	})
}

func NewServer(port int, reg *Registry) *http.Server {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", reg.Handler())
	return &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
}

type family struct {
	name   string
	help   string
	kind   string
	labels []string
}

func newFamily(name, help, kind string, labels []string) family {
	return family{name: name, help: help, kind: kind, labels: slices.Clone(labels)}
}

func (f family) header(w *bufio.Writer) {
	_, _ = fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", f.name, escapeHelp(f.help), f.name, f.kind)
}

func (f family) checkValues(values []string) {
	if len(values) != len(f.labels) {
		panic(fmt.Sprintf("metrics: %s wants %d label values, got %d", f.name, len(f.labels), len(values)))
	}
}

func (f family) sample(w *bufio.Writer, suffix string, values []string, extra string, v float64) {
	var b strings.Builder
	b.WriteString(f.name)
	b.WriteString(suffix)
	if len(values) > 0 || extra != "" {
		b.WriteByte('{')
		for i, name := range f.labels {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(name)
			b.WriteString(`="`)
			b.WriteString(escapeLabel(values[i]))
			b.WriteByte('"')
		}
		if extra != "" {
			if len(values) > 0 {
				b.WriteByte(',')
			}
			b.WriteString(extra)
		}
		b.WriteByte('}')
	}
	b.WriteByte(' ')
	b.WriteString(formatFloat(v))
	b.WriteByte('\n')
	_, _ = w.WriteString(b.String())
}

func key(values []string) string { return strings.Join(values, "\xff") }

type series[T any] struct {
	mu   sync.Mutex
	data map[string]*T
	keys map[string][]string
}

func (s *series[T]) get(values []string, init func() *T) *T {
	k := key(values)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		s.data = map[string]*T{}
		s.keys = map[string][]string{}
	}
	v, ok := s.data[k]
	if !ok {
		v = init()
		s.data[k] = v
		s.keys[k] = slices.Clone(values)
	}
	return v
}

func (s *series[T]) each(fn func(values []string, v *T)) {
	s.mu.Lock()
	ks := make([]string, 0, len(s.data))
	for k := range s.data {
		ks = append(ks, k)
	}
	slices.Sort(ks)
	type entry struct {
		values []string
		v      *T
	}
	entries := make([]entry, len(ks))
	for i, k := range ks {
		entries[i] = entry{s.keys[k], s.data[k]}
	}
	s.mu.Unlock()
	for _, e := range entries {
		fn(e.values, e.v)
	}
}

type value struct {
	mu sync.Mutex
	v  float64
}

func (v *value) add(d float64) {
	v.mu.Lock()
	v.v += d
	v.mu.Unlock()
}

func (v *value) set(x float64) {
	v.mu.Lock()
	v.v = x
	v.mu.Unlock()
}

func (v *value) load() float64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.v
}

type Counter struct {
	family
	s series[value]
}

func (c *Counter) Add(d float64, values ...string) {
	if d < 0 {
		panic("metrics: counter " + c.name + " cannot decrease")
	}
	c.checkValues(values)
	c.s.get(values, func() *value { return &value{} }).add(d)
}

func (c *Counter) Inc(values ...string) { c.Add(1, values...) }

func (c *Counter) write(_ context.Context, w *bufio.Writer) error {
	c.header(w)
	c.s.each(func(values []string, v *value) { c.sample(w, "", values, "", v.load()) })
	return nil
}

type Gauge struct {
	family
	s series[value]
}

func (g *Gauge) Set(x float64, values ...string) {
	g.checkValues(values)
	g.s.get(values, func() *value { return &value{} }).set(x)
}

func (g *Gauge) Add(d float64, values ...string) {
	g.checkValues(values)
	g.s.get(values, func() *value { return &value{} }).add(d)
}

func (g *Gauge) write(_ context.Context, w *bufio.Writer) error {
	g.header(w)
	g.s.each(func(values []string, v *value) { g.sample(w, "", values, "", v.load()) })
	return nil
}

type histogramValue struct {
	mu     sync.Mutex
	counts []uint64
	sum    float64
	count  uint64
}

type Histogram struct {
	family
	buckets []float64
	s       series[histogramValue]
}

func (h *Histogram) Observe(x float64, values ...string) {
	h.checkValues(values)
	hv := h.s.get(values, func() *histogramValue {
		return &histogramValue{counts: make([]uint64, len(h.buckets))}
	})
	i, _ := slices.BinarySearch(h.buckets, x)
	hv.mu.Lock()
	if i < len(hv.counts) {
		hv.counts[i]++
	}
	hv.sum += x
	hv.count++
	hv.mu.Unlock()
}

func (h *Histogram) write(_ context.Context, w *bufio.Writer) error {
	h.header(w)
	h.s.each(func(values []string, hv *histogramValue) {
		hv.mu.Lock()
		counts := slices.Clone(hv.counts)
		sum, count := hv.sum, hv.count
		hv.mu.Unlock()

		var cumulative uint64
		for i, b := range h.buckets {
			cumulative += counts[i]
			h.sample(w, "_bucket", values, `le="`+formatFloat(b)+`"`, float64(cumulative))
		}
		h.sample(w, "_bucket", values, `le="+Inf"`, float64(count))
		h.sample(w, "_sum", values, "", sum)
		h.sample(w, "_count", values, "", float64(count))
	})
	return nil
}

type gaugeFunc struct {
	family
	fn func(ctx context.Context) ([]Sample, error)
}

func (g *gaugeFunc) write(ctx context.Context, w *bufio.Writer) error {
	samples, err := g.fn(ctx)
	if err != nil {
		return fmt.Errorf("%s: %w", g.name, err)
	}
	g.header(w)
	slices.SortFunc(samples, func(a, b Sample) int { return strings.Compare(key(a.Labels), key(b.Labels)) })
	for _, s := range samples {
		g.checkValues(s.Labels)
		g.sample(w, "", s.Labels, "", s.Value)
	}
	return nil
}

func formatFloat(v float64) string {
	switch {
	case math.IsInf(v, 1):
		return "+Inf"
	case math.IsInf(v, -1):
		return "-Inf"
	case math.IsNaN(v):
		return "NaN"
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func escapeHelp(s string) string {
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`).Replace(s)
}

func escapeLabel(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(strings.ToValidUTF8(s, "\uFFFD"))
}
