package scheduler

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

func (s *scheduler) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, job := range s.jobs {
		wg.Add(1)
		go func(job Registration) {
			defer wg.Done()
			s.loop(ctx, job)
		}(job)
	}
	wg.Wait()
}

func (s *scheduler) RunOnce(ctx context.Context) error {
	var failures []error
	for _, job := range s.jobs {
		if err := s.execute(ctx, job); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", job.Name, err))
		}
	}
	return errors.Join(failures...)
}

func (s *scheduler) loop(ctx context.Context, job Registration) {
	for ctx.Err() == nil {
		_ = s.execute(ctx, job)
		timer := time.NewTimer(job.Interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (s *scheduler) execute(ctx context.Context, job Registration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	jobCtx, cancel := context.WithTimeout(ctx, job.Timeout)
	defer cancel()
	started := time.Now()
	err := job.Job.Run(jobCtx)
	if err != nil {
		s.logger.Error("job failed", "job", job.Name, "duration", time.Since(started), "error", err)
		return err
	}
	s.logger.Info("job completed", "job", job.Name, "duration", time.Since(started))
	return nil
}
