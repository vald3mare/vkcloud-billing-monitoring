package billing

import (
	"context"
	"time"

	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring/history"
)

type Collector interface {
	Run(ctx context.Context) error
	RunMonth(ctx context.Context, month string) error
	RunWeek(ctx context.Context, week string) error
}

type Period struct {
	DateFrom string `json:"date_from"`
	DateTo   string `json:"date_to"`
	Timezone string `json:"timezone"`
}

type Decimal string

type Charge struct {
	Day    string
	Detail ChargeDetail
	Value  *Decimal
	Money  Decimal
	Bonus  Decimal
	Labels map[string]string
}

type ChargeDetail struct {
	ServiceCode     string  `json:"service_code,omitempty"`
	ServiceName     string  `json:"service_name,omitempty"`
	ResourceID      string  `json:"resource_id,omitempty"`
	ResourceType    string  `json:"resource_type,omitempty"`
	ResourceSubtype string  `json:"resource_subtype,omitempty"`
	ParameterCode   string  `json:"parameter_code,omitempty"`
	ParameterName   string  `json:"parameter_name,omitempty"`
	Unit            string  `json:"resource_unit,omitempty"`
	Price           Decimal `json:"resource_price,omitempty"`
	PriceUnit       string  `json:"resource_price_unit,omitempty"`
	PricePeriod     string  `json:"resource_price_period,omitempty"`
}

type VM = instance.InventoryVM

type ResourceLink struct {
	ResourceType string
	ResourceID   string
	VMID         string
	Since        time.Time
}

type Cost struct {
	Money Decimal `json:"money"`
	Bonus Decimal `json:"bonus"`
	Total Decimal `json:"total"`
}

type Expense struct {
	ChargeDetail
	Cost
	Usage *Decimal `json:"value"`
}

type Spending struct {
	Cost       Cost            `json:"cost"`
	Categories map[string]Cost `json:"categories"`
	Expenses   []Expense       `json:"expenses"`
}

type VMReport struct {
	ID     string `json:"vm_uuid"`
	Name   string `json:"name"`
	Absent bool   `json:"absent_from_nova"`
	Spending
	Monitoring *Monitoring `json:"monitoring,omitempty"`
}

type Report struct {
	ProjectPID    string     `json:"project_pid"`
	Period        Period     `json:"period"`
	Monthly       bool       `json:"monthly"`
	Weekly        bool       `json:"weekly,omitempty"`
	Total         Cost       `json:"total"`
	VMs           []VMReport `json:"vms"`
	Unattributed  Spending   `json:"unattributed"`
	ArchiveIssues []string   `json:"monitoring_archive_issues,omitempty"`
}

type Archive struct {
	directory string
	pid       string
}

func NewArchive(directory, pid string) *Archive {
	return &Archive{directory: directory, pid: pid}
}

type Monitoring = history.Summary
type MetricSummary = history.MetricSummary

type inventorySource interface {
	ListVMs(ctx context.Context) ([]VM, error)
	ResourceLinks(ctx context.Context, charges []Charge) ([]ResourceLink, error)
}

type chargeSource interface {
	Charges(ctx context.Context, pid string, period Period) ([]Charge, error)
}

type reportWriter interface {
	HasMonthly(month string) (bool, error)
	HasWeekly(start string) (bool, error)
	Write(ctx context.Context, report Report) error
}

type collector struct {
	inventory       inventorySource
	charges         chargeSource
	writer          reportWriter
	archiveDir      string
	pid             string
	location        *time.Location
	calendarReports bool
	legacyArchive   string
}

func NewCollector(inventory inventorySource, charges chargeSource, writer reportWriter, archiveDir, pid string, location *time.Location) Collector {
	return &collector{inventory: inventory, charges: charges, writer: writer, archiveDir: archiveDir, pid: pid, location: location}
}

func NewCalendarCollector(inventory inventorySource, charges chargeSource, writer reportWriter, archiveDir, legacyArchive, pid string, location *time.Location) Collector {
	return &collector{
		inventory: inventory, charges: charges, writer: writer, archiveDir: archiveDir,
		pid: pid, location: location, calendarReports: true, legacyArchive: legacyArchive,
	}
}
