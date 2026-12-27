// Package marketstream defines provider-neutral, read-only streaming contracts.
package marketstream

import (
	"context"

	"trading-gate-offline-data-proof/internal/marketdata"
)

// QuoteStreamProvider emits normalized quotes to the supplied callback.
// Implementations must not expose order-placement methods.
type QuoteStreamProvider interface {
	Name() string
	Stream(ctx context.Context, instruments []string, emit func(marketdata.Quote) error) error
}
