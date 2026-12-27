package replay

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

func sampleCandles() []marketdata.Candle {
	base := time.Date(2026, 12, 17, 9, 15, 0, 0, time.FixedZone("IST", 5*60*60+30*60))
	return []marketdata.Candle{
		{Instrument: "SAMPLE_OPTION_CE", Interval: "1m", Timestamp: base.Add(time.Minute), Open: 113, High: 116, Low: 112.5, Close: 115.5, Volume: 920},
		{Instrument: "NIFTY50", Interval: "15m", Timestamp: base, Open: 26010, High: 26040, Low: 25995, Close: 26025, Volume: 120000},
		{Instrument: "SAMPLE_OPTION_PE", Interval: "5m", Timestamp: base, Open: 108, High: 110, Low: 106.5, Close: 107.5, Volume: 740},
		{Instrument: "SAMPLE_OPTION_CE", Interval: "1m", Timestamp: base, Open: 112, High: 114.5, Low: 111, Close: 113, Volume: 850},
	}
}

func TestRunOrdersEventsChronologicallyAndDeterministically(t *testing.T) {
	var got []string
	summary, err := Run(context.Background(), sampleCandles(), Config{}, func(_ context.Context, event Event) error {
		got = append(got, event.Candle.Instrument+"/"+event.Candle.Interval)
		if event.Sequence != len(got) {
			t.Fatalf("sequence = %d, want %d", event.Sequence, len(got))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"NIFTY50/15m",
		"SAMPLE_OPTION_CE/1m",
		"SAMPLE_OPTION_PE/5m",
		"SAMPLE_OPTION_CE/1m",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("events = %#v, want %#v", got, want)
	}
	if summary.EventCount != 4 {
		t.Fatalf("event count = %d, want 4", summary.EventCount)
	}
	if !reflect.DeepEqual(summary.Instruments, []string{"NIFTY50", "SAMPLE_OPTION_CE", "SAMPLE_OPTION_PE"}) {
		t.Fatalf("unexpected instruments: %#v", summary.Instruments)
	}
}

func TestRunFiltersInstrumentIntervalAndTimeRange(t *testing.T) {
	base := time.Date(2026, 12, 17, 9, 15, 0, 0, time.FixedZone("IST", 19800))
	var got []Event
	cfg := Config{
		From:        base,
		To:          base.Add(2 * time.Minute), // exclusive
		Instruments: []string{"SAMPLE_OPTION_CE"},
		Intervals:   []string{"1M"},
	}
	summary, err := Run(context.Background(), sampleCandles(), cfg, func(_ context.Context, event Event) error {
		got = append(got, event)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d events, want 2", len(got))
	}
	if !got[0].Timestamp.Equal(base) || !got[1].Timestamp.Equal(base.Add(time.Minute)) {
		t.Fatalf("unexpected timestamps: %v, %v", got[0].Timestamp, got[1].Timestamp)
	}
	if summary.EventCount != 2 {
		t.Fatalf("summary event count = %d, want 2", summary.EventCount)
	}
}

func TestRunRejectsInvalidTimeRange(t *testing.T) {
	base := time.Now()
	_, err := Run(context.Background(), sampleCandles(), Config{From: base, To: base}, func(context.Context, Event) error { return nil })
	if err == nil {
		t.Fatal("expected invalid time range error")
	}
}

func TestRunStopsWhenContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	_, err := Run(ctx, sampleCandles(), Config{}, func(context.Context, Event) error {
		calls++
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if calls != 1 {
		t.Fatalf("handler called %d times, want 1", calls)
	}
}

func TestRunReturnsHandlerError(t *testing.T) {
	wantErr := errors.New("test handler failure")
	_, err := Run(context.Background(), sampleCandles(), Config{}, func(context.Context, Event) error { return wantErr })
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want wrapped handler error", err)
	}
}

func TestRunRejectsNilHandler(t *testing.T) {
	_, err := Run(context.Background(), nil, Config{}, nil)
	if err == nil {
		t.Fatal("expected nil handler error")
	}
}

func TestRunNormalizesEventTimestampLocation(t *testing.T) {
	utc := time.Date(2026, 12, 17, 3, 45, 0, 0, time.UTC)
	candle := marketdata.Candle{Instrument: "NIFTY50", Interval: "15m", Timestamp: utc, Open: 100, High: 102, Low: 99, Close: 101, Volume: 10}
	var received Event
	_, err := Run(context.Background(), []marketdata.Candle{candle}, Config{}, func(_ context.Context, event Event) error {
		received = event
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if received.Timestamp.Location().String() != "Asia/Kolkata" {
		t.Fatalf("event timestamp location = %q, want Asia/Kolkata", received.Timestamp.Location())
	}
	if received.Timestamp.Hour() != 9 || received.Timestamp.Minute() != 15 {
		t.Fatalf("event local time = %s, want 09:15", received.Timestamp.Format(time.RFC3339))
	}
	if received.Instrument != nil {
		t.Fatal("raw replay must not claim that instrument metadata has been resolved")
	}
}

func TestRunRejectsDuplicateCandles(t *testing.T) {
	candles := sampleCandles()
	candles = append(candles, candles[0])
	_, err := Run(context.Background(), candles, Config{}, func(context.Context, Event) error { return nil })
	if err == nil {
		t.Fatal("expected duplicate candle to be rejected")
	}
}

func TestRunRejectsNonFiniteCandle(t *testing.T) {
	candle := sampleCandles()[0]
	candle.Close = math.NaN()
	_, err := Run(context.Background(), []marketdata.Candle{candle}, Config{}, func(context.Context, Event) error { return nil })
	if err == nil {
		t.Fatal("expected non-finite candle to be rejected")
	}
}

func TestCausalReplayUsesAvailabilityAndBatchesSameTimeEvents(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 18, 9, 15, 0, 0, loc)
	candles := []marketdata.Candle{
		{Instrument: "NIFTY50", Interval: "15m", Timestamp: start, Open: 100, High: 103, Low: 99, Close: 102, Volume: 10},
		{Instrument: "OPTION_CE", Interval: "1m", Timestamp: start, Open: 10, High: 11, Low: 9, Close: 10.5, Volume: 20},
		{Instrument: "OPTION_PE", Interval: "5m", Timestamp: start.Add(10 * time.Minute), Open: 8, High: 9, Low: 7, Close: 8.5, Volume: 30},
	}
	var batches []EventBatch
	summary, err := RunCausalBatches(context.Background(), candles, CausalConfig{Location: loc}, FixedIntradayAvailabilityResolver{}, func(_ context.Context, batch EventBatch) error {
		batches = append(batches, batch)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if summary.EventCount != 3 {
		t.Fatalf("event count = %d, want 3", summary.EventCount)
	}
	if summary.BatchCount != 2 {
		t.Fatalf("batch count = %d, want 2", summary.BatchCount)
	}
	if !batches[0].AvailableAt.Equal(start.Add(time.Minute)) {
		t.Fatalf("first availability = %s, want %s", batches[0].AvailableAt, start.Add(time.Minute))
	}
	if len(batches[0].Events) != 1 || batches[0].Events[0].Candle.Interval != "1m" {
		t.Fatalf("first batch should contain only completed 1m option candle: %+v", batches[0])
	}
	wantSecond := start.Add(15 * time.Minute)
	if !batches[1].AvailableAt.Equal(wantSecond) {
		t.Fatalf("second availability = %s, want %s", batches[1].AvailableAt, wantSecond)
	}
	if len(batches[1].Events) != 2 {
		t.Fatalf("second batch event count = %d, want 2", len(batches[1].Events))
	}
	if summary.FirstAvailableAt == nil || !summary.FirstAvailableAt.Equal(start.Add(time.Minute)) {
		t.Fatalf("unexpected first availability in summary: %+v", summary.FirstAvailableAt)
	}
}

func TestCausalReplayRejectsCalendarIntervalsWithoutSessionResolver(t *testing.T) {
	loc := time.FixedZone("IST", 19800)
	candle := marketdata.Candle{Instrument: "X", Interval: "1d", Timestamp: time.Date(2026, 12, 18, 0, 0, 0, 0, loc), Open: 10, High: 11, Low: 9, Close: 10.5, Volume: 1}
	_, err := RunCausalBatches(context.Background(), []marketdata.Candle{candle}, CausalConfig{}, FixedIntradayAvailabilityResolver{}, func(context.Context, EventBatch) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "session-aware availability resolver") {
		t.Fatalf("expected calendar interval to be rejected, got %v", err)
	}
}

func TestCausalReplayRejectsAvailabilityAtOrBeforeStart(t *testing.T) {
	loc := time.FixedZone("IST", 19800)
	start := time.Date(2026, 12, 18, 9, 15, 0, 0, loc)
	candle := marketdata.Candle{Instrument: "X", Interval: "1m", Timestamp: start, Open: 10, High: 11, Low: 9, Close: 10.5, Volume: 1}
	badResolver := resolverFunc(func(marketdata.Candle, *time.Location) (time.Time, error) { return start, nil })
	_, err := RunCausalBatches(context.Background(), []marketdata.Candle{candle}, CausalConfig{}, badResolver, func(context.Context, EventBatch) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "must be after candle start") {
		t.Fatalf("expected invalid availability to be rejected, got %v", err)
	}
}

type resolverFunc func(marketdata.Candle, *time.Location) (time.Time, error)

func (f resolverFunc) Resolve(c marketdata.Candle, loc *time.Location) (time.Time, error) {
	return f(c, loc)
}

func TestCausalConfigFiltersByAvailabilityTime(t *testing.T) {
	loc := time.FixedZone("IST", 19800)
	start := time.Date(2026, 12, 18, 9, 15, 0, 0, loc)
	candles := []marketdata.Candle{
		{Instrument: "X", Interval: "1m", Timestamp: start, Open: 10, High: 11, Low: 9, Close: 10.5, Volume: 1},
		{Instrument: "X", Interval: "1m", Timestamp: start.Add(time.Minute), Open: 10.5, High: 11, Low: 10, Close: 10.8, Volume: 1},
	}
	from := start.Add(2 * time.Minute)
	var count int
	_, err := RunCausalBatches(context.Background(), candles, CausalConfig{AvailableFrom: from, Location: loc}, FixedIntradayAvailabilityResolver{}, func(_ context.Context, batch EventBatch) error {
		count += len(batch.Events)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("delivered %d events, want 1 after availability filter", count)
	}
}

func TestDeliverBatchesRejectsNonChronologicalOrSplitSameTimeBatches(t *testing.T) {
	at := time.Date(2026, 12, 18, 9, 30, 0, 0, time.FixedZone("IST", 19800))
	candle := marketdata.Candle{Instrument: "X", Interval: "1m", Timestamp: at.Add(-time.Minute), Open: 10, High: 11, Low: 9, Close: 10.5, Volume: 1}
	event := Event{Sequence: 1, Timestamp: candle.Timestamp, AvailableAt: at, Candle: candle}
	batches := []EventBatch{
		{Sequence: 1, AvailableAt: at, Events: []Event{event}},
		{Sequence: 2, AvailableAt: at, Events: []Event{event}},
	}
	_, err := DeliverBatches(context.Background(), batches, func(context.Context, EventBatch) error { return nil })
	if err == nil {
		t.Fatal("expected two batches with the same availability time to be rejected")
	}
}

func TestDeliverBatchesRejectsEventAvailableBeforeCompletion(t *testing.T) {
	at := time.Date(2026, 12, 18, 9, 30, 0, 0, time.FixedZone("IST", 19800))
	candle := marketdata.Candle{Instrument: "X", Interval: "1m", Timestamp: at, Open: 10, High: 11, Low: 9, Close: 10.5, Volume: 1}
	event := Event{Sequence: 1, Timestamp: candle.Timestamp, AvailableAt: at, Candle: candle}
	_, err := DeliverBatches(context.Background(), []EventBatch{{Sequence: 1, AvailableAt: at, Events: []Event{event}}}, func(context.Context, EventBatch) error { return nil })
	if err == nil {
		t.Fatal("expected event available before completion to be rejected")
	}
}
