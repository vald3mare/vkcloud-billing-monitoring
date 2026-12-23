package config

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"cloud-manager/internal/calendar"
	"cloud-manager/internal/monitoring"
)

type Duration time.Duration

type Schedule struct {
	Interval Duration `json:"interval"`
	Timeout  Duration `json:"timeout"`
}

type Calendar struct {
	Timezone  string              `json:"timezone"`
	Holidays  []string            `json:"holidays"`
	Workdays  []string            `json:"workdays"`
	WorkHours *calendar.WorkHours `json:"work_hours,omitempty"`
}

type Instances struct {
	Enabled      bool                          `json:"enabled"`
	DryRun       bool                          `json:"dry_run"`
	ManagementID string                        `json:"management_id"`
	ServerIDs    []string                      `json:"server_ids"`
	WorkHours    map[string]calendar.WorkHours `json:"work_hours,omitempty"`
	Schedule     Schedule                      `json:"schedule"`
}

type Metrics struct {
	Enabled   bool               `json:"enabled"`
	Endpoint  string             `json:"endpoint"`
	Schedule  Schedule           `json:"schedule"`
	Lookback  Duration           `json:"lookback"`
	Step      Duration           `json:"step"`
	OutputDir string             `json:"output_dir"`
	Queries   []monitoring.Query `json:"queries"`
}

type Billing struct {
	Enabled    bool     `json:"enabled"`
	ProjectPID string   `json:"project_pid"`
	Schedule   Schedule `json:"schedule"`
	OutputDir  string   `json:"output_dir"`
}

type Reports struct {
	OutputDir string `json:"output_dir"`
}

type Config struct {
	Calendar  Calendar  `json:"calendar"`
	Instances Instances `json:"instances"`
	Metrics   Metrics   `json:"metrics"`
	Billing   Billing   `json:"billing"`
	Reports   *Reports  `json:"reports,omitempty"`
}

func Load(path string) (Config, error) {
	cfg, err := load(path)
	if err != nil {
		return Config{}, err
	}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func LoadBilling(path string) (Config, error) {
	cfg, err := load(path)
	if err != nil {
		return Config{}, err
	}
	if err := cfg.Billing.validate(); err != nil {
		return Config{}, err
	}
	if err := cfg.Reports.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func load(path string) (Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return Config{}, err
	}
	defer file.Close()
	cfg := Config{
		Calendar: Calendar{Timezone: "Europe/Moscow"},
		Instances: Instances{
			DryRun: true,
			Schedule: Schedule{
				Interval: Duration(5 * time.Minute),
				Timeout:  Duration(2 * time.Minute),
			},
		},
		Metrics: Metrics{
			Schedule: Schedule{
				Interval: Duration(time.Hour),
				Timeout:  Duration(3 * time.Minute),
			},
			Lookback:  Duration(2 * time.Hour),
			Step:      Duration(time.Minute),
			OutputDir: "reports",
		},
		Billing: Billing{
			Schedule:  Schedule{Interval: Duration(24 * time.Hour), Timeout: Duration(5 * time.Minute)},
			OutputDir: "reports/billing",
		},
	}
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return Config{}, fmt.Errorf("config must contain exactly one JSON object")
	}
	return cfg, nil
}
