package instance

import (
	"context"
	"log/slog"
	"time"
)

type Status string

const (
	StatusActive  Status = "ACTIVE"
	StatusShutoff Status = "SHUTOFF"
)

type Server struct {
	ID        string
	Name      string
	Status    Status
	TaskState string
}

type InventoryVM struct {
	ID        string
	Name      string
	Status    string
	Zone      string
	Flavor    string
	Addresses []string
	Shape     Flavor
	Protected bool
}

type Flavor struct {
	ID, Name                       string
	VCPUs, RAMMiB                  int
	DiskGiB, EphemeralGiB, SwapMiB int
	SpecsKnown, Specialized        bool
	ExtraSpecs                     map[string]string `json:"extra_specs"`
}

type Controller interface {
	Run(ctx context.Context) error
}

type serverProvider interface {
	Get(ctx context.Context, id string) (Server, error)
	Start(ctx context.Context, id string) error
	Stop(ctx context.Context, id string) error
}

type workingTimeCalendar interface {
	IsWorkingTimeFor(serverID string, now time.Time) bool
}

type controller struct {
	provider serverProvider
	calendar workingTimeCalendar
	ids      []string
	dryRun   bool
	logger   *slog.Logger
}

func NewController(provider serverProvider, calendar workingTimeCalendar, ids []string, dryRun bool, logger *slog.Logger) Controller {
	return &controller{
		provider: provider,
		calendar: calendar,
		ids:      append([]string(nil), ids...),
		dryRun:   dryRun,
		logger:   logger,
	}
}
