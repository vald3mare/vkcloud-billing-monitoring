package reporting

import (
	"cloud-manager/internal/billing"
	"cloud-manager/internal/reporting"
)

func billingSheet(report billing.Report) reporting.Sheet {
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
	period := "Закрытый период"
	if !report.Monthly && !report.Weekly {
		period = "Текущий месяц, на дату выгрузки"
	}
	sheet.Footer = [][]any{
		totalRow("Итого по проекту", report.Total),
		totalRow("Непривязанные расходы", report.Unattributed.Cost),
		{"Проект", report.ProjectPID},
		{period, report.Period.DateFrom + " — " + report.Period.DateTo, report.Period.Timezone},
	}
	return sheet
}

func totalRow(label string, cost billing.Cost) []any {
	return []any{nil, label, nil, decimalCell(cost.Money), decimalCell(cost.Bonus), decimalCell(cost.Total)}
}

func decimalCell(amount billing.Decimal) any {
	return reporting.DecimalCell(amount.String())
}
