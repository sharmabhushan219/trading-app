// Package instruments provides a normalized, provider-neutral instrument and
// derivatives contract master. It contains no broker authentication or order APIs.
package instruments

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

type InstrumentType string

const (
	TypeEquity InstrumentType = "EQUITY"
	TypeIndex  InstrumentType = "INDEX"
	TypeOption InstrumentType = "OPTION"
)

type OptionType string

const (
	Call OptionType = "CE"
	Put  OptionType = "PE"
)

var (
	ErrNotFound             = errors.New("instrument not found")
	ErrNoNextWeekExpiry     = errors.New("no option expiry found in the next calendar week")
	ErrNoCompleteOptionPair = errors.New("no complete call/put pair found for an expiry and strike")
)

// Instrument is the normalized representation used inside Trading Gate.
// Expiry is a date in the configured exchange location; its clock component is ignored.
type Instrument struct {
	Provider      string         `json:"provider"`
	Exchange      string         `json:"exchange"`
	Segment       string         `json:"segment"`
	TradingSymbol string         `json:"trading_symbol"`
	Token         string         `json:"token"`
	Name          string         `json:"name,omitempty"`
	Type          InstrumentType `json:"type"`
	Underlying    string         `json:"underlying,omitempty"`
	Expiry        time.Time      `json:"expiry,omitempty"`
	Strike        float64        `json:"strike,omitempty"`
	OptionType    OptionType     `json:"option_type,omitempty"`
	LotSize       int            `json:"lot_size"`
	TickSize      float64        `json:"tick_size"`
}

// OptionPair contains CE and PE contracts at the same selected expiry and strike.
type OptionPair struct {
	Provider   string     `json:"provider"`
	Underlying string     `json:"underlying"`
	Expiry     time.Time  `json:"expiry"`
	Strike     float64    `json:"strike"`
	Call       Instrument `json:"call"`
	Put        Instrument `json:"put"`
}

// Selection describes how the next-week ATM pair was chosen. It is included in
// diagnostic output so the selection can be audited and reproduced.
type Selection struct {
	Provider      string     `json:"provider"`
	AsOf          time.Time  `json:"as_of"`
	NextWeekStart time.Time  `json:"next_week_start"`
	NextWeekEnd   time.Time  `json:"next_week_end_exclusive"`
	Spot          float64    `json:"spot"`
	TieBreak      string     `json:"tie_break"`
	Pair          OptionPair `json:"pair"`
}

func normalizeInstrument(in Instrument) Instrument {
	in.Provider = strings.ToLower(strings.TrimSpace(in.Provider))
	in.Exchange = strings.ToUpper(strings.TrimSpace(in.Exchange))
	in.Segment = strings.ToUpper(strings.TrimSpace(in.Segment))
	in.TradingSymbol = strings.ToUpper(strings.TrimSpace(in.TradingSymbol))
	in.Token = strings.TrimSpace(in.Token)
	in.Name = strings.TrimSpace(in.Name)
	in.Type = InstrumentType(strings.ToUpper(strings.TrimSpace(string(in.Type))))
	in.Underlying = strings.ToUpper(strings.TrimSpace(in.Underlying))
	in.OptionType = OptionType(strings.ToUpper(strings.TrimSpace(string(in.OptionType))))
	return in
}

func validateInstrument(in Instrument) error {
	if in.Provider == "" || in.Exchange == "" || in.Segment == "" || in.TradingSymbol == "" || in.Token == "" {
		return errors.New("provider, exchange, segment, trading symbol, and token are required")
	}
	if !isFinitePositive(in.TickSize) {
		return errors.New("tick size must be finite and positive")
	}
	switch in.Type {
	case TypeEquity, TypeIndex:
		if in.LotSize <= 0 {
			return errors.New("lot size must be positive")
		}
		if in.Underlying != "" || !in.Expiry.IsZero() || in.Strike != 0 || in.OptionType != "" {
			return errors.New("equity/index must not contain option contract fields")
		}
	case TypeOption:
		if in.Underlying == "" {
			return errors.New("option underlying is required")
		}
		if in.Expiry.IsZero() {
			return errors.New("option expiry is required")
		}
		if !isFinitePositive(in.Strike) {
			return errors.New("option strike must be finite and positive")
		}
		if in.OptionType != Call && in.OptionType != Put {
			return fmt.Errorf("option type must be %q or %q", Call, Put)
		}
		if in.LotSize <= 0 {
			return errors.New("option lot size must be positive")
		}
	default:
		return fmt.Errorf("unsupported instrument type %q", in.Type)
	}
	return nil
}

func isFinitePositive(v float64) bool {
	return v > 0 && !math.IsNaN(v) && !math.IsInf(v, 0)
}

func dateInLocation(value time.Time, location *time.Location) time.Time {
	local := value.In(location)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
}

func mondayOfWeek(value time.Time, location *time.Location) time.Time {
	day := dateInLocation(value, location)
	daysSinceMonday := (int(day.Weekday()) + 6) % 7
	return day.AddDate(0, 0, -daysSinceMonday)
}

func expiryDate(value time.Time, location *time.Location) time.Time {
	return dateInLocation(value, location)
}
