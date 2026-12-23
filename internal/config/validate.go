package config

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"cloud-manager/internal/calendar"
)

var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var billingPID = regexp.MustCompile(`^mcs[0-9A-Za-z]+$`)

func (c *Config) validate() error {
	if !c.Instances.Enabled && !c.Metrics.Enabled && !c.Billing.Enabled {
		return fmt.Errorf("enable at least one job")
	}
	if err := c.Reports.validate(); err != nil {
		return err
	}
	if c.Instances.Enabled {
		if err := c.Instances.validate(); err != nil {
			return err
		}
	}
	if c.Metrics.Enabled {
		if err := validateSchedule(c.Metrics.Schedule); err != nil {
			return fmt.Errorf("metrics.schedule: %w", err)
		}
		if c.Metrics.Endpoint == "" || c.Metrics.OutputDir == "" || len(c.Metrics.Queries) == 0 {
			return fmt.Errorf("metrics endpoint, output_dir and queries are required")
		}
		if c.Metrics.Step.Value() < time.Second || c.Metrics.Lookback < c.Metrics.Step {
			return fmt.Errorf("metrics lookback must be >= step (minimum 1s)")
		}
		seen := make(map[string]bool)
		for i, query := range c.Metrics.Queries {
			if strings.TrimSpace(query.Name) == "" || strings.TrimSpace(query.Expression) == "" || seen[query.Name] {
				return fmt.Errorf("metrics query names/expressions must be nonempty and names unique")
			}
			seen[query.Name] = true
			if query.Namespace == "" {
				c.Metrics.Queries[i].Namespace = "default"
			}
		}
	}
	if c.Billing.Enabled {
		return c.Billing.validate()
	}
	return nil
}

func (i *Instances) validate() error {
	if err := validateSchedule(i.Schedule); err != nil {
		return fmt.Errorf("instances.schedule: %w", err)
	}
	management := strings.ToLower(i.ManagementID)
	if !uuid.MatchString(management) {
		return fmt.Errorf("instances.management_id must be a VM UUID")
	}
	i.ManagementID = management
	seen := map[string]bool{management: true}
	if len(i.ServerIDs) == 0 {
		return fmt.Errorf("instances.server_ids allowlist is empty")
	}
	for index, original := range i.ServerIDs {
		id := strings.ToLower(original)
		if !uuid.MatchString(id) || seen[id] {
			return fmt.Errorf("invalid, duplicate or protected instance ID: %q", original)
		}
		seen[id] = true
		i.ServerIDs[index] = id
	}
	if len(i.WorkHours) == 0 {
		return nil
	}
	overrides := make(map[string]calendar.WorkHours, len(i.WorkHours))
	for original, hours := range i.WorkHours {
		id := strings.ToLower(original)
		if id == management || !seen[id] {
			return fmt.Errorf("instances.work_hours[%q] must reference a UUID in instances.server_ids", original)
		}
		if _, exists := overrides[id]; exists {
			return fmt.Errorf("duplicate instance UUID in instances.work_hours: %q", original)
		}
		if err := hours.Validate(); err != nil {
			return fmt.Errorf("instances.work_hours[%q]: %w", original, err)
		}
		overrides[id] = hours
	}
	i.WorkHours = overrides
	return nil
}

func (r *Reports) validate() error {
	if r != nil && strings.TrimSpace(r.OutputDir) == "" {
		return fmt.Errorf("reports.output_dir is required")
	}
	return nil
}

func (b Billing) validate() error {
	if !billingPID.MatchString(b.ProjectPID) {
		return fmt.Errorf("billing.project_pid must be a VK Cloud project PID starting with mcs")
	}
	if strings.TrimSpace(b.OutputDir) == "" {
		return fmt.Errorf("billing.output_dir is required")
	}
	if err := validateSchedule(b.Schedule); err != nil {
		return fmt.Errorf("billing.schedule: %w", err)
	}
	return nil
}

func validateSchedule(s Schedule) error {
	if s.Interval <= 0 || s.Timeout <= 0 {
		return fmt.Errorf("interval and timeout must be positive")
	}
	return nil
}
