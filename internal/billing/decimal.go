package billing

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

var decimalPattern = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.([0-9]*))?|\.([0-9]+))(?:[eE]([+-]?[0-9]+))?$`)

func (d Decimal) String() string {
	if d == "" {
		return "0"
	}
	return string(d)
}

func (d Decimal) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.String())
}

func (d *Decimal) UnmarshalJSON(data []byte) error {
	var value string
	if data = bytes.TrimSpace(data); len(data) > 0 && data[0] == '"' {
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
	} else {
		var number json.Number
		if err := json.Unmarshal(data, &number); err != nil {
			return err
		}
		value = number.String()
	}
	parts := decimalPattern.FindStringSubmatch(value)
	if parts == nil {
		return fmt.Errorf("invalid decimal %q", value)
	}
	scale := len(parts[1]) + len(parts[2])
	if parts[3] != "" {
		exponent, err := strconv.Atoi(parts[3])
		if err != nil || exponent < -1000 || exponent > 1000 {
			return fmt.Errorf("decimal exponent out of range")
		}
		scale = max(0, scale-exponent)
	}
	number, ok := new(big.Rat).SetString(value)
	if !ok {
		return fmt.Errorf("invalid decimal %q", value)
	}
	*d = Decimal(number.FloatString(scale))
	return nil
}

func addDecimal(a, b Decimal) Decimal {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	left, _ := new(big.Rat).SetString(string(a))
	right, _ := new(big.Rat).SetString(string(b))
	_, aFraction, _ := strings.Cut(string(a), ".")
	_, bFraction, _ := strings.Cut(string(b), ".")
	return Decimal(left.Add(left, right).FloatString(max(len(aFraction), len(bFraction))))
}

func (c *Cost) add(money, bonus Decimal) {
	c.Money = addDecimal(c.Money, money)
	c.Bonus = addDecimal(c.Bonus, bonus)
	c.Total = addDecimal(c.Money, c.Bonus)
}
