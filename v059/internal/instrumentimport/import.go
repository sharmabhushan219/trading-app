// Package instrumentimport converts local, read-only instrument-master files
// into Trading Gate's provider-neutral instrument model. It performs no network
// requests and contains no authentication or order functionality.
package instrumentimport

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
)

// Options controls provider-specific normalization.
type Options struct {
	Provider          string
	Location          *time.Location
	DefaultUnderlying string
}

// Report describes how many source records were examined and normalized.
type Report struct {
	Source             string `json:"source"`
	Provider           string `json:"provider"`
	RowsRead           int    `json:"rows_read"`
	Imported           int    `json:"imported"`
	SkippedUnsupported int    `json:"skipped_unsupported"`
}

type scalar string

func (s *scalar) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" || trimmed == "" {
		*s = ""
		return nil
	}
	var asString string
	if err := json.Unmarshal(data, &asString); err == nil {
		*s = scalar(asString)
		return nil
	}
	*s = scalar(trimmed)
	return nil
}

func (s scalar) String() string { return strings.TrimSpace(string(s)) }

type angelRecord struct {
	Token           scalar `json:"token"`
	Symbol          scalar `json:"symbol"`
	Name            scalar `json:"name"`
	Expiry          scalar `json:"expiry"`
	Strike          scalar `json:"strike"`
	LotSize         scalar `json:"lotsize"`
	InstrumentType  scalar `json:"instrumenttype"`
	ExchangeSegment scalar `json:"exch_seg"`
	TickSize        scalar `json:"tick_size"`
}

// LoadAngelOneJSON reads a local Angel One Scrip Master JSON export. It does
// not fetch the file or authenticate with Angel One.
func LoadAngelOneJSON(path string, opts Options) (*instruments.Master, Report, error) {
	report := Report{Source: path, Provider: normalizedProvider(opts.Provider)}
	if err := validateOptions(opts); err != nil {
		return nil, report, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, report, fmt.Errorf("open Angel One master: %w", err)
	}
	defer file.Close()

	var records []angelRecord
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&records); err != nil {
		return nil, report, fmt.Errorf("decode Angel One master JSON: %w", err)
	}
	var items []instruments.Instrument
	for i, raw := range records {
		report.RowsRead++
		item, supported, err := normalizeAngel(raw, opts)
		if err != nil {
			return nil, report, fmt.Errorf("Angel One row %d (%s): %w", i+1, raw.Symbol.String(), err)
		}
		if !supported {
			report.SkippedUnsupported++
			continue
		}
		items = append(items, item)
	}
	report.Imported = len(items)
	master, err := instruments.NewMaster(items, opts.Location)
	if err != nil {
		return nil, report, fmt.Errorf("validate normalized Angel One master: %w", err)
	}
	return master, report, nil
}

func normalizeAngel(raw angelRecord, opts Options) (instruments.Instrument, bool, error) {
	symbol := strings.ToUpper(raw.Symbol.String())
	segmentRaw := strings.ToUpper(raw.ExchangeSegment.String())
	instrumentType := strings.ToUpper(raw.InstrumentType.String())
	if symbol == "" || raw.Token.String() == "" {
		return instruments.Instrument{}, false, errors.New("recognized records require symbol and token")
	}

	item := instruments.Instrument{
		Provider: opts.Provider, TradingSymbol: symbol, Token: raw.Token.String(),
		Name: raw.Name.String(),
	}

	switch {
	case strings.HasPrefix(instrumentType, "OPT"):
		item.Type = instruments.TypeOption
		var ok bool
		item.Exchange, item.Segment, ok = angelOptionExchange(segmentRaw)
		if !ok {
			return instruments.Instrument{}, false, fmt.Errorf("unsupported option exchange segment %q", segmentRaw)
		}
		item.Underlying = strings.ToUpper(raw.Name.String())
		if item.Underlying == "" {
			item.Underlying = strings.ToUpper(strings.TrimSpace(opts.DefaultUnderlying))
		}
		if item.Underlying == "" {
			return instruments.Instrument{}, false, errors.New("option underlying missing; provide a default underlying for this import")
		}
		if strings.HasSuffix(symbol, "CE") {
			item.OptionType = instruments.Call
		} else if strings.HasSuffix(symbol, "PE") {
			item.OptionType = instruments.Put
		} else {
			return instruments.Instrument{}, false, errors.New("option symbol must end in CE or PE")
		}
		var err error
		item.Expiry, err = parseExpiry(raw.Expiry.String(), opts.Location)
		if err != nil {
			return instruments.Instrument{}, false, fmt.Errorf("expiry: %w", err)
		}
		strikeRaw, parseErr := strconv.ParseFloat(raw.Strike.String(), 64)
		if parseErr != nil || !finitePositive(strikeRaw) {
			return instruments.Instrument{}, false, fmt.Errorf("invalid option strike %q", raw.Strike.String())
		}
		item.Strike = strikeRaw / 100
	case instrumentType == "AMXIDX" || instrumentType == "INDEX":
		item.Type = instruments.TypeIndex
		item.Exchange = "NSE"
		item.Segment = "NSE-INDEX"
	case instrumentType == "" && (segmentRaw == "NSE_CM" || segmentRaw == "NSE") && strings.HasSuffix(symbol, "-EQ"):
		item.Type = instruments.TypeEquity
		item.Exchange = "NSE"
		item.Segment = "NSE-EQ"
	case instrumentType == "" && (segmentRaw == "BSE_CM" || segmentRaw == "BSE") && strings.HasSuffix(symbol, "-EQ"):
		item.Type = instruments.TypeEquity
		item.Exchange = "BSE"
		item.Segment = "BSE-EQ"
	default:
		// Futures and unrelated segments are deliberately excluded from this
		// first importer; unsupported rows are counted rather than guessed.
		return instruments.Instrument{}, false, nil
	}

	lotSize := 1
	if value := raw.LotSize.String(); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed <= 0 {
			return instruments.Instrument{}, false, fmt.Errorf("invalid lot size %q", value)
		}
		lotSize = parsed
	}
	item.LotSize = lotSize

	// The source examples encode values in hundredths (e.g. tick_size 5
	// represents 0.05, and strike 2600000 represents 26000). Keep the
	// conversion explicit and covered by fixture tests.
	tickRaw, err := strconv.ParseFloat(raw.TickSize.String(), 64)
	if err != nil || !finitePositive(tickRaw) {
		return instruments.Instrument{}, false, fmt.Errorf("invalid tick size %q", raw.TickSize.String())
	}
	item.TickSize = tickRaw / 100
	if !finitePositive(item.TickSize) {
		return instruments.Instrument{}, false, fmt.Errorf("invalid normalized tick size %q", raw.TickSize.String())
	}
	return item, true, nil
}

func angelOptionExchange(sourceSegment string) (exchange, segment string, ok bool) {
	switch sourceSegment {
	case "NFO", "NSE_FO":
		return "NFO", "NFO-OPT", true
	case "BFO", "BSE_FO":
		return "BFO", "BFO-OPT", true
	default:
		return "", "", false
	}
}

type zerodhaColumns struct {
	instrumentToken int
	tradingSymbol   int
	name            int
	expiry          int
	strike          int
	tickSize        int
	lotSize         int
	instrumentType  int
	segment         int
	exchange        int
}

// LoadZerodhaCSV reads a local Kite instruments CSV export. It does not call
// Kite Connect or require an API key/access token.
func LoadZerodhaCSV(path string, opts Options) (*instruments.Master, Report, error) {
	report := Report{Source: path, Provider: normalizedProvider(opts.Provider)}
	if err := validateOptions(opts); err != nil {
		return nil, report, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, report, fmt.Errorf("open Zerodha instruments CSV: %w", err)
	}
	defer file.Close()
	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return nil, report, fmt.Errorf("read Zerodha CSV header: %w", err)
	}
	columns, err := mapZerodhaColumns(header)
	if err != nil {
		return nil, report, err
	}

	var items []instruments.Instrument
	rowNo := 1
	for {
		record, readErr := reader.Read()
		if readErr == io.EOF {
			break
		}
		rowNo++
		if readErr != nil {
			return nil, report, fmt.Errorf("read Zerodha row %d: %w", rowNo, readErr)
		}
		report.RowsRead++
		get := func(index int) string {
			if index < 0 || index >= len(record) {
				return ""
			}
			return strings.TrimSpace(record[index])
		}
		item, supported, rowErr := normalizeZerodha(get, columns, opts)
		if rowErr != nil {
			return nil, report, fmt.Errorf("Zerodha row %d: %w", rowNo, rowErr)
		}
		if !supported {
			report.SkippedUnsupported++
			continue
		}
		items = append(items, item)
	}
	report.Imported = len(items)
	master, err := instruments.NewMaster(items, opts.Location)
	if err != nil {
		return nil, report, fmt.Errorf("validate normalized Zerodha master: %w", err)
	}
	return master, report, nil
}

func mapZerodhaColumns(header []string) (zerodhaColumns, error) {
	indices := make(map[string]int, len(header))
	for i, value := range header {
		indices[strings.ToLower(strings.TrimSpace(value))] = i
	}
	required := []string{"instrument_token", "tradingsymbol", "expiry", "strike", "tick_size", "lot_size", "instrument_type", "segment", "exchange"}
	for _, name := range required {
		if _, ok := indices[name]; !ok {
			return zerodhaColumns{}, fmt.Errorf("missing Zerodha CSV column %q", name)
		}
	}
	nameIndex := -1
	if idx, ok := indices["name"]; ok {
		nameIndex = idx
	}
	return zerodhaColumns{
		instrumentToken: indices["instrument_token"], tradingSymbol: indices["tradingsymbol"], name: nameIndex,
		expiry: indices["expiry"], strike: indices["strike"], tickSize: indices["tick_size"], lotSize: indices["lot_size"],
		instrumentType: indices["instrument_type"], segment: indices["segment"], exchange: indices["exchange"],
	}, nil
}

func normalizeZerodha(get func(int) string, c zerodhaColumns, opts Options) (instruments.Instrument, bool, error) {
	typ := strings.ToUpper(get(c.instrumentType))
	exchange := strings.ToUpper(get(c.exchange))
	segment := strings.ToUpper(get(c.segment))
	symbol := strings.ToUpper(get(c.tradingSymbol))
	if symbol == "" || get(c.instrumentToken) == "" {
		return instruments.Instrument{}, false, errors.New("recognized records require trading symbol and instrument token")
	}
	item := instruments.Instrument{
		Provider: opts.Provider, Exchange: exchange, Segment: segment,
		TradingSymbol: symbol, Token: get(c.instrumentToken), Name: get(c.name),
	}
	lotSize, err := strconv.Atoi(get(c.lotSize))
	if err != nil || lotSize <= 0 {
		return instruments.Instrument{}, false, fmt.Errorf("invalid lot size %q", get(c.lotSize))
	}
	tickSize, err := strconv.ParseFloat(get(c.tickSize), 64)
	if err != nil || !finitePositive(tickSize) {
		return instruments.Instrument{}, false, fmt.Errorf("invalid tick size %q", get(c.tickSize))
	}
	item.LotSize, item.TickSize = lotSize, tickSize

	switch typ {
	case "EQ":
		if segment == "INDICES" || strings.Contains(symbol, "NIFTY") && segment == "NSE-INDEX" {
			item.Type = instruments.TypeIndex
		} else {
			item.Type = instruments.TypeEquity
		}
	case "CE", "PE":
		item.Type = instruments.TypeOption
		item.OptionType = instruments.OptionType(typ)
		item.Underlying = strings.ToUpper(strings.TrimSpace(item.Name))
		if item.Underlying == "" {
			item.Underlying = strings.ToUpper(strings.TrimSpace(opts.DefaultUnderlying))
		}
		if item.Underlying == "" {
			return instruments.Instrument{}, false, errors.New("option underlying missing; provide a default underlying for this import")
		}
		item.Expiry, err = parseExpiry(get(c.expiry), opts.Location)
		if err != nil {
			return instruments.Instrument{}, false, fmt.Errorf("expiry: %w", err)
		}
		item.Strike, err = strconv.ParseFloat(get(c.strike), 64)
		if err != nil || !finitePositive(item.Strike) {
			return instruments.Instrument{}, false, fmt.Errorf("invalid option strike %q", get(c.strike))
		}
	default:
		return instruments.Instrument{}, false, nil
	}
	return item, true, nil
}

// WriteNormalizedCSV exports a validated master using Trading Gate's own stable schema.
func WriteNormalizedCSV(path string, master *instruments.Master) error {
	if master == nil {
		return errors.New("instrument master is nil")
	}
	if err := os.MkdirAll(directory(path), 0755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("create normalized master without overwriting an existing file: %w", err)
	}
	completed := false
	defer func() {
		_ = file.Close()
		if !completed {
			_ = os.Remove(path)
		}
	}()
	writer := csv.NewWriter(file)
	if err := writer.Write([]string{"provider", "exchange", "segment", "trading_symbol", "token", "name", "type", "underlying", "expiry", "strike", "option_type", "lot_size", "tick_size"}); err != nil {
		return err
	}
	for _, item := range master.Instruments() {
		expiry := ""
		if !item.Expiry.IsZero() {
			expiry = item.Expiry.Format("2006-01-02")
		}
		record := []string{
			item.Provider, item.Exchange, item.Segment, item.TradingSymbol, item.Token, item.Name,
			string(item.Type), item.Underlying, expiry,
			strconv.FormatFloat(item.Strike, 'f', -1, 64), string(item.OptionType),
			strconv.Itoa(item.LotSize), strconv.FormatFloat(item.TickSize, 'f', -1, 64),
		}
		if err := writer.Write(record); err != nil {
			return err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	completed = true
	return nil
}

func parseExpiry(value string, location *time.Location) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, errors.New("expiry is required")
	}
	layouts := []string{"2006-01-02", "02Jan2006", "02JAN2006", "02Jan06", "02JAN06", "2006/01/02"}
	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, value, location); err == nil {
			y, m, d := parsed.Date()
			return time.Date(y, m, d, 0, 0, 0, 0, location), nil
		}
	}
	return time.Time{}, fmt.Errorf("unsupported date %q", value)
}

func validateOptions(opts Options) error {
	if strings.TrimSpace(opts.Provider) == "" {
		return errors.New("provider name is required")
	}
	if opts.Location == nil {
		return errors.New("exchange timezone is required")
	}
	return nil
}

func normalizedProvider(value string) string { return strings.ToLower(strings.TrimSpace(value)) }

func finitePositive(value float64) bool {
	return value > 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func directory(path string) string {
	idx := strings.LastIndexAny(path, "/\\")
	if idx < 0 {
		return "."
	}
	if idx == 0 {
		return path[:1]
	}
	return path[:idx]
}
