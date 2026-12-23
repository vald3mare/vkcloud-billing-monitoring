package reporting

import (
	"math/big"
	"strconv"
	"strings"
)

func DecimalCell(amount string) any {
	value, ok := new(big.Rat).SetString(amount)
	if !ok {
		return amount
	}
	rounded := value.FloatString(2)
	digits := strings.Trim(strings.ReplaceAll(rounded, ".", ""), "-0")
	number, err := strconv.ParseFloat(rounded, 64)
	if err != nil || len(digits) > 15 || strconv.FormatFloat(number, 'f', 2, 64) != rounded {
		return rounded
	}
	return number
}
