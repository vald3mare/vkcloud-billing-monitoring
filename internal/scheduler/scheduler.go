package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

type Scheduler interface {
	Run(ctx context.Context)
	RunOnce(ctx context.Context) error
}

type Job interface {
	Run(ctx context.Context) error
}

type Registration struct {
	Name     string
	Interval time.Duration
	Timeout  time.Duration
	Job      Job
}

type scheduler struct {
	logger *slog.Logger
	jobs   []Registration
}

func NewScheduler(logger *slog.Logger, jobs ...Registration) (Scheduler, error) {
	if len(jobs) == 0 {
		return nil, errors.New("no enabled jobs")
	}
	for _, job := range jobs {
		if job.Name == "" || job.Job == nil || job.Interval <= 0 || job.Timeout <= 0 {
			return nil, fmt.Errorf("invalid job registration: %q", job.Name)
		}
	}
	return &scheduler{logger: logger, jobs: append([]Registration(nil), jobs...)}, nil
}
