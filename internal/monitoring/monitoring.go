package monitoring

import (
	"context"
	"log/slog"
	"time"

	"cloud-manager/internal/instance"
)

const (
	CPUUsagePercent     = "cpu-usage-percent"
	RAMUsagePercent     = "ram-usage-percent"
	RAMAvailablePercent = "ram-available-percent"
	SwapUsagePercent    = "swap-usage-percent"
)

type Collector interface {
	Run(ctx context.Context) error
}

type Query struct {
	Name       string `json:"name"`
	Namespace  string `json:"namespace"`
	Expression string `json:"expression"`
}

type RangeQuery struct {
	Query
	Start time.Time
	End   time.Time
	Step  time.Duration
}

type Sample struct {
	Timestamp float64 `json:"timestamp"`
	Value     string  `json:"value"`
}

type Series struct {
	Labels  map[string]string `json:"labels"`
	Values  []Sample          `json:"values"`
	Summary Summary           `json:"summary"`
}

type Summary struct {
	Min             *float64 `json:"min"`
	Max             *float64 `json:"max"`
	Avg             *float64 `json:"avg"`
	Median          *float64 `json:"median"`
	P95             *float64 `json:"p95"`
	Samples         int      `json:"samples"`
	CoveragePercent float64  `json:"coverage_percent"`
}

type Result struct {
	Query  Query    `json:"query"`
	Series []Series `json:"series"`
}

type Report struct {
	Start       time.Time              `json:"start"`
	End         time.Time              `json:"end"`
	Step        string                 `json:"step"`
	Results     []Result               `json:"results"`
	Inventory   []instance.InventoryVM `json:"inventory,omitempty"`
	InventoryAt *time.Time             `json:"inventory_at,omitempty"`
}

type metricSource interface {
	QueryRange(ctx context.Context, query RangeQuery) ([]Series, error)
}

type reportWriter interface {
	Write(ctx context.Context, report Report) (string, error)
}

type computeInventory interface {
	ComputeInventory(ctx context.Context) ([]instance.InventoryVM, []instance.Flavor, error)
}

type collector struct {
	source    metricSource
	writer    reportWriter
	queries   []Query
	lookback  time.Duration
	step      time.Duration
	logger    *slog.Logger
	inventory computeInventory
}

func NewCollector(source metricSource, writer reportWriter, queries []Query, lookback, step time.Duration, logger *slog.Logger) Collector {
	return newCollector(source, nil, writer, queries, lookback, step, logger)
}

func NewInventoryCollector(source metricSource, inventory computeInventory, writer reportWriter, queries []Query, lookback, step time.Duration, logger *slog.Logger) Collector {
	return newCollector(source, inventory, writer, queries, lookback, step, logger)
}

func newCollector(source metricSource, inventory computeInventory, writer reportWriter, queries []Query, lookback, step time.Duration, logger *slog.Logger) Collector {
	return &collector{
		source:    source,
		writer:    writer,
		queries:   append([]Query(nil), queries...),
		lookback:  lookback,
		step:      step,
		logger:    logger,
		inventory: inventory,
	}
}
