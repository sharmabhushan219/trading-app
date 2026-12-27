package angelone

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
)

// ResolvedCashEquity is the checked bridge between a provider token and the
// canonical cash-equity identity used by Trading Gate. Provider identifiers
// stay at the adapter boundary and are never passed into strategy logic.
type ResolvedCashEquity struct {
	Provider      string `json:"provider"`
	Exchange      string `json:"exchange"`
	Segment       string `json:"segment"`
	TradingSymbol string `json:"trading_symbol"`
	Token         string `json:"token"`
	Instrument    string `json:"canonical_instrument"`
}

// ResolveCashEquity resolves an exact provider/exchange/segment/token tuple.
// It deliberately rejects indexes, derivatives, and non-NSE instruments.
func ResolveCashEquity(master *instruments.Master, provider, token string) (ResolvedCashEquity, error) {
	if master == nil {
		return ResolvedCashEquity{}, errors.New("instrument master is required")
	}
	provider = strings.ToLower(strings.TrimSpace(provider))
	token = strings.TrimSpace(token)
	if provider == "" || token == "" {
		return ResolvedCashEquity{}, errors.New("provider and token are required")
	}
	in, err := master.FindByToken(provider, "NSE", "NSE-EQ", token)
	if err != nil {
		return ResolvedCashEquity{}, fmt.Errorf("resolve NSE cash-equity token: %w", err)
	}
	if in.Type != instruments.TypeEquity {
		return ResolvedCashEquity{}, fmt.Errorf("token %q is %s, not a cash equity", token, in.Type)
	}
	if !strings.HasSuffix(in.TradingSymbol, "-EQ") {
		return ResolvedCashEquity{}, fmt.Errorf("provider equity symbol %q lacks the expected -EQ suffix", in.TradingSymbol)
	}
	canonical := strings.TrimSuffix(in.TradingSymbol, "-EQ")
	if canonical == "" {
		return ResolvedCashEquity{}, fmt.Errorf("cannot derive canonical instrument from provider symbol %q", in.TradingSymbol)
	}
	return ResolvedCashEquity{
		Provider: in.Provider, Exchange: in.Exchange, Segment: in.Segment,
		TradingSymbol: in.TradingSymbol, Token: in.Token, Instrument: canonical,
	}, nil
}

// HistoricalRequestForToken creates the existing read-only request contract
// only after a token has been resolved to an NSE cash equity in the local
// instrument master. It does not perform network I/O.
func HistoricalRequestForToken(master *instruments.Master, provider, token, interval string, from, to time.Time) (HistoricalRequest, error) {
	resolved, err := ResolveCashEquity(master, provider, token)
	if err != nil {
		return HistoricalRequest{}, err
	}
	request := HistoricalRequest{
		Exchange: resolved.Exchange, SymbolToken: resolved.Token,
		Instrument: resolved.Instrument, Interval: interval, From: from, To: to,
	}
	if err := request.Validate(); err != nil {
		return HistoricalRequest{}, fmt.Errorf("validate resolved historical request: %w", err)
	}
	return request, nil
}
