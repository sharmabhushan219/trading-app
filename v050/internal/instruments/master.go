package instruments

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Master is an immutable, validated snapshot of exchange instrument metadata.
type Master struct {
	instruments              []Instrument
	bySymbol                 map[string]Instrument
	byToken                  map[string]Instrument
	byProviderSymbol         map[string]Instrument
	ambiguousProviderSymbols map[string]bool
}

func NewMaster(input []Instrument, location *time.Location) (*Master, error) {
	if location == nil {
		return nil, errors.New("exchange location is required")
	}
	m := &Master{
		instruments:              make([]Instrument, 0, len(input)),
		bySymbol:                 make(map[string]Instrument, len(input)),
		byToken:                  make(map[string]Instrument, len(input)),
		byProviderSymbol:         make(map[string]Instrument, len(input)),
		ambiguousProviderSymbols: make(map[string]bool),
	}
	contractKeys := make(map[string]struct{})
	for i, raw := range input {
		in := normalizeInstrument(raw)
		if err := validateInstrument(in); err != nil {
			return nil, fmt.Errorf("instrument at index %d (%s): %w", i, in.TradingSymbol, err)
		}
		symbolKey := strings.Join([]string{in.Provider, in.Exchange, in.Segment, in.TradingSymbol}, "|")
		if _, exists := m.bySymbol[symbolKey]; exists {
			return nil, fmt.Errorf("duplicate provider/exchange/segment/trading symbol %q", symbolKey)
		}
		tokenKey := strings.Join([]string{in.Provider, in.Exchange, in.Segment, in.Token}, "|")
		if _, exists := m.byToken[tokenKey]; exists {
			return nil, fmt.Errorf("duplicate provider/exchange/segment/token %q", tokenKey)
		}
		if in.Type == TypeOption {
			date := expiryDate(in.Expiry, location).Format("2006-01-02")
			contractKey := fmt.Sprintf("%s|%s|%s|%s|%s|%.8f|%s", in.Provider, in.Exchange, in.Segment, in.Underlying, date, in.Strike, in.OptionType)
			if _, exists := contractKeys[contractKey]; exists {
				return nil, fmt.Errorf("duplicate option contract %q", contractKey)
			}
			contractKeys[contractKey] = struct{}{}
			in.Expiry = expiryDate(in.Expiry, location)
		}
		m.bySymbol[symbolKey] = in
		m.byToken[tokenKey] = in
		providerSymbolKey := strings.Join([]string{in.Provider, in.TradingSymbol}, "|")
		if _, exists := m.byProviderSymbol[providerSymbolKey]; exists {
			m.ambiguousProviderSymbols[providerSymbolKey] = true
		} else if !m.ambiguousProviderSymbols[providerSymbolKey] {
			m.byProviderSymbol[providerSymbolKey] = in
		}
		m.instruments = append(m.instruments, in)
	}
	sort.Slice(m.instruments, func(i, j int) bool {
		a, b := m.instruments[i], m.instruments[j]
		if a.Exchange != b.Exchange {
			return a.Exchange < b.Exchange
		}
		if a.Segment != b.Segment {
			return a.Segment < b.Segment
		}
		if a.Type != b.Type {
			return a.Type < b.Type
		}
		if a.Underlying != b.Underlying {
			return a.Underlying < b.Underlying
		}
		if !a.Expiry.Equal(b.Expiry) {
			return a.Expiry.Before(b.Expiry)
		}
		if a.Strike != b.Strike {
			return a.Strike < b.Strike
		}
		if a.OptionType != b.OptionType {
			return a.OptionType < b.OptionType
		}
		return a.TradingSymbol < b.TradingSymbol
	})
	return m, nil
}

func (m *Master) Instruments() []Instrument {
	out := make([]Instrument, len(m.instruments))
	copy(out, m.instruments)
	return out
}

func (m *Master) Find(provider, exchange, segment, tradingSymbol string) (Instrument, error) {
	if m == nil {
		return Instrument{}, errors.New("instrument master is nil")
	}
	key := strings.Join([]string{strings.ToLower(strings.TrimSpace(provider)), strings.ToUpper(strings.TrimSpace(exchange)), strings.ToUpper(strings.TrimSpace(segment)), strings.ToUpper(strings.TrimSpace(tradingSymbol))}, "|")
	in, ok := m.bySymbol[key]
	if !ok {
		return Instrument{}, fmt.Errorf("%w: %s", ErrNotFound, key)
	}
	return in, nil
}

// FindByProviderSymbol resolves a trading symbol within one provider namespace.
// It fails when the same provider uses the symbol in more than one exchange/segment,
// because silently choosing one would risk associating market data with the wrong contract.
func (m *Master) FindByProviderSymbol(provider, tradingSymbol string) (Instrument, error) {
	if m == nil {
		return Instrument{}, errors.New("instrument master is nil")
	}
	key := strings.Join([]string{strings.ToLower(strings.TrimSpace(provider)), strings.ToUpper(strings.TrimSpace(tradingSymbol))}, "|")
	if m.ambiguousProviderSymbols[key] {
		return Instrument{}, fmt.Errorf("ambiguous provider/trading symbol %q; resolve with exchange and segment", key)
	}
	in, ok := m.byProviderSymbol[key]
	if !ok {
		return Instrument{}, fmt.Errorf("%w: %s", ErrNotFound, key)
	}
	return in, nil
}

func (m *Master) FindByToken(provider, exchange, segment, token string) (Instrument, error) {
	if m == nil {
		return Instrument{}, errors.New("instrument master is nil")
	}
	key := strings.Join([]string{strings.ToLower(strings.TrimSpace(provider)), strings.ToUpper(strings.TrimSpace(exchange)), strings.ToUpper(strings.TrimSpace(segment)), strings.TrimSpace(token)}, "|")
	in, ok := m.byToken[key]
	if !ok {
		return Instrument{}, fmt.Errorf("%w: %s", ErrNotFound, key)
	}
	return in, nil
}

// SelectNextWeekATM selects the earliest expiry falling in the next Monday-Sunday
// calendar week after asOf's week, then chooses the nearest strike for which both
// CE and PE contracts exist. Midpoint ties deterministically choose the lower strike.
func (m *Master) SelectNextWeekATM(provider, underlying string, asOf time.Time, spot float64, location *time.Location) (Selection, error) {
	if m == nil {
		return Selection{}, errors.New("instrument master is nil")
	}
	if location == nil {
		return Selection{}, errors.New("exchange location is required")
	}
	if asOf.IsZero() {
		return Selection{}, errors.New("as-of time is required")
	}
	if !isFinitePositive(spot) {
		return Selection{}, errors.New("spot price must be finite and positive")
	}
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		return Selection{}, errors.New("provider is required")
	}
	underlying = strings.ToUpper(strings.TrimSpace(underlying))
	if underlying == "" {
		return Selection{}, errors.New("underlying is required")
	}

	currentWeekStart := mondayOfWeek(asOf, location)
	nextWeekStart := currentWeekStart.AddDate(0, 0, 7)
	nextWeekEnd := nextWeekStart.AddDate(0, 0, 7)

	type legs struct {
		call *Instrument
		put  *Instrument
	}
	byExpiryStrike := make(map[string]map[float64]*legs)
	var expiryDates []time.Time
	seenExpiry := make(map[string]bool)
	for i := range m.instruments {
		in := &m.instruments[i]
		if in.Provider != provider || in.Type != TypeOption || in.Underlying != underlying {
			continue
		}
		expiry := expiryDate(in.Expiry, location)
		if expiry.Before(nextWeekStart) || !expiry.Before(nextWeekEnd) {
			continue
		}
		dateKey := expiry.Format("2006-01-02")
		if !seenExpiry[dateKey] {
			seenExpiry[dateKey] = true
			expiryDates = append(expiryDates, expiry)
		}
		if byExpiryStrike[dateKey] == nil {
			byExpiryStrike[dateKey] = make(map[float64]*legs)
		}
		if byExpiryStrike[dateKey][in.Strike] == nil {
			byExpiryStrike[dateKey][in.Strike] = &legs{}
		}
		entry := byExpiryStrike[dateKey][in.Strike]
		if in.OptionType == Call {
			entry.call = in
		}
		if in.OptionType == Put {
			entry.put = in
		}
	}
	if len(expiryDates) == 0 {
		return Selection{}, fmt.Errorf("%w: %s", ErrNoNextWeekExpiry, underlying)
	}
	sort.Slice(expiryDates, func(i, j int) bool { return expiryDates[i].Before(expiryDates[j]) })

	// Use the earliest expiry in the next calendar week that has at least one complete CE/PE pair.
	for _, expiry := range expiryDates {
		dateKey := expiry.Format("2006-01-02")
		var strikes []float64
		for strike, pair := range byExpiryStrike[dateKey] {
			if pair.call != nil && pair.put != nil {
				strikes = append(strikes, strike)
			}
		}
		if len(strikes) == 0 {
			continue
		}
		sort.Slice(strikes, func(i, j int) bool {
			di, dj := math.Abs(strikes[i]-spot), math.Abs(strikes[j]-spot)
			if di == dj {
				return strikes[i] < strikes[j]
			}
			return di < dj
		})
		selected := strikes[0]
		pair := byExpiryStrike[dateKey][selected]
		if pair.call.LotSize != pair.put.LotSize || pair.call.TickSize != pair.put.TickSize {
			return Selection{}, fmt.Errorf("CE/PE metadata mismatch for %s expiry %s strike %.2f", underlying, dateKey, selected)
		}
		return Selection{
			Provider: provider, AsOf: asOf.In(location), NextWeekStart: nextWeekStart, NextWeekEnd: nextWeekEnd,
			Spot: spot, TieBreak: "nearest strike; exact midpoint chooses lower strike",
			Pair: OptionPair{Provider: provider, Underlying: underlying, Expiry: expiry, Strike: selected, Call: *pair.call, Put: *pair.put},
		}, nil
	}
	return Selection{}, fmt.Errorf("%w: %s in next week beginning %s", ErrNoCompleteOptionPair, underlying, nextWeekStart.Format("2006-01-02"))
}

var requiredCSVHeaders = []string{"provider", "exchange", "segment", "trading_symbol", "token", "name", "type", "underlying", "expiry", "strike", "option_type", "lot_size", "tick_size"}

// LoadCSV loads a normalized Trading Gate instrument-master CSV. The input is a
// fixture/export format, not a claim that any broker emits this exact schema.
func LoadCSV(path string, location *time.Location) (*Master, error) {
	if location == nil {
		return nil, errors.New("exchange location is required")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open instrument master: %w", err)
	}
	defer f.Close()
	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read instrument master header: %w", err)
	}
	indices := make(map[string]int, len(header))
	for i, h := range header {
		indices[strings.ToLower(strings.TrimSpace(h))] = i
	}
	for _, h := range requiredCSVHeaders {
		if _, ok := indices[h]; !ok {
			return nil, fmt.Errorf("missing required instrument-master column %q", h)
		}
	}

	var items []Instrument
	rowNo := 1
	for {
		record, readErr := reader.Read()
		if readErr == io.EOF {
			break
		}
		rowNo++
		if readErr != nil {
			return nil, fmt.Errorf("read instrument-master row %d: %w", rowNo, readErr)
		}
		get := func(key string) string {
			idx := indices[key]
			if idx >= len(record) {
				return ""
			}
			return strings.TrimSpace(record[idx])
		}
		lotSize, parseErr := strconv.Atoi(get("lot_size"))
		if parseErr != nil {
			return nil, fmt.Errorf("row %d lot_size: %w", rowNo, parseErr)
		}
		tickSize, parseErr := strconv.ParseFloat(get("tick_size"), 64)
		if parseErr != nil {
			return nil, fmt.Errorf("row %d tick_size: %w", rowNo, parseErr)
		}
		strike := float64(0)
		if raw := get("strike"); raw != "" {
			strike, parseErr = strconv.ParseFloat(raw, 64)
			if parseErr != nil {
				return nil, fmt.Errorf("row %d strike: %w", rowNo, parseErr)
			}
		}
		var expiry time.Time
		if raw := get("expiry"); raw != "" {
			expiry, parseErr = time.ParseInLocation("2006-01-02", raw, location)
			if parseErr != nil {
				return nil, fmt.Errorf("row %d expiry: %w", rowNo, parseErr)
			}
		}
		items = append(items, Instrument{
			Provider: get("provider"), Exchange: get("exchange"), Segment: get("segment"), TradingSymbol: get("trading_symbol"), Token: get("token"),
			Name: get("name"), Type: InstrumentType(get("type")), Underlying: get("underlying"), Expiry: expiry,
			Strike: strike, OptionType: OptionType(get("option_type")), LotSize: lotSize, TickSize: tickSize,
		})
	}
	master, err := NewMaster(items, location)
	if err != nil {
		return nil, fmt.Errorf("validate instrument master: %w", err)
	}
	return master, nil
}
