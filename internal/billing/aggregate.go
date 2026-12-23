package billing

import (
	"cmp"
	"fmt"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"
)

var vmUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type resourceKey struct {
	kind string
	id   string
}

type spendingTotals struct {
	Spending
	details map[ChargeDetail]int
}

func aggregate(pid string, period Period, monthly bool, vms []VM, charges []Charge, links []ResourceLink, location *time.Location) (Report, error) {
	report := Report{ProjectPID: pid, Period: period, Monthly: monthly, VMs: make([]VMReport, 0, len(vms))}
	inventory := make(map[string]VMReport, len(vms))
	for _, vm := range vms {
		id := strings.ToLower(vm.ID)
		inventory[id] = VMReport{ID: id, Name: vm.Name}
	}
	for _, charge := range charges {
		id := charge.Detail.ResourceID
		if !isVMCharge(charge) {
			continue
		}
		id = strings.ToLower(id)
		vm, exists := inventory[id]
		if !exists {
			vm = VMReport{ID: id, Absent: true}
		}
		if vm.Absent && vm.Name == "" {
			vm.Name = cmp.Or(charge.Labels["resource_name"], charge.Labels["name"])
		}
		inventory[id] = vm
	}

	owners := make(map[resourceKey][]ResourceLink)
	for _, link := range links {
		link.VMID = strings.ToLower(link.VMID)
		if _, ok := inventory[link.VMID]; ok && !link.Since.IsZero() {
			key := keyFor(link.ResourceType, link.ResourceID)
			owners[key] = append(owners[key], link)
		}
	}
	totals := make(map[string]*spendingTotals, len(inventory))
	unattributed := newSpending()
	days := make(map[string]time.Time)
	for _, charge := range charges {
		day, ok := days[charge.Day]
		if !ok {
			var err error
			day, err = time.ParseInLocation(dayLayout, charge.Day, location)
			if err != nil || charge.Day < period.DateFrom || charge.Day > period.DateTo {
				return Report{}, fmt.Errorf("billing charge date %q is outside the report period", charge.Day)
			}
			days[charge.Day] = day
		}
		report.Total.add(charge.Money, charge.Bonus)
		id := ownerFor(charge, day, owners)
		if id == "" {
			unattributed.add(charge)
			continue
		}
		total := totals[id]
		if total == nil {
			total = newSpending()
			totals[id] = total
		}
		total.add(charge)
	}

	report.Unattributed = unattributed.Spending
	for id, vm := range inventory {
		total := totals[id]
		if total == nil {
			total = newSpending()
		}
		vm.Spending = total.Spending
		report.VMs = append(report.VMs, vm)
	}
	slices.SortFunc(report.VMs, func(a, b VMReport) int { return cmp.Compare(a.ID, b.ID) })
	return report, nil
}

func ownerFor(charge Charge, day time.Time, owners map[resourceKey][]ResourceLink) string {
	id := charge.Detail.ResourceID
	if isVMCharge(charge) {
		return strings.ToLower(id)
	}
	if id == "" {
		return ""
	}
	var owner string
	for _, link := range owners[keyFor(charge.Detail.ResourceType, id)] {
		if link.Since.After(day) {
			continue
		}
		if owner != "" && owner != link.VMID {
			return ""
		}
		owner = link.VMID
	}
	return owner
}

func isVMCharge(charge Charge) bool {
	detail := charge.Detail
	return detail.ResourceType == "compute" && (detail.ServiceCode == "" || detail.ServiceCode == "ias") &&
		vmUUID.MatchString(detail.ResourceID)
}

func keyFor(resourceType, id string) resourceKey {
	if Category(resourceType) == "ip" {
		resourceType = "floating_ip"
	}
	return resourceKey{resourceType, normalizeResourceID(id)}
}

func Category(resourceType string) string {
	switch resourceType {
	case "compute":
		return "compute"
	case "volume":
		return "volume"
	case "ip_external", "floating_ip", "floatingip", "ip":
		return "ip"
	default:
		return "other"
	}
}

func normalizeResourceID(id string) string {
	if ip, err := netip.ParseAddr(id); err == nil {
		return ip.String()
	}
	if vmUUID.MatchString(id) {
		return strings.ToLower(id)
	}
	return id
}

func newSpending() *spendingTotals {
	return &spendingTotals{
		Spending: Spending{Categories: make(map[string]Cost), Expenses: []Expense{}},
		details:  make(map[ChargeDetail]int),
	}
}

func (s *spendingTotals) add(charge Charge) {
	s.Cost.add(charge.Money, charge.Bonus)
	category := Category(charge.Detail.ResourceType)
	cost := s.Categories[category]
	cost.add(charge.Money, charge.Bonus)
	s.Categories[category] = cost

	index, ok := s.details[charge.Detail]
	if !ok {
		index = len(s.Expenses)
		s.details[charge.Detail] = index
		s.Expenses = append(s.Expenses, Expense{ChargeDetail: charge.Detail})
	}
	expense := &s.Expenses[index]
	expense.Cost.add(charge.Money, charge.Bonus)
	if charge.Value != nil {
		value := *charge.Value
		if expense.Usage != nil {
			value = addDecimal(*expense.Usage, value)
		}
		expense.Usage = &value
	}
}
