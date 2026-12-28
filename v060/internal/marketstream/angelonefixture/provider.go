// Package angelonefixture replays locally stored, simulated Angel One-style
// quote frames through Trading Gate's provider-neutral market stream contract.
// It is deliberately fixture-only: it has no network, authentication,
// credential, WebSocket, broker-session, or order functionality. The JSONL
// frame shape in this package is a Trading Gate test envelope, not a claim
// about the official SmartAPI wire protocol.
package angelonefixture

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"sync"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

const ProviderName = "angelone-simulated-stream"

const (
	FrameQuote      = "QUOTE"
	FrameHeartbeat  = "HEARTBEAT"
	FrameDisconnect = "DISCONNECT"
	FrameReconnect  = "RECONNECT"
)

const (
	StateDisconnected = "DISCONNECTED"
	StateConnected    = "CONNECTED"
	StateStopped      = "STOPPED"
)

// Frame is the versioned-at-the-fixture-boundary message shape used by offline
// tests. Timestamps must be RFC3339/RFC3339Nano. Price fields are expressed in
// rupees in this fixture format; no provider-specific binary scaling is used.
type Frame struct {
	Type         string    `json:"type"`
	Token        string    `json:"token,omitempty"`
	Sequence     uint64    `json:"sequence,omitempty"`
	ExchangeTime time.Time `json:"exchange_time,omitempty"`
	LastPrice    float64   `json:"last_price,omitempty"`
	Bid          *float64  `json:"bid,omitempty"`
	Ask          *float64  `json:"ask,omitempty"`
}

// SequencedQuote preserves the provider sequence alongside its normalized
// quote. The common marketpipe contract remains provider-neutral; reliability
// tooling consumes the sequence before the quote enters that contract.
type SequencedQuote struct {
	Sequence uint64
	Quote    marketdata.Quote
}

// Config supplies pre-decoded fixture frames and an explicit local token map.
// MaxReconnects bounds scripted reconnect transitions for deterministic tests.
type Config struct {
	Frames            []Frame
	TokenToInstrument map[string]string
	MaxReconnects     int
	Clock             func() time.Time
}

type Stats struct {
	FramesRead        int      `json:"frames_read"`
	QuotesEmitted     int      `json:"quotes_emitted"`
	Heartbeats        int      `json:"heartbeats"`
	Disconnects       int      `json:"disconnects"`
	Reconnects        int      `json:"reconnects"`
	ConnectionState   string   `json:"connection_state"`
	StatusTransitions []string `json:"status_transitions"`
}

type Provider struct {
	frames        []Frame
	tokenMap      map[string]string
	maxReconnects int
	clock         func() time.Time

	mu      sync.Mutex
	started bool
	stats   Stats
}

func New(config Config) (*Provider, error) {
	if len(config.Frames) == 0 {
		return nil, errors.New("at least one offline fixture frame is required")
	}
	if len(config.TokenToInstrument) == 0 {
		return nil, errors.New("a local token-to-instrument fixture map is required")
	}
	if config.MaxReconnects < 0 || config.MaxReconnects > 100 {
		return nil, errors.New("max reconnects must be between 0 and 100")
	}
	if config.Clock == nil {
		config.Clock = time.Now
	}

	frames := append([]Frame(nil), config.Frames...)
	for i := range frames {
		frames[i] = cloneFrame(frames[i])
	}
	tokenMap := make(map[string]string, len(config.TokenToInstrument))
	for token, instrument := range config.TokenToInstrument {
		token = strings.TrimSpace(token)
		instrument = normalizeInstrument(instrument)
		if token == "" || instrument == "" {
			return nil, errors.New("fixture token map contains an empty token or instrument")
		}
		if _, exists := tokenMap[token]; exists {
			return nil, fmt.Errorf("duplicate fixture token %q", token)
		}
		for existingToken, existingInstrument := range tokenMap {
			if existingInstrument == instrument && existingToken != token {
				return nil, fmt.Errorf("multiple fixture tokens map to instrument %q", instrument)
			}
		}
		tokenMap[token] = instrument
	}

	return &Provider{
		frames: frames, tokenMap: tokenMap, maxReconnects: config.MaxReconnects,
		clock: config.Clock,
		stats: Stats{ConnectionState: StateDisconnected, StatusTransitions: []string{}},
	}, nil
}

func (p *Provider) Name() string { return ProviderName }

// Stream replays normalized quotes through the provider-neutral interface.
// Sequence metadata is intentionally omitted from that common contract.
func (p *Provider) Stream(ctx context.Context, instruments []string, emit func(marketdata.Quote) error) error {
	if emit == nil {
		return errors.New("quote callback is required")
	}
	return p.StreamSequenced(ctx, instruments, func(item SequencedQuote) error {
		return emit(item.Quote)
	})
}

// StreamSequenced is the fixture-only extension used by reliability and replay
// tests. It preserves each quote's source sequence before normalization into
// marketpipe.Event. It still performs no network activity.
func (p *Provider) StreamSequenced(ctx context.Context, instruments []string, emit func(SequencedQuote) error) error {
	if p == nil {
		return errors.New("Angel One fixture provider is nil")
	}
	if ctx == nil {
		return errors.New("context is required")
	}
	if emit == nil {
		return errors.New("quote callback is required")
	}
	requested, err := normalizeRequested(instruments)
	if err != nil {
		return err
	}

	p.mu.Lock()
	if p.started {
		p.mu.Unlock()
		return errors.New("Angel One fixture provider can only be replayed once")
	}
	p.started = true
	p.mu.Unlock()

	p.transition(StateConnected)
	defer p.transition(StateStopped)
	for index, frame := range p.frames {
		if err := ctx.Err(); err != nil {
			return err
		}
		p.mu.Lock()
		p.stats.FramesRead++
		p.mu.Unlock()

		typeName := strings.ToUpper(strings.TrimSpace(frame.Type))
		switch typeName {
		case FrameHeartbeat:
			if err := validateControlFrame(frame); err != nil {
				return fmt.Errorf("fixture frame %d: %w", index+1, err)
			}
			if p.state() != StateConnected {
				return fmt.Errorf("fixture frame %d: heartbeat received while disconnected", index+1)
			}
			p.mu.Lock()
			p.stats.Heartbeats++
			p.mu.Unlock()

		case FrameDisconnect:
			if err := validateControlFrame(frame); err != nil {
				return fmt.Errorf("fixture frame %d: %w", index+1, err)
			}
			if p.state() != StateConnected {
				return fmt.Errorf("fixture frame %d: disconnect received while not connected", index+1)
			}
			p.mu.Lock()
			p.stats.Disconnects++
			p.mu.Unlock()
			p.transition(StateDisconnected)

		case FrameReconnect:
			if err := validateControlFrame(frame); err != nil {
				return fmt.Errorf("fixture frame %d: %w", index+1, err)
			}
			if p.state() != StateDisconnected {
				return fmt.Errorf("fixture frame %d: reconnect received while already connected", index+1)
			}
			p.mu.Lock()
			if p.stats.Reconnects >= p.maxReconnects {
				p.mu.Unlock()
				return fmt.Errorf("fixture frame %d: reconnect limit %d exceeded", index+1, p.maxReconnects)
			}
			p.stats.Reconnects++
			p.mu.Unlock()
			p.transition(StateConnected)

		case FrameQuote:
			if p.state() != StateConnected {
				return fmt.Errorf("fixture frame %d: quote received while disconnected", index+1)
			}
			quote, err := p.normalizeQuote(frame, requested)
			if err != nil {
				return fmt.Errorf("fixture frame %d: %w", index+1, err)
			}
			if err := emit(SequencedQuote{Sequence: frame.Sequence, Quote: quote}); err != nil {
				return fmt.Errorf("fixture frame %d: emit quote: %w", index+1, err)
			}
			p.mu.Lock()
			p.stats.QuotesEmitted++
			p.mu.Unlock()

		default:
			return fmt.Errorf("fixture frame %d: unsupported frame type %q", index+1, frame.Type)
		}
	}

	if p.state() != StateConnected {
		return errors.New("fixture ended while disconnected; a reconnect frame is required")
	}
	return nil
}

func (p *Provider) normalizeQuote(frame Frame, requested map[string]struct{}) (marketdata.Quote, error) {
	token := strings.TrimSpace(frame.Token)
	instrument, ok := p.tokenMap[token]
	if !ok {
		return marketdata.Quote{}, fmt.Errorf("unmapped fixture token %q", token)
	}
	if _, ok := requested[instrument]; !ok {
		return marketdata.Quote{}, fmt.Errorf("fixture emitted unrequested instrument %q", instrument)
	}
	if frame.ExchangeTime.IsZero() {
		return marketdata.Quote{}, errors.New("quote frame exchange_time is required")
	}
	if math.IsNaN(frame.LastPrice) || math.IsInf(frame.LastPrice, 0) || frame.LastPrice <= 0 {
		return marketdata.Quote{}, errors.New("quote frame last_price must be finite and positive")
	}
	received := p.clock()
	if received.IsZero() {
		return marketdata.Quote{}, errors.New("fixture clock returned a zero timestamp")
	}
	quote := marketdata.Quote{
		Instrument: instrument, SourceSequence: frame.Sequence, LastPrice: frame.LastPrice,
		Bid: cloneFloat(frame.Bid), Ask: cloneFloat(frame.Ask),
		ExchangeTime: frame.ExchangeTime.UTC(), ReceivedAt: received.UTC(),
	}
	if err := quote.Validate(); err != nil {
		return marketdata.Quote{}, fmt.Errorf("validate normalized quote: %w", err)
	}
	return quote, nil
}

func (p *Provider) transition(next string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	previous := p.stats.ConnectionState
	if previous == next {
		return
	}
	p.stats.StatusTransitions = append(p.stats.StatusTransitions, previous+"->"+next)
	p.stats.ConnectionState = next
}

func (p *Provider) state() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stats.ConnectionState
}

// Stats returns a defensive copy of replay counters and transition history.
func (p *Provider) Stats() Stats {
	if p == nil {
		return Stats{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	out := p.stats
	out.StatusTransitions = append([]string(nil), p.stats.StatusTransitions...)
	return out
}

// LoadJSONL loads a local fixture file. Blank lines are ignored; unknown JSON
// fields and trailing JSON values are rejected to catch fixture drift.
func LoadJSONL(reader io.Reader) ([]Frame, error) {
	if reader == nil {
		return nil, errors.New("fixture reader is required")
	}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	frames := make([]Frame, 0)
	line := 0
	for scanner.Scan() {
		line++
		content := strings.TrimSpace(scanner.Text())
		if content == "" {
			continue
		}
		decoder := json.NewDecoder(strings.NewReader(content))
		decoder.DisallowUnknownFields()
		var frame Frame
		if err := decoder.Decode(&frame); err != nil {
			return nil, fmt.Errorf("decode fixture line %d: %w", line, err)
		}
		var extra any
		if err := decoder.Decode(&extra); err != io.EOF {
			if err == nil {
				return nil, fmt.Errorf("decode fixture line %d: multiple JSON values", line)
			}
			return nil, fmt.Errorf("decode fixture line %d trailing data: %w", line, err)
		}
		frames = append(frames, frame)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read fixture: %w", err)
	}
	if len(frames) == 0 {
		return nil, errors.New("fixture contains no frames")
	}
	return frames, nil
}

func LoadTokenMap(reader io.Reader) (map[string]string, error) {
	if reader == nil {
		return nil, errors.New("token map reader is required")
	}
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	var mapping map[string]string
	if err := decoder.Decode(&mapping); err != nil {
		return nil, fmt.Errorf("decode token map: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, errors.New("token map contains multiple JSON values")
		}
		return nil, fmt.Errorf("token map trailing data: %w", err)
	}
	if len(mapping) == 0 {
		return nil, errors.New("token map is empty")
	}
	return mapping, nil
}

func validateControlFrame(frame Frame) error {
	if strings.TrimSpace(frame.Token) != "" || frame.Sequence != 0 || !frame.ExchangeTime.IsZero() || frame.LastPrice != 0 || frame.Bid != nil || frame.Ask != nil {
		return errors.New("control frame must not contain quote fields")
	}
	return nil
}

func normalizeRequested(symbols []string) (map[string]struct{}, error) {
	if len(symbols) == 0 {
		return nil, errors.New("at least one requested instrument is required")
	}
	out := make(map[string]struct{}, len(symbols))
	for _, symbol := range symbols {
		value := normalizeInstrument(symbol)
		if value == "" {
			return nil, errors.New("requested instruments must not be empty")
		}
		if _, exists := out[value]; exists {
			return nil, fmt.Errorf("duplicate requested instrument %q", value)
		}
		out[value] = struct{}{}
	}
	return out, nil
}

func normalizeInstrument(value string) string { return strings.ToUpper(strings.TrimSpace(value)) }

func cloneFrame(frame Frame) Frame {
	frame.Bid = cloneFloat(frame.Bid)
	frame.Ask = cloneFloat(frame.Ask)
	return frame
}

func cloneFloat(value *float64) *float64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
