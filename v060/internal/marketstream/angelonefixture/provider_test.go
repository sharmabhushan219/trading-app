package angelonefixture

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/marketpipe"
)

type memorySink struct{ events []marketpipe.Event }

func (s *memorySink) Publish(_ context.Context, event marketpipe.Event) error {
	s.events = append(s.events, event)
	return nil
}

func ist(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func quoteFrame(at time.Time, price float64) Frame {
	bid, ask := price-0.5, price+0.5
	return Frame{Type: FrameQuote, Token: "2885", ExchangeTime: at, LastPrice: price, Bid: &bid, Ask: &ask}
}

func newTestProvider(t *testing.T, frames []Frame, maxReconnects int) *Provider {
	t.Helper()
	provider, err := New(Config{
		Frames:            frames,
		TokenToInstrument: map[string]string{"2885": "RELIANCE"},
		MaxReconnects:     maxReconnects,
		Clock:             func() time.Time { return time.Date(2026, 12, 28, 10, 0, 0, 0, time.FixedZone("IST", 5*3600+1800)) },
	})
	if err != nil {
		t.Fatal(err)
	}
	return provider
}

func TestFixtureReplayUsesCommonMarketPipeline(t *testing.T) {
	loc := ist(t)
	at1 := time.Date(2026, 12, 28, 9, 15, 0, 0, loc)
	at2 := time.Date(2026, 12, 28, 9, 16, 0, 0, loc)
	provider := newTestProvider(t, []Frame{
		quoteFrame(at1, 1500),
		{Type: FrameHeartbeat},
		{Type: FrameDisconnect},
		{Type: FrameReconnect},
		quoteFrame(at2, 1500.25),
	}, 1)
	sink := &memorySink{}
	pipeline, err := marketpipe.New(sink, marketpipe.Config{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := pipeline.CaptureQuoteStream(context.Background(), provider, []string{"reliance"})
	if err != nil {
		t.Fatal(err)
	}
	if result.EventsRead != 2 || result.EventsPublished != 2 || result.Source != ProviderName {
		t.Fatalf("unexpected pipeline result: %+v", result)
	}
	if len(sink.events) != 2 {
		t.Fatalf("got %d events", len(sink.events))
	}
	first := sink.events[0]
	if first.Kind != marketpipe.KindQuote || first.Instrument != "RELIANCE" || first.Quote == nil {
		t.Fatalf("unexpected normalized event: %+v", first)
	}
	if first.ExchangeTime.Location() != time.UTC || first.ReceivedAt.Location() != time.UTC {
		t.Fatalf("timestamps should be normalized to UTC: exchange=%s received=%s", first.ExchangeTime.Location(), first.ReceivedAt.Location())
	}
	stats := provider.Stats()
	if stats.FramesRead != 5 || stats.QuotesEmitted != 2 || stats.Heartbeats != 1 || stats.Disconnects != 1 || stats.Reconnects != 1 || stats.ConnectionState != StateStopped {
		t.Fatalf("unexpected replay stats: %+v", stats)
	}
	if len(stats.StatusTransitions) != 4 {
		t.Fatalf("unexpected status transitions: %+v", stats.StatusTransitions)
	}
}

func TestStreamRejectsQuoteDuringDisconnect(t *testing.T) {
	provider := newTestProvider(t, []Frame{{Type: FrameDisconnect}, quoteFrame(time.Now(), 100)}, 1)
	err := provider.Stream(context.Background(), []string{"RELIANCE"}, func(marketdata.Quote) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "while disconnected") {
		t.Fatalf("got %v", err)
	}
}

func TestStreamEnforcesReconnectLimit(t *testing.T) {
	provider := newTestProvider(t, []Frame{{Type: FrameDisconnect}, {Type: FrameReconnect}, {Type: FrameDisconnect}, {Type: FrameReconnect}}, 1)
	err := provider.Stream(context.Background(), []string{"RELIANCE"}, func(marketdata.Quote) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "reconnect limit") {
		t.Fatalf("got %v", err)
	}
}

func TestStreamRejectsUnknownAndUnrequestedTokens(t *testing.T) {
	unknown := newTestProvider(t, []Frame{{Type: FrameQuote, Token: "999", ExchangeTime: time.Now(), LastPrice: 10}}, 0)
	if err := unknown.Stream(context.Background(), []string{"RELIANCE"}, func(marketdata.Quote) error { return nil }); err == nil || !strings.Contains(err.Error(), "unmapped") {
		t.Fatalf("expected unmapped token error, got %v", err)
	}
	unrequested := newTestProvider(t, []Frame{quoteFrame(time.Now(), 10)}, 0)
	if err := unrequested.Stream(context.Background(), []string{"INFY"}, func(marketdata.Quote) error { return nil }); err == nil || !strings.Contains(err.Error(), "unrequested") {
		t.Fatalf("expected unrequested instrument error, got %v", err)
	}
}

func TestStreamPropagatesCallbackFailure(t *testing.T) {
	provider := newTestProvider(t, []Frame{quoteFrame(time.Now(), 10)}, 0)
	want := errors.New("sink unavailable")
	err := provider.Stream(context.Background(), []string{"RELIANCE"}, func(marketdata.Quote) error { return want })
	if err == nil || !strings.Contains(err.Error(), want.Error()) {
		t.Fatalf("got %v", err)
	}
	if got := provider.Stats().QuotesEmitted; got != 0 {
		t.Fatalf("emitted count = %d, want 0", got)
	}
}

func TestLoadJSONLStrictlyDecodesFrames(t *testing.T) {
	good := `{"type":"QUOTE","token":"2885","exchange_time":"2026-12-28T09:15:00+05:30","last_price":100}`
	frames, err := LoadJSONL(strings.NewReader(good + "\n"))
	if err != nil || len(frames) != 1 {
		t.Fatalf("frames=%v err=%v", frames, err)
	}
	if _, err := LoadJSONL(strings.NewReader(`{"type":"QUOTE","unexpected":true}`)); err == nil {
		t.Fatal("expected unknown field to be rejected")
	}
	if _, err := LoadJSONL(strings.NewReader(`{"type":"QUOTE"} {"type":"HEARTBEAT"}`)); err == nil {
		t.Fatal("expected multiple JSON values on one line to be rejected")
	}
}

func TestProviderIsSingleUseAndRequiresReconnectAtEOF(t *testing.T) {
	provider := newTestProvider(t, []Frame{{Type: FrameHeartbeat}}, 0)
	if err := provider.Stream(context.Background(), []string{"RELIANCE"}, func(marketdata.Quote) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := provider.Stream(context.Background(), []string{"RELIANCE"}, func(marketdata.Quote) error { return nil }); err == nil || !strings.Contains(err.Error(), "only be replayed once") {
		t.Fatalf("expected single-use error, got %v", err)
	}
	provider2 := newTestProvider(t, []Frame{{Type: FrameDisconnect}}, 0)
	if err := provider2.Stream(context.Background(), []string{"RELIANCE"}, func(marketdata.Quote) error { return nil }); err == nil || !strings.Contains(err.Error(), "ended while disconnected") {
		t.Fatalf("expected disconnected EOF error, got %v", err)
	}
}

func TestBundledFixtureLoadsAndReplaysIntoPipeline(t *testing.T) {
	fixturePath := "../../../testdata/angelone_stream_fixture.jsonl"
	fixtureFile, err := os.Open(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	frames, loadErr := LoadJSONL(fixtureFile)
	closeErr := fixtureFile.Close()
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}

	mapFile, err := os.Open("../../../testdata/angelone_stream_token_map.json")
	if err != nil {
		t.Fatal(err)
	}
	tokenMap, loadErr := LoadTokenMap(mapFile)
	closeErr = mapFile.Close()
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}

	provider, err := New(Config{Frames: frames, TokenToInstrument: tokenMap, MaxReconnects: 2})
	if err != nil {
		t.Fatal(err)
	}
	sink := &memorySink{}
	pipeline, err := marketpipe.New(sink, marketpipe.Config{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := pipeline.CaptureQuoteStream(context.Background(), provider, []string{"RELIANCE"})
	if err != nil {
		t.Fatal(err)
	}
	if result.EventsRead != 3 || result.EventsPublished != 3 || len(sink.events) != 3 {
		t.Fatalf("unexpected fixture replay result: result=%+v events=%d", result, len(sink.events))
	}
	stats := provider.Stats()
	if stats.Heartbeats != 1 || stats.Disconnects != 1 || stats.Reconnects != 1 || stats.ConnectionState != StateStopped {
		t.Fatalf("unexpected fixture status report: %+v", stats)
	}
}
