package persistence

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

func TestNewRepositoryRejectsNilDatabase(t *testing.T) {
	if _, err := NewRepository(nil); err == nil {
		t.Fatal("expected a nil database to be rejected")
	}
}

func TestPersistenceModelsUseExplicitTableNames(t *testing.T) {
	checks := []struct{ actual, expected string }{
		{Instrument{}.TableName(), "instruments"},
		{MarketSession{}.TableName(), "market_sessions"},
		{MarketEvent{}.TableName(), "market_events"},
		{Candle{}.TableName(), "candles"},
		{StrategyRun{}.TableName(), "strategy_runs"},
		{StrategyDecision{}.TableName(), "strategy_decisions"},
		{PaperOrder{}.TableName(), "paper_orders"},
		{PaperFill{}.TableName(), "paper_fills"},
		{PaperPosition{}.TableName(), "paper_positions"},
		{PortfolioLedger{}.TableName(), "portfolio_ledger"},
		{EquitySnapshot{}.TableName(), "equity_snapshots"},
		{HistoricalDataset{}.TableName(), "historical_datasets"},
		{HistoricalImportRun{}.TableName(), "historical_import_runs"},
	}
	for _, check := range checks {
		if check.actual != check.expected {
			t.Errorf("table name = %q, want %q", check.actual, check.expected)
		}
	}
}

func TestNormalizeMarketEventFilter(t *testing.T) {
	got, err := NormalizeMarketEventFilter(MarketEventFilter{Provider: " synthetic-stream ", Instrument: " infy ", Limit: 0})
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != "synthetic-stream" || got.Instrument != "INFY" || got.Limit != 25 || got.Offset != 0 {
		t.Fatalf("unexpected normalized filter: %#v", got)
	}
}

func TestNormalizeMarketEventFilterRejectsUnsafeOrUnboundedValues(t *testing.T) {
	cases := []MarketEventFilter{
		{Limit: 101},
		{Limit: -1},
		{Offset: -1},
		{Offset: 100001},
		{Provider: "synthetic\nstream", Limit: 25},
		{Instrument: string(make([]byte, 101)), Limit: 25},
	}
	for i, input := range cases {
		if _, err := NormalizeMarketEventFilter(input); err == nil {
			t.Errorf("case %d: expected validation error", i)
		}
	}
}

func TestMarketEventListItemDoesNotExposeProviderPayload(t *testing.T) {
	encoded, err := json.Marshal(MarketEventListItem{Provider: "synthetic-stream", Instrument: "INFY"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "payload") {
		t.Fatalf("list item unexpectedly exposes raw provider payload: %s", encoded)
	}
}

func TestNormalizeQuoteCandleBuildRequest(t *testing.T) {
	from := time.Date(2026, 12, 27, 18, 27, 0, 0, time.FixedZone("IST", 19800))
	to := from.Add(time.Minute)
	got, err := NormalizeQuoteCandleBuildRequest(QuoteCandleBuildRequest{
		Provider: " synthetic-stream ", Instrument: " infy ", Interval: "1M", From: from, To: to,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != "synthetic-stream" || got.Instrument != "INFY" || got.Interval != "1m" || got.AsOf.IsZero() {
		t.Fatalf("unexpected normalized request: %+v", got)
	}
}

func TestNormalizeQuoteCandleBuildRequestRejectsInvalidRangesAndIntervals(t *testing.T) {
	from := time.Date(2026, 12, 27, 18, 27, 0, 0, time.FixedZone("IST", 19800))
	valid := QuoteCandleBuildRequest{Provider: "synthetic-stream", Instrument: "INFY", Interval: "1m", From: from, To: from.Add(time.Minute)}
	cases := []QuoteCandleBuildRequest{
		{Instrument: "INFY", Interval: "1m", From: from, To: from.Add(time.Minute)},
		{Provider: "synthetic-stream", Interval: "1m", From: from, To: from.Add(time.Minute)},
		{Provider: "synthetic-stream", Instrument: "INFY", Interval: "2m", From: from, To: from.Add(time.Minute)},
		{Provider: "synthetic-stream", Instrument: "INFY", Interval: "1m", From: from, To: from},
		{Provider: "synthetic-stream", Instrument: "INFY", Interval: "1m", From: from, To: from.Add(32 * 24 * time.Hour)},
		{Provider: "synthetic-stream", Instrument: "INFY", Interval: "1m", From: from.Add(time.Second), To: from.Add(time.Minute)},
	}
	for index, input := range cases {
		if _, err := NormalizeQuoteCandleBuildRequest(input); err == nil {
			t.Errorf("case %d: expected invalid request", index)
		}
	}
	if _, err := NormalizeQuoteCandleBuildRequest(valid); err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
}

func TestNormalizeQuoteCandleFilter(t *testing.T) {
	got, err := NormalizeQuoteCandleFilter(QuoteCandleFilter{Provider: "synthetic-stream", Instrument: " infy ", Interval: "1m"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Instrument != "INFY" || got.Limit != 25 || got.Offset != 0 {
		t.Fatalf("unexpected normalized filter: %+v", got)
	}
	if _, err := NormalizeQuoteCandleFilter(QuoteCandleFilter{Provider: "synthetic-stream", Instrument: "INFY", Interval: "1d"}); err == nil {
		t.Fatal("expected unsupported interval to be rejected")
	}
	if _, err := NormalizeQuoteCandleFilter(QuoteCandleFilter{Provider: "synthetic\nstream", Instrument: "INFY", Interval: "1m"}); err == nil {
		t.Fatal("expected control characters to be rejected")
	}
}

func TestBuildCandleRecordsNormalizesAndPreservesHistoricalVolume(t *testing.T) {
	at := time.Date(2026, 12, 17, 9, 15, 0, 0, time.FixedZone("IST", 19800))
	rows, err := buildCandleRecords(" offline-csv-fixture ", []marketdata.Candle{{
		Instrument: " infy ", Interval: "1M", Timestamp: at,
		Open: 100, High: 102, Low: 99, Close: 101, Volume: 120,
	}}, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("records = %d, want 1", len(rows))
	}
	got := rows[0]
	if got.Provider != "offline-csv-fixture" || got.Instrument != "INFY" || got.Interval != "1m" || got.SourceKind != "HISTORICAL_CANDLE" || got.VolumeStatus != "PROVIDED" || got.Volume != 120 || !got.IsFinal {
		t.Fatalf("unexpected persisted candle model: %+v", got)
	}
}

func TestBuildCandleRecordsRejectsDuplicateBatchIdentity(t *testing.T) {
	at := time.Date(2026, 12, 17, 9, 15, 0, 0, time.UTC)
	candle := marketdata.Candle{Instrument: "INFY", Interval: "1m", Timestamp: at, Open: 100, High: 102, Low: 99, Close: 101, Volume: 10}
	if _, err := buildCandleRecords("fixture", []marketdata.Candle{candle, candle}, true); err == nil || !strings.Contains(err.Error(), "duplicate candle identity") {
		t.Fatalf("expected duplicate identity error, got %v", err)
	}
}
