package reliability

import (
	"context"
	"errors"
	"strings"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/marketstream/angelonefixture"
)

// SequencedSource is the fixture adapter's optional extension. Its explicit
// sequence is cross-checked against Quote.SourceSequence before filtering.
type SequencedSource interface {
	Name() string
	StreamSequenced(ctx context.Context, instruments []string, emit func(angelonefixture.SequencedQuote) error) error
}

// GuardedProvider drops duplicate, replayed, out-of-order and stale quotes
// before exposing the ordinary QuoteStreamProvider interface to marketpipe.
type GuardedProvider struct {
	source  SequencedSource
	monitor *Monitor
	name    string
}

func NewGuardedProvider(source SequencedSource, monitor *Monitor) (*GuardedProvider, error) {
	if source == nil {
		return nil, errors.New("sequenced stream source is required")
	}
	return NewGuardedProviderWithName(source, monitor, source.Name())
}

func NewGuardedProviderWithName(source SequencedSource, monitor *Monitor, providerName string) (*GuardedProvider, error) {
	if source == nil {
		return nil, errors.New("sequenced stream source is required")
	}
	if monitor == nil {
		return nil, errors.New("reliability monitor is required")
	}
	providerName = strings.TrimSpace(providerName)
	if providerName == "" {
		return nil, errors.New("guarded provider name is required")
	}
	return &GuardedProvider{source: source, monitor: monitor, name: providerName}, nil
}

func (p *GuardedProvider) Name() string {
	if p == nil {
		return ""
	}
	return p.name
}

func (p *GuardedProvider) Stream(ctx context.Context, instruments []string, emit func(marketdata.Quote) error) error {
	if p == nil || p.source == nil || p.monitor == nil {
		return errors.New("guarded stream provider is not initialized")
	}
	if ctx == nil {
		return errors.New("context is required")
	}
	if emit == nil {
		return errors.New("quote callback is required")
	}
	return p.source.StreamSequenced(ctx, instruments, func(item angelonefixture.SequencedQuote) error {
		if item.Quote.SourceSequence != item.Sequence {
			return errors.New("sequenced quote metadata does not match quote source_sequence")
		}
		decision, err := p.monitor.Observe(Observation{Sequence: item.Sequence, Quote: item.Quote})
		if err != nil {
			return err
		}
		if !decision.Accepted {
			return nil
		}
		return emit(item.Quote)
	})
}
