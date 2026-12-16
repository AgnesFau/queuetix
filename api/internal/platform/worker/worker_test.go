package worker

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func start(t *testing.T, grace time.Duration, jobs ...Job) (stop context.CancelFunc, done chan struct{}, logs *bytes.Buffer) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	logs, done = &bytes.Buffer{}, make(chan struct{})
	go func() {
		defer close(done)
		Run(ctx, slog.New(slog.NewJSONHandler(logs, nil)), grace, jobs...)
	}()
	return cancel, done, logs
}

func TestJobsRunOnTheirInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var fast, slow int
		stop, done, _ := start(t, time.Second,
			Job{"fast", time.Second, func(context.Context) (bool, error) { fast++; return false, nil }},
			Job{"slow", 5 * time.Second, func(context.Context) (bool, error) { slow++; return false, nil }},
		)
		time.Sleep(10*time.Second + time.Millisecond)
		stop()
		<-done
		if fast != 11 || slow != 3 {
			t.Fatalf("fast ran %d times, slow %d, want 11 and 3", fast, slow)
		}
	})
}

func TestJobRunsAgainWhileThereIsMore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		left := 5
		stop, done, _ := start(t, time.Second, Job{"drain", time.Hour, func(context.Context) (bool, error) {
			left--
			return left > 0, nil
		}})
		synctest.Wait()
		stop()
		<-done
		if left != 0 {
			t.Fatalf("%d left", left)
		}
	})
}

func TestFailingJobKeepsRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runs := 0
		stop, done, logs := start(t, time.Second, Job{"bad", time.Second, func(context.Context) (bool, error) {
			runs++
			if runs == 1 {
				panic("boom")
			}
			return true, errors.New("broken")
		}})
		time.Sleep(3*time.Second + time.Millisecond)
		stop()
		<-done
		if runs != 4 {
			t.Fatalf("ran %d times, want 4", runs)
		}
		if !strings.Contains(logs.String(), "boom") || strings.Count(logs.String(), "broken") != 3 {
			t.Fatalf("logs: %s", logs)
		}
	})
}

func TestShutdown(t *testing.T) {
	tests := []struct {
		name     string
		work     time.Duration
		finished bool
		took     time.Duration
	}{
		{"waits for the running job", 2 * time.Second, true, 2 * time.Second},
		{"cancels a job that takes too long", time.Hour, false, 5 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				finished, runs := false, 0
				stop, done, _ := start(t, 5*time.Second, Job{"long", time.Hour, func(ctx context.Context) (bool, error) {
					runs++
					select {
					case <-time.After(tt.work):
						finished = true
					case <-ctx.Done():
					}
					return true, nil
				}})
				synctest.Wait()
				begin := time.Now()
				stop()
				<-done
				if took := time.Since(begin); finished != tt.finished || took != tt.took || runs != 1 {
					t.Fatalf("finished = %t after %s in %d runs", finished, took, runs)
				}
			})
		})
	}
}
