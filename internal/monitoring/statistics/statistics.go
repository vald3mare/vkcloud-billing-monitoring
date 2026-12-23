package statistics

type Summary struct {
	Min             *float64
	Max             *float64
	Avg             *float64
	Median          *float64
	P95             *float64
	Samples         int
	CoveragePercent float64
}
