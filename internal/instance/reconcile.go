package instance

import (
	"context"
	"errors"
	"fmt"
	"time"
)

func (c *controller) Run(ctx context.Context) error {
	return c.runAt(ctx, time.Now())
}

func (c *controller) runAt(ctx context.Context, now time.Time) error {
	var failures []error
	for _, id := range c.ids {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		if err := c.reconcile(ctx, id, c.calendar.IsWorkingTimeFor(id, now)); err != nil {
			failures = append(failures, fmt.Errorf("server %s: %w", id, err))
		}
	}
	return errors.Join(failures...)
}

func (c *controller) reconcile(ctx context.Context, id string, workingTime bool) error {
	server, err := c.provider.Get(ctx, id)
	if err != nil {
		return fmt.Errorf("get state: %w", err)
	}
	if server.ID != id {
		return fmt.Errorf("unexpected server ID %q", server.ID)
	}
	operation := decide(server, workingTime)
	if operation == noAction {
		if server.Status != StatusActive && server.Status != StatusShutoff || server.TaskState != "" {
			c.logger.Warn("server state not stable; skipping", "id", id, "status", server.Status, "task_state", server.TaskState)
		} else {
			c.logger.Debug("desired state reached", "id", id, "status", server.Status)
		}
		return nil
	}

	if c.dryRun {
		c.logger.Info("dry run: planned action", "id", id, "name", server.Name, "action", operation)
		return nil
	}

	switch operation {
	case start:
		err = c.provider.Start(ctx, id)
	case stop:
		err = c.provider.Stop(ctx, id)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	c.logger.Info("cloud accepted action", "id", id, "name", server.Name, "action", operation)
	return nil
}
