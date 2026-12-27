package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"gorm.io/gorm"
)

// MarketEventFilter contains the bounded filters accepted by the read-only
// market-events dashboard endpoint.
type MarketEventFilter struct {
	Provider   string
	Instrument string
	Limit      int
	Offset     int
}

// MarketEventListItem deliberately omits the raw provider payload. The UI only
// needs the normalized fields below; provider payloads remain internal evidence.
type MarketEventListItem struct {
	ID           uint64    `json:"id"`
	Provider     string    `json:"provider"`
	Instrument   string    `json:"instrument"`
	EventType    string    `json:"event_type"`
	ExchangeTime time.Time `json:"exchange_time"`
	ReceivedAt   time.Time `json:"received_at"`
	LastPrice    float64   `json:"last_price"`
	Bid          *float64  `json:"bid,omitempty"`
	Ask          *float64  `json:"ask,omitempty"`
}

// MarketEventPage is one deterministic page plus global filter choices and
// the latest received timestamp for the currently selected filters.
type MarketEventPage struct {
	Items            []MarketEventListItem `json:"items"`
	Total            int64                 `json:"total"`
	Limit            int                   `json:"limit"`
	Offset           int                   `json:"offset"`
	HasMore          bool                  `json:"has_more"`
	LatestReceivedAt *time.Time            `json:"latest_received_at,omitempty"`
	Providers        []string              `json:"providers"`
	Instruments      []string              `json:"instruments"`
}

// NormalizeMarketEventFilter validates filters and applies their canonical defaults.
func NormalizeMarketEventFilter(filter MarketEventFilter) (MarketEventFilter, error) {
	filter.Provider = strings.TrimSpace(filter.Provider)
	filter.Instrument = strings.ToUpper(strings.TrimSpace(filter.Instrument))
	if len(filter.Provider) > 32 || len(filter.Instrument) > 100 {
		return MarketEventFilter{}, errors.New("provider or instrument filter is too long")
	}
	for _, value := range []string{filter.Provider, filter.Instrument} {
		for _, r := range value {
			if unicode.IsControl(r) {
				return MarketEventFilter{}, errors.New("filters must not contain control characters")
			}
		}
	}
	if filter.Limit == 0 {
		filter.Limit = 25
	}
	if filter.Limit < 1 || filter.Limit > 100 {
		return MarketEventFilter{}, errors.New("limit must be between 1 and 100")
	}
	if filter.Offset < 0 || filter.Offset > 100000 {
		return MarketEventFilter{}, errors.New("offset must be between 0 and 100000")
	}
	return filter, nil
}

// ListMarketEvents returns a bounded page of normalized quote events. Each
// query is scoped to the request context and sorted by received time plus ID,
// ensuring stable pagination when timestamps are equal.
func (r *Repository) ListMarketEvents(ctx context.Context, requested MarketEventFilter) (MarketEventPage, error) {
	if r == nil || r.db == nil {
		return MarketEventPage{}, errors.New("repository is not initialized")
	}
	filter, err := NormalizeMarketEventFilter(requested)
	if err != nil {
		return MarketEventPage{}, err
	}
	newQuery := func() *gorm.DB {
		query := r.db.WithContext(ctx).Model(&MarketEvent{})
		if filter.Provider != "" {
			query = query.Where("provider = ?", filter.Provider)
		}
		if filter.Instrument != "" {
			query = query.Where("instrument = ?", filter.Instrument)
		}
		return query
	}

	page := MarketEventPage{
		Items: make([]MarketEventListItem, 0), Limit: filter.Limit,
		Offset: filter.Offset, Providers: make([]string, 0), Instruments: make([]string, 0),
	}
	if err := newQuery().Count(&page.Total).Error; err != nil {
		return MarketEventPage{}, fmt.Errorf("count market events: %w", err)
	}

	var latest sql.NullTime
	if err := newQuery().Select("MAX(received_at)").Scan(&latest).Error; err != nil {
		return MarketEventPage{}, fmt.Errorf("read latest market event time: %w", err)
	}
	if latest.Valid {
		timestamp := latest.Time
		page.LatestReceivedAt = &timestamp
	}

	if err := newQuery().Select("id, provider, instrument, event_type, exchange_time, received_at, last_price, bid, ask").
		Order("received_at DESC, id DESC").Limit(filter.Limit).Offset(filter.Offset).Scan(&page.Items).Error; err != nil {
		return MarketEventPage{}, fmt.Errorf("read market events: %w", err)
	}
	page.HasMore = int64(filter.Offset+len(page.Items)) < page.Total

	if err := r.db.WithContext(ctx).Model(&MarketEvent{}).Distinct("provider").Order("provider ASC").Pluck("provider", &page.Providers).Error; err != nil {
		return MarketEventPage{}, fmt.Errorf("list market event providers: %w", err)
	}
	if err := r.db.WithContext(ctx).Model(&MarketEvent{}).Distinct("instrument").Order("instrument ASC").Pluck("instrument", &page.Instruments).Error; err != nil {
		return MarketEventPage{}, fmt.Errorf("list market event instruments: %w", err)
	}
	return page, nil
}
