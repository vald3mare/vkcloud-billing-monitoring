package scheduler

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

type testJob func(context.Context) error

func (j testJob) Run(ctx context.Context) error { return j(ctx) }
func TestRunOnceContinuesOnFailure(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	called := false
	s, err := NewScheduler(logger,
		Registration{Name: "fail", Interval: time.Second, Timeout: time.Second, Job: testJob(func(context.Context) error { return errors.New("failed") })},
		Registration{Name: "ok", Interval: time.Second, Timeout: time.Second, Job: testJob(func(context.Context) error { called = true; return nil })},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RunOnce(context.Background()); err == nil || !called {
		t.Fatal("second job must run even after error")
	}
}
func TestRunStopsAndDoesNotOverlap(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	var active atomic.Int32
	started := make(chan struct{}, 1)
	job := testJob(func(ctx context.Context) error {
		if active.Add(1) != 1 {
			t.Error("overlapping execution")
		}
		defer active.Add(-1)
		select {
		case started <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return ctx.Err()
	})
	s, err := NewScheduler(logger, Registration{Name: "job", Interval: time.Millisecond, Timeout: time.Second, Job: job})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("job didn't start immediately")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("scheduler did not stop")
	}
}
