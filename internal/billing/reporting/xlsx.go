package reporting

import (
	"context"
	"io"
	"math/big"
	"strconv"
	"strings"

	"cloud-manager/internal/billing"
	"cloud-manager/internal/reporting"
)

func writeXLSX(ctx context.Context, output io.Writer, report billing.Report) error {
	sheet := reporting.Sheet{Name: "Биллинг", Columns: []reporting.Column{
		{Header: "vm_uuid", Width: 40}, {Header: "name", Width: 32}, {Header: "absent_from_nova", Width: 21},
		{Header: "money", Width: 22, Decimal: true}, {Header: "bonus", Width: 22, Decimal: true},
		{Header: "total", Width: 22, Decimal: true}, {Header: "compute_total", Width: 22, Decimal: true},
		{Header: "volume_total", Width: 22, Decimal: true}, {Header: "ip_total", Width: 22, Decimal: true},
		{Header: "other_total", Width: 22, Decimal: true},
	}}
	for _, vm := range report.VMs {
		sheet.Rows = append(sheet.Rows, []any{
			vm.ID, vm.Name, vm.Absent, decimalCell(vm.Cost.Money), decimalCell(vm.Cost.Bonus), decimalCell(vm.Cost.Total),
			decimalCell(vm.Categories["compute"].Total), decimalCell(vm.Categories["volume"].Total),
			decimalCell(vm.Categories["ip"].Total), decimalCell(vm.Categories["other"].Total),
		})
	}
	sheet.Footer = [][]any{
		totalRow("Итого по проекту", report.Total),
		totalRow("Непривязанные расходы", report.Unattributed.Cost),
		{"Проект", report.ProjectPID},
		{"Период", report.Period.DateFrom + " — " + report.Period.DateTo, report.Period.Timezone},
	}
	return reporting.WriteXLSX(ctx, output, sheet)
}

func totalRow(label string, cost billing.Cost) []any {
	return []any{nil, label, nil, decimalCell(cost.Money), decimalCell(cost.Bonus), decimalCell(cost.Total)}
}

func decimalCell(amount billing.Decimal) any {
	value, ok := new(big.Rat).SetString(amount.String())
	if !ok {
		return amount.String()
	}
	rounded := value.FloatString(2)
	digits := strings.Trim(strings.ReplaceAll(rounded, ".", ""), "-0")
	number, err := strconv.ParseFloat(rounded, 64)
	if err != nil || len(digits) > 15 || strconv.FormatFloat(number, 'f', 2, 64) != rounded {
		return rounded
	}
	return number
}
