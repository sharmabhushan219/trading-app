package providerreplay

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
)

type fakeSource struct {
	name    string
	candles []marketdata.Candle
	err     error
}

func (f fakeSource) Name() string { return f.name }
func (f fakeSource) GetHistoricalCandles(ctx context.Context, _ marketdata.HistoricalRequest) ([]marketdata.Candle, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return f.candles, f.err
}

func testRequest() marketdata.HistoricalRequest {
	from := time.Date(2026, 12, 17, 9, 15, 0, 0, time.FixedZone("IST", 5*60*60+30*60))
	return marketdata.HistoricalRequest{Instrument: "NIFTY50", Interval: "15m", From: from, To: from.Add(45 * time.Minute)}
}

func testCandle(ts time.Time, close float64) marketdata.Candle {
	return marketdata.Candle{Instrument: "NIFTY50", Interval: "15m", Timestamp: ts, Open: close - 1, High: close + 2, Low: close - 2, Close: close, Volume: 100}
}

func TestRunFetchesAndReplaysChronologically(t *testing.T) {
	req := testRequest()
	source := fakeSource{name: "fake", candles: []marketdata.Candle{
		testCandle(req.From.Add(30*time.Minute), 103),
		testCandle(req.From, 101),
		testCandle(req.From.Add(15*time.Minute), 102),
	}}
	var got []time.Time
	result, err := Run(context.Background(), source, req, func(_ context.Context, event replay.Event) error {
		got = append(got, event.Timestamp)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ProviderName != "fake" {
		t.Fatalf("provider name = %q, want fake", result.ProviderName)
	}
	if result.Summary.EventCount != 3 {
		t.Fatalf("event count = %d, want 3", result.Summary.EventCount)
	}
	if len(got) != 3 || !got[0].Equal(req.From) || !got[1].Equal(req.From.Add(15*time.Minute)) || !got[2].Equal(req.From.Add(30*time.Minute)) {
		t.Fatalf("events were not replayed chronologically: %+v", got)
	}
}

func TestRunRejectsEmptyResult(t *testing.T) {
	_, err := Run(context.Background(), fakeSource{}, testRequest(), func(context.Context, replay.Event) error { return nil })
	if !errors.Is(err, ErrNoCandles) {
		t.Fatalf("error = %v, want ErrNoCandles", err)
	}
}

func TestRunRejectsWrongInstrument(t *testing.T) {
	req := testRequest()
	c := testCandle(req.From, 101)
	c.Instrument = "BANKNIFTY"
	_, err := Run(context.Background(), fakeSource{candles: []marketdata.Candle{c}}, req, func(context.Context, replay.Event) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "requested instrument") {
		t.Fatalf("expected instrument contract violation, got %v", err)
	}
}

func TestRunRejectsOutOfRangeCandle(t *testing.T) {
	req := testRequest()
	c := testCandle(req.To, 101) // To is exclusive.
	_, err := Run(context.Background(), fakeSource{candles: []marketdata.Candle{c}}, req, func(context.Context, replay.Event) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "outside requested range") {
		t.Fatalf("expected range contract violation, got %v", err)
	}
}

func TestRunRejectsDuplicateCandles(t *testing.T) {
	req := testRequest()
	c := testCandle(req.From, 101)
	_, err := Run(context.Background(), fakeSource{candles: []marketdata.Candle{c, c}}, req, func(context.Context, replay.Event) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "duplicate candle") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
}

func TestRunPropagatesSourceError(t *testing.T) {
	want := errors.New("provider unavailable")
	_, err := Run(context.Background(), fakeSource{err: want}, testRequest(), func(context.Context, replay.Event) error { return nil })
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want wrapped source error", err)
	}
}

func TestRunPropagatesHandlerError(t *testing.T) {
	req := testRequest()
	want := errors.New("consumer failed")
	_, err := Run(context.Background(), fakeSource{candles: []marketdata.Candle{testCandle(req.From, 101)}}, req, func(context.Context, replay.Event) error { return want })
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want wrapped handler error", err)
	}
}

func TestRunRejectsNilHandler(t *testing.T) {
	req := testRequest()
	_, err := Run(context.Background(), fakeSource{candles: []marketdata.Candle{testCandle(req.From, 101)}}, req, nil)
	if !errors.Is(err, ErrNilHandler) {
		t.Fatalf("error = %v, want ErrNilHandler", err)
	}
}

func TestRunHonoursCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := testRequest()
	_, err := Run(ctx, fakeSource{candles: []marketdata.Candle{testCandle(req.From, 101)}}, req, func(context.Context, replay.Event) error { return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}
