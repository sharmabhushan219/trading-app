package marketdata

import (
	"testing"
	"time"
)

func TestAggregateQuoteSamplesBuildsDeterministicSnapshotCandle(t *testing.T) {
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 28, 9, 15, 0, 0, location)
	samples := []QuoteSample{
		{ID: 3, Instrument: "INFY", LastPrice: 101.25, ExchangeTime: start.Add(40 * time.Second)},
		{ID: 1, Instrument: "infy", LastPrice: 100, ExchangeTime: start.Add(5 * time.Second)},
		{ID: 2, Instrument: "INFY", LastPrice: 99.5, ExchangeTime: start.Add(20 * time.Second)},
	}
	config := QuoteAggregationConfig{Instrument: " infy ", Interval: "1m", From: start, To: start.Add(time.Minute), AsOf: start.Add(time.Minute)}

	first, err := AggregateQuoteSamples(samples, config)
	if err != nil {
		t.Fatal(err)
	}
	second, err := AggregateQuoteSamples([]QuoteSample{samples[2], samples[0], samples[1]}, config)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Candles) != 1 {
		t.Fatalf("got %d candles, want 1", len(first.Candles))
	}
	got := first.Candles[0]
	if got.Candle.Open != 100 || got.Candle.High != 101.25 || got.Candle.Low != 99.5 || got.Candle.Close != 101.25 {
		t.Fatalf("unexpected OHLC: %+v", got.Candle)
	}
	if got.Candle.Volume != 0 || got.VolumeStatus != QuoteVolumeUnavailable {
		t.Fatalf("quote snapshots must not fabricate volume: %+v", got)
	}
	if got.SourceKind != QuoteSnapshotSource || got.SourceEventCount != 3 || len(got.SourceEventDigest) != 64 {
		t.Fatalf("missing source evidence: %+v", got)
	}
	if got.SourceEventDigest != second.Candles[0].SourceEventDigest {
		t.Fatal("aggregation digest changed with input ordering")
	}
	if first.Report.AcceptedEvents != 3 || first.Report.CompletedBuckets != 1 || first.Report.OutputCandles != 1 {
		t.Fatalf("unexpected report: %+v", first.Report)
	}
}

func TestAggregateQuoteSamplesDefersOpenBucket(t *testing.T) {
	start := time.Date(2026, 12, 27, 12, 57, 0, 0, time.UTC)
	result, err := AggregateQuoteSamples([]QuoteSample{
		{ID: 1, Instrument: "INFY", LastPrice: 100, ExchangeTime: start.Add(10 * time.Second)},
	}, QuoteAggregationConfig{
		Instrument: "INFY", Interval: "1m", From: start, To: start.Add(time.Minute), AsOf: start.Add(30 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Candles) != 0 || result.Report.PendingBuckets != 1 {
		t.Fatalf("open bucket should not be persisted: %+v", result)
	}
}

func TestAggregateQuoteSamplesUsesNSEAlignedFiveMinuteBuckets(t *testing.T) {
	location, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 28, 9, 15, 0, 0, location)
	result, err := AggregateQuoteSamples([]QuoteSample{
		{ID: 1, Instrument: "TCS", LastPrice: 4000, ExchangeTime: start.Add(time.Minute)},
		{ID: 2, Instrument: "TCS", LastPrice: 4001, ExchangeTime: start.Add(4*time.Minute + 50*time.Second)},
	}, QuoteAggregationConfig{Instrument: "TCS", Interval: "5m", From: start, To: start.Add(5 * time.Minute), AsOf: start.Add(5 * time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Candles) != 1 || !result.Candles[0].Candle.Timestamp.Equal(start.UTC()) {
		t.Fatalf("unexpected NSE-aligned bucket: %+v", result)
	}
}

func TestAggregateQuoteSamplesRejectsInvalidInputs(t *testing.T) {
	start := time.Date(2026, 12, 27, 12, 57, 0, 0, time.UTC)
	base := QuoteAggregationConfig{Instrument: "INFY", Interval: "1m", From: start, To: start.Add(time.Minute), AsOf: start.Add(time.Minute)}
	valid := QuoteSample{ID: 1, Instrument: "INFY", LastPrice: 100, ExchangeTime: start.Add(10 * time.Second)}
	cases := []struct {
		name    string
		samples []QuoteSample
		config  QuoteAggregationConfig
	}{
		{name: "unsupported interval", samples: []QuoteSample{valid}, config: QuoteAggregationConfig{Instrument: "INFY", Interval: "2m", From: start, To: start.Add(time.Minute), AsOf: start.Add(time.Minute)}},
		{name: "unaligned range", samples: []QuoteSample{valid}, config: QuoteAggregationConfig{Instrument: "INFY", Interval: "1m", From: start.Add(time.Second), To: start.Add(time.Minute), AsOf: start.Add(time.Minute)}},
		{name: "duplicate event ID", samples: []QuoteSample{valid, valid}, config: base},
		{name: "wrong instrument", samples: []QuoteSample{{ID: 1, Instrument: "TCS", LastPrice: 100, ExchangeTime: valid.ExchangeTime}}, config: base},
		{name: "invalid price", samples: []QuoteSample{{ID: 1, Instrument: "INFY", LastPrice: 0, ExchangeTime: valid.ExchangeTime}}, config: base},
		{name: "zero event ID", samples: []QuoteSample{{ID: 0, Instrument: "INFY", LastPrice: 100, ExchangeTime: valid.ExchangeTime}}, config: base},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if _, err := AggregateQuoteSamples(test.samples, test.config); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestAggregateQuoteSamplesCountsFutureAndOutOfRangeEvents(t *testing.T) {
	start := time.Date(2026, 12, 27, 12, 57, 0, 0, time.UTC)
	result, err := AggregateQuoteSamples([]QuoteSample{
		{ID: 1, Instrument: "INFY", LastPrice: 100, ExchangeTime: start.Add(10 * time.Second)},
		{ID: 2, Instrument: "INFY", LastPrice: 101, ExchangeTime: start.Add(40 * time.Second)},
		{ID: 3, Instrument: "INFY", LastPrice: 102, ExchangeTime: start.Add(20 * time.Second)},
		{ID: 4, Instrument: "INFY", LastPrice: 103, ExchangeTime: start.Add(70 * time.Second)},
	}, QuoteAggregationConfig{Instrument: "INFY", Interval: "1m", From: start, To: start.Add(time.Minute), AsOf: start.Add(30 * time.Second)})
	if err != nil {
		t.Fatal(err)
	}
	if result.Report.FutureEventsIgnored != 1 || result.Report.OutOfRangeEvents != 1 || result.Report.PendingBuckets != 1 {
		t.Fatalf("unexpected event counters: %+v", result.Report)
	}
}
