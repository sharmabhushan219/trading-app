// Package papertrading implements deterministic, offline cash-equity paper accounting.
// It has no broker connectivity and never submits real orders.
package papertrading

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Money is an integer number of paise. It avoids floating-point arithmetic in ledgers.
type Money int64

const PaisePerRupee Money = 100

func ParseMoney(value string) (Money, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, errors.New("money value is empty")
	}
	negative := strings.HasPrefix(value, "-")
	if negative {
		value = strings.TrimPrefix(value, "-")
	}
	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" {
		return 0, fmt.Errorf("invalid rupee amount %q", value)
	}
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid rupee amount: %w", err)
	}
	fraction := "00"
	if len(parts) == 2 {
		if len(parts[1]) > 2 {
			return 0, errors.New("money supports at most two decimal places")
		}
		fraction = parts[1] + strings.Repeat("0", 2-len(parts[1]))
		if fraction == "" {
			fraction = "00"
		}
	}
	paise, _ := strconv.ParseInt(fraction, 10, 64)
	if whole > (math.MaxInt64-paise)/100 {
		return 0, errors.New("money amount overflows")
	}
	result := Money(whole*100 + paise)
	if negative {
		result = -result
	}
	return result, nil
}

func (m Money) String() string {
	v := int64(m)
	if v < 0 {
		return fmt.Sprintf("-₹%d.%02d", -(v / 100), -(v % 100))
	}
	return fmt.Sprintf("₹%d.%02d", v/100, v%100)
}

func priceFromRupees(v float64) (Money, error) {
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, errors.New("price must be finite and positive")
	}
	paise := math.Round(v * 100)
	if paise > math.MaxInt64 {
		return 0, errors.New("price overflows money representation")
	}
	return Money(paise), nil
}
