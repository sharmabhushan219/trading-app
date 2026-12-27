// Package angelone contains a read-only decoder for Angel One SmartAPI
// historical candle responses. It deliberately contains no authentication,
// HTTP client, WebSocket client, or order functionality.
package angelone

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

const ProviderName = "angelone-smartapi"

// HistoricalRequest is the provider-specific identity needed to decode a
// SmartAPI candle response. Instrument is the Trading Gate canonical symbol;
// SymbolToken and Exchange are provider identifiers and must not leak into
// strategy logic.
type HistoricalRequest struct {
	Exchange    string
	SymbolToken string
	Instrument  string
	Interval    string
	From        time.Time
	To          time.Time
}

// HistoricalPayload matches the JSON body accepted by SmartAPI's candle API.
type HistoricalPayload struct {
	Exchange    string `json:"exchange"`
	SymbolToken string `json:"symboltoken"`
	Interval    string `json:"interval"`
	FromDate    string `json:"fromdate"`
	ToDate      string `json:"todate"`
}

// Validate validates only the provider-neutral fields and supported SmartAPI
// candle intervals. It does not perform a network request.
func (r HistoricalRequest) Validate() error {
	if strings.TrimSpace(r.Exchange) == "" || strings.TrimSpace(r.SymbolToken) == "" || strings.TrimSpace(r.Instrument) == "" {
		return errors.New("exchange, symbol token and canonical instrument are required")
	}
	if !strings.EqualFold(strings.TrimSpace(r.Exchange), "NSE") {
		return errors.New("this Trading Gate milestone accepts NSE cash-equity data only")
	}
	if _, ok := intervalName(r.Interval); !ok {
		return fmt.Errorf("unsupported SmartAPI interval %q", r.Interval)
	}
	if r.From.IsZero() || r.To.IsZero() || !r.From.Before(r.To) {
		return errors.New("historical request requires From before To")
	}
	if r.From.Second() != 0 || r.From.Nanosecond() != 0 || r.To.Second() != 0 || r.To.Nanosecond() != 0 {
		return errors.New("SmartAPI historical request boundaries must have minute precision")
	}
	maxDays := maxRequestDays(r.Interval)
	if r.To.Sub(r.From) > time.Duration(maxDays)*24*time.Hour {
		return fmt.Errorf("requested range exceeds SmartAPI interval limit of %d days", maxDays)
	}
	return nil
}

// Payload formats the provider request body in Asia/Kolkata, as specified by
// SmartAPI. It is a data-transfer object only; no credentials or HTTP calls are
// involved.
func (r HistoricalRequest) Payload() (HistoricalPayload, error) {
	if err := r.Validate(); err != nil {
		return HistoricalPayload{}, err
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return HistoricalPayload{}, fmt.Errorf("load exchange timezone: %w", err)
	}
	interval, _ := intervalName(r.Interval)
	return HistoricalPayload{
		Exchange:    strings.ToUpper(strings.TrimSpace(r.Exchange)),
		SymbolToken: strings.TrimSpace(r.SymbolToken),
		Interval:    interval,
		FromDate:    r.From.In(loc).Format("2006-01-02 15:04"),
		ToDate:      r.To.In(loc).Format("2006-01-02 15:04"),
	}, nil
}

// ParseHistoricalResponse converts the documented six-field SmartAPI row
// shape [timestamp, open, high, low, close, volume] to Trading Gate candles.
// The API response timestamp is retained as the candle-start timestamp. The
// canonical instrument comes from the request, never from untrusted payload.
func ParseHistoricalResponse(body []byte, request HistoricalRequest) ([]marketdata.Candle, error) {
	if err := request.Validate(); err != nil {
		return nil, err
	}
	var response struct {
		Status    bool                `json:"status"`
		Message   string              `json:"message"`
		ErrorCode string              `json:"errorcode"`
		Data      [][]json.RawMessage `json:"data"`
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&response); err != nil {
		return nil, fmt.Errorf("decode SmartAPI historical response: %w", err)
	}
	if !response.Status {
		return nil, fmt.Errorf("SmartAPI historical request failed: message=%q errorcode=%q", response.Message, response.ErrorCode)
	}
	if len(response.Data) == 0 {
		return nil, errors.New("SmartAPI historical response contains no candle rows")
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return nil, fmt.Errorf("load exchange timezone: %w", err)
	}
	providerInterval, _ := intervalName(request.Interval)
	interval := canonicalInterval(providerInterval)
	candles := make([]marketdata.Candle, 0, len(response.Data))
	seen := make(map[int64]struct{}, len(response.Data))
	for i, row := range response.Data {
		if len(row) != 6 {
			return nil, fmt.Errorf("SmartAPI candle row %d has %d fields; want 6", i, len(row))
		}
		var timestamp string
		if err := json.Unmarshal(row[0], &timestamp); err != nil {
			return nil, fmt.Errorf("SmartAPI candle row %d timestamp: %w", i, err)
		}
		ts, err := time.Parse(time.RFC3339Nano, timestamp)
		if err != nil {
			return nil, fmt.Errorf("SmartAPI candle row %d timestamp %q: %w", i, timestamp, err)
		}
		ts = ts.In(loc)
		if ts.Before(request.From) || !ts.Before(request.To) {
			return nil, fmt.Errorf("SmartAPI candle row %d timestamp %s is outside requested half-open range", i, ts.Format(time.RFC3339))
		}
		key := ts.UnixNano()
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("duplicate SmartAPI candle timestamp %s", ts.Format(time.RFC3339))
		}
		seen[key] = struct{}{}
		values := make([]float64, 5)
		for j := 1; j < 6; j++ {
			value, err := parseNumber(row[j])
			if err != nil {
				return nil, fmt.Errorf("SmartAPI candle row %d field %d: %w", i, j, err)
			}
			values[j-1] = value
		}
		candle := marketdata.Candle{
			Instrument: strings.TrimSpace(request.Instrument),
			Interval:   interval,
			Timestamp:  ts,
			Open:       values[0], High: values[1], Low: values[2], Close: values[3], Volume: values[4],
		}
		if err := marketdata.ValidateCandle(candle); err != nil {
			return nil, fmt.Errorf("SmartAPI candle row %d is invalid: %w", i, err)
		}
		candles = append(candles, candle)
	}
	return candles, nil
}

func parseNumber(raw json.RawMessage) (float64, error) {
	var number json.Number
	if err := json.Unmarshal(raw, &number); err == nil {
		return number.Float64()
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return strconv.ParseFloat(text, 64)
	}
	return 0, errors.New("expected a JSON number")
}

func intervalName(value string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "1M", "ONE_MINUTE":
		return "ONE_MINUTE", true
	case "3M", "THREE_MINUTE":
		return "THREE_MINUTE", true
	case "5M", "FIVE_MINUTE":
		return "FIVE_MINUTE", true
	case "10M", "TEN_MINUTE":
		return "TEN_MINUTE", true
	case "15M", "FIFTEEN_MINUTE":
		return "FIFTEEN_MINUTE", true
	case "30M", "THIRTY_MINUTE":
		return "THIRTY_MINUTE", true
	case "1H", "ONE_HOUR":
		return "ONE_HOUR", true
	case "1D", "ONE_DAY":
		return "ONE_DAY", true
	default:
		return "", false
	}
}

func canonicalInterval(value string) string {
	switch value {
	case "ONE_MINUTE":
		return "1m"
	case "THREE_MINUTE":
		return "3m"
	case "FIVE_MINUTE":
		return "5m"
	case "TEN_MINUTE":
		return "10m"
	case "FIFTEEN_MINUTE":
		return "15m"
	case "THIRTY_MINUTE":
		return "30m"
	case "ONE_HOUR":
		return "1h"
	case "ONE_DAY":
		return "1d"
	default:
		return ""
	}
}

func maxRequestDays(interval string) int {
	switch strings.ToUpper(strings.TrimSpace(interval)) {
	case "1M", "ONE_MINUTE":
		return 30
	case "3M", "THREE_MINUTE":
		return 60
	case "5M", "FIVE_MINUTE", "10M", "TEN_MINUTE":
		return 100
	case "15M", "FIFTEEN_MINUTE", "30M", "THIRTY_MINUTE":
		return 200
	case "1H", "ONE_HOUR":
		return 400
	case "1D", "ONE_DAY":
		return 2000
	default:
		return 0
	}
}
