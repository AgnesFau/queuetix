package worker

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/AgnesFau/queuetix/api/internal/platform/logger"
)

type Job struct {
	Name  string
	Every time.Duration
	Run   func(ctx context.Context) (more bool, err error)
}

func Run(ctx context.Context, log *slog.Logger, grace time.Duration, jobs ...Job) {
	jobCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	stop := context.AfterFunc(ctx, func() { time.AfterFunc(grace, cancel) })
	defer stop()

	var wg sync.WaitGroup
	for _, job := range jobs {
		wg.Go(func() { loop(ctx, jobCtx, log, job) })
	}
	<-ctx.Done()
	wg.Wait()
}

func loop(ctx, jobCtx context.Context, log *slog.Logger, job Job) {
	ticker := time.NewTicker(job.Every)
	defer ticker.Stop()
	for {
		for ctx.Err() == nil && runOnce(jobCtx, log, job) {
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func runOnce(ctx context.Context, log *slog.Logger, job Job) (more bool) {
	ctx = logger.WithRequestID(ctx, rand.Text())
	defer func() {
		if v := recover(); v != nil {
			log.ErrorContext(ctx, "job panicked", "job", job.Name, "err", fmt.Sprint(v), "stack", string(debug.Stack()))
			more = false
		}
	}()
	more, err := job.Run(ctx)
	if err != nil {
		log.ErrorContext(ctx, "job failed", "job", job.Name, "err", err)
		return false
	}
	return more
}
