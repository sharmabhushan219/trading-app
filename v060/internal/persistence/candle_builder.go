package persistence

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"gorm.io/gorm"
	"trading-gate-offline-data-proof/internal/marketdata"
)

const maxQuoteEventsPerBuild = 100000

var ErrQuoteCandleEvidenceConflict = errors.New("an existing candle has different source-event evidence; existing history was not changed")

// QuoteCandleBuildRequest identifies one provider/instrument interval and a
// half-open time range. AsOf is server supplied by default and makes open
// buckets ineligible for persistence.
type QuoteCandleBuildRequest struct {
	Provider   string
	Instrument string
	Interval   string
	From       time.Time
	To         time.Time
	AsOf       time.Time
}

// QuoteCandleBuildReport records idempotent persistence outcomes.
type QuoteCandleBuildReport struct {
	Provider              string                              `json:"provider"`
	Instrument            string                              `json:"instrument"`
	Interval              string                              `json:"interval"`
	From                  time.Time                           `json:"from"`
	To                    time.Time                           `json:"to"`
	AsOf                  time.Time                           `json:"as_of"`
	EventsRead            int                                 `json:"events_read"`
	AcceptedEvents        int                                 `json:"accepted_events"`
	OutOfRangeEvents      int                                 `json:"out_of_range_events"`
	FutureEventsIgnored   int                                 `json:"future_events_ignored"`
	CandlesCreated        int                                 `json:"candles_created"`
	CandlesAlreadyPresent int                                 `json:"candles_already_present"`
	PendingBuckets        int                                 `json:"pending_buckets"`
	Conflicts             []QuoteCandleEvidenceConflictDetail `json:"conflicts"`
	SourceKind            string                              `json:"source_kind"`
	VolumeStatus          string                              `json:"volume_status"`
	VolumeExplanation     string                              `json:"volume_explanation"`
}

type QuoteCandleEvidenceConflictDetail struct {
	CandleStart        time.Time `json:"candle_start"`
	ExistingDigest     string    `json:"existing_digest"`
	IncomingDigest     string    `json:"incoming_digest"`
	ExistingEventCount int       `json:"existing_event_count"`
	IncomingEventCount int       `json:"incoming_event_count"`
}

type QuoteCandleFilter struct {
	Provider   string
	Instrument string
	Interval   string
	Limit      int
	Offset     int
}

type QuoteCandleListItem struct {
	ID               uint64    `json:"id"`
	Provider         string    `json:"provider"`
	Instrument       string    `json:"instrument"`
	Interval         string    `json:"interval"`
	CandleStart      time.Time `json:"candle_start"`
	Open             float64   `json:"open"`
	High             float64   `json:"high"`
	Low              float64   `json:"low"`
	Close            float64   `json:"close"`
	Volume           float64   `json:"volume"`
	IsFinal          bool      `json:"is_final"`
	SourceKind       string    `json:"source_kind"`
	VolumeStatus     string    `json:"volume_status"`
	SourceEventCount int       `json:"source_event_count"`
}

type QuoteCandlePage struct {
	Items      []QuoteCandleListItem `json:"items"`
	Total      int64                 `json:"total"`
	Limit      int                   `json:"limit"`
	Offset     int                   `json:"offset"`
	HasMore    bool                  `json:"has_more"`
	Provider   string                `json:"provider"`
	Instrument string                `json:"instrument"`
	Interval   string                `json:"interval"`
}

func NormalizeQuoteCandleBuildRequest(request QuoteCandleBuildRequest) (QuoteCandleBuildRequest, error) {
	request.Provider = strings.TrimSpace(request.Provider)
	request.Instrument = strings.ToUpper(strings.TrimSpace(request.Instrument))
	request.Interval = strings.ToLower(strings.TrimSpace(request.Interval))
	if request.Provider == "" || len(request.Provider) > 32 {
		return QuoteCandleBuildRequest{}, errors.New("provider is required and must be at most 32 characters")
	}
	if request.Instrument == "" || len(request.Instrument) > 100 {
		return QuoteCandleBuildRequest{}, errors.New("instrument is required and must be at most 100 characters")
	}
	for _, value := range []string{request.Provider, request.Instrument} {
		for _, char := range value {
			if unicode.IsControl(char) {
				return QuoteCandleBuildRequest{}, errors.New("provider and instrument must not contain control characters")
			}
		}
	}
	duration := time.Minute
	switch request.Interval {
	case "1m":
		duration = time.Minute
	case "5m":
		duration = 5 * time.Minute
	case "15m":
		duration = 15 * time.Minute
	default:
		return QuoteCandleBuildRequest{}, errors.New("interval must be one of 1m, 5m, or 15m")
	}
	if request.From.IsZero() || request.To.IsZero() || !request.From.Before(request.To) {
		return QuoteCandleBuildRequest{}, errors.New("from must be before to")
	}
	if request.To.Sub(request.From) > 31*24*time.Hour {
		return QuoteCandleBuildRequest{}, errors.New("aggregation range cannot exceed 31 days")
	}
	if request.From.UTC().UnixNano()%duration.Nanoseconds() != 0 || request.To.UTC().UnixNano()%duration.Nanoseconds() != 0 {
		return QuoteCandleBuildRequest{}, fmt.Errorf("from and to must align to %s boundaries", request.Interval)
	}
	if request.AsOf.IsZero() {
		request.AsOf = time.Now().UTC()
	}
	return request, nil
}

// BuildQuoteCandles reads stored quote snapshots and persists only closed
// buckets. Each candle is explicitly marked as quote-snapshot-derived, with
// unavailable volume and a deterministic digest of its source events.
func (r *Repository) BuildQuoteCandles(ctx context.Context, requested QuoteCandleBuildRequest) (QuoteCandleBuildReport, error) {
	if r == nil || r.db == nil {
		return QuoteCandleBuildReport{}, errors.New("repository is not initialized")
	}
	request, err := NormalizeQuoteCandleBuildRequest(requested)
	if err != nil {
		return QuoteCandleBuildReport{}, err
	}
	report := QuoteCandleBuildReport{
		Provider: request.Provider, Instrument: request.Instrument, Interval: request.Interval,
		From: request.From.UTC(), To: request.To.UTC(), AsOf: request.AsOf.UTC(),
		Conflicts: make([]QuoteCandleEvidenceConflictDetail, 0), SourceKind: marketdata.QuoteSnapshotSource,
		VolumeStatus:      marketdata.QuoteVolumeUnavailable,
		VolumeExplanation: "Quote snapshots provide last price but no traded quantity. Volume is stored as 0 with status UNAVAILABLE; it does not mean zero traded volume.",
	}

	err = r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize builds for the same provider/instrument/interval/range so two
		// dashboard requests cannot race to publish the same candle identities.
		lockKey := request.Provider + "|" + request.Instrument + "|" + request.Interval
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", lockKey).Error; err != nil {
			return fmt.Errorf("lock quote candle build: %w", err)
		}
		filterSourceEvents := func() *gorm.DB {
			return tx.Model(&MarketEvent{}).Where(
				"provider = ? AND instrument = ? AND event_type = ? AND exchange_time >= ? AND exchange_time < ?",
				request.Provider, request.Instrument, "QUOTE", request.From, request.To,
			)
		}
		var count int64
		if err := filterSourceEvents().Count(&count).Error; err != nil {
			return fmt.Errorf("count source quote events: %w", err)
		}
		if count > maxQuoteEventsPerBuild {
			return fmt.Errorf("source range contains %d quote events; maximum per build is %d", count, maxQuoteEventsPerBuild)
		}
		var events []MarketEvent
		if err := filterSourceEvents().Select("id, instrument, last_price, exchange_time").Order("exchange_time ASC, id ASC").Find(&events).Error; err != nil {
			return fmt.Errorf("read source quote events: %w", err)
		}
		report.EventsRead = len(events)
		samples := make([]marketdata.QuoteSample, 0, len(events))
		for _, event := range events {
			samples = append(samples, marketdata.QuoteSample{ID: event.ID, Instrument: event.Instrument, LastPrice: event.LastPrice, ExchangeTime: event.ExchangeTime})
		}
		aggregated, err := marketdata.AggregateQuoteSamples(samples, marketdata.QuoteAggregationConfig{
			Instrument: request.Instrument, Interval: request.Interval, From: request.From,
			To: request.To, AsOf: request.AsOf,
		})
		if err != nil {
			return fmt.Errorf("aggregate quote snapshots: %w", err)
		}
		report.AcceptedEvents = aggregated.Report.AcceptedEvents
		report.OutOfRangeEvents = aggregated.Report.OutOfRangeEvents
		report.FutureEventsIgnored = aggregated.Report.FutureEventsIgnored
		report.PendingBuckets = aggregated.Report.PendingBuckets

		var existingCandles []Candle
		if err := tx.Select("candle_start, source_kind, volume_status, source_event_count, source_event_digest").Where(
			"provider = ? AND instrument = ? AND interval = ? AND candle_start >= ? AND candle_start < ?",
			request.Provider, request.Instrument, request.Interval, request.From, request.To,
		).Find(&existingCandles).Error; err != nil {
			return fmt.Errorf("read existing candle evidence: %w", err)
		}
		existingByStart := make(map[int64]Candle, len(existingCandles))
		for _, existing := range existingCandles {
			existingByStart[existing.CandleStart.UTC().UnixNano()] = existing
		}
		toCreate := make([]Candle, 0, len(aggregated.Candles))
		for _, derived := range aggregated.Candles {
			existing, exists := existingByStart[derived.Candle.Timestamp.UTC().UnixNano()]
			if exists {
				if existing.SourceKind == derived.SourceKind && existing.VolumeStatus == derived.VolumeStatus &&
					existing.SourceEventCount == derived.SourceEventCount && existing.SourceEventDigest == derived.SourceEventDigest {
					report.CandlesAlreadyPresent++
					continue
				}
				report.Conflicts = append(report.Conflicts, QuoteCandleEvidenceConflictDetail{
					CandleStart: derived.Candle.Timestamp, ExistingDigest: existing.SourceEventDigest,
					IncomingDigest: derived.SourceEventDigest, ExistingEventCount: existing.SourceEventCount,
					IncomingEventCount: derived.SourceEventCount,
				})
				continue
			}
			toCreate = append(toCreate, Candle{
				Provider: request.Provider, Instrument: request.Instrument, Interval: request.Interval,
				CandleStart: derived.Candle.Timestamp, Open: derived.Candle.Open, High: derived.Candle.High,
				Low: derived.Candle.Low, Close: derived.Candle.Close, Volume: 0, IsFinal: true,
				SourceKind: derived.SourceKind, VolumeStatus: derived.VolumeStatus,
				SourceEventCount: derived.SourceEventCount, SourceEventDigest: derived.SourceEventDigest,
			})
		}
		if len(report.Conflicts) > 0 {
			return ErrQuoteCandleEvidenceConflict
		}
		if len(toCreate) > 0 {
			if err := tx.Create(&toCreate).Error; err != nil {
				return fmt.Errorf("persist quote-snapshot candles: %w", err)
			}
		}
		report.CandlesCreated = len(toCreate)
		return nil
	})
	if err != nil {
		return report, err
	}
	return report, nil
}

func NormalizeQuoteCandleFilter(filter QuoteCandleFilter) (QuoteCandleFilter, error) {
	filter.Provider = strings.TrimSpace(filter.Provider)
	filter.Instrument = strings.ToUpper(strings.TrimSpace(filter.Instrument))
	filter.Interval = strings.ToLower(strings.TrimSpace(filter.Interval))
	if filter.Provider == "" || filter.Instrument == "" {
		return QuoteCandleFilter{}, errors.New("provider and instrument are required")
	}
	if len(filter.Provider) > 32 || len(filter.Instrument) > 100 {
		return QuoteCandleFilter{}, errors.New("provider or instrument filter is too long")
	}
	for _, value := range []string{filter.Provider, filter.Instrument} {
		for _, char := range value {
			if unicode.IsControl(char) {
				return QuoteCandleFilter{}, errors.New("provider and instrument filters must not contain control characters")
			}
		}
	}
	if filter.Interval != "1m" && filter.Interval != "5m" && filter.Interval != "15m" {
		return QuoteCandleFilter{}, errors.New("interval must be one of 1m, 5m, or 15m")
	}
	if filter.Limit == 0 {
		filter.Limit = 25
	}
	if filter.Limit < 1 || filter.Limit > 100 {
		return QuoteCandleFilter{}, errors.New("limit must be between 1 and 100")
	}
	if filter.Offset < 0 || filter.Offset > 100000 {
		return QuoteCandleFilter{}, errors.New("offset must be between 0 and 100000")
	}
	return filter, nil
}

func (r *Repository) ListQuoteCandles(ctx context.Context, requested QuoteCandleFilter) (QuoteCandlePage, error) {
	if r == nil || r.db == nil {
		return QuoteCandlePage{}, errors.New("repository is not initialized")
	}
	filter, err := NormalizeQuoteCandleFilter(requested)
	if err != nil {
		return QuoteCandlePage{}, err
	}
	query := r.db.WithContext(ctx).Model(&Candle{}).Where(
		"provider = ? AND instrument = ? AND interval = ?", filter.Provider, filter.Instrument, filter.Interval,
	)
	page := QuoteCandlePage{
		Items: make([]QuoteCandleListItem, 0), Limit: filter.Limit, Offset: filter.Offset,
		Provider: filter.Provider, Instrument: filter.Instrument, Interval: filter.Interval,
	}
	if err := query.Count(&page.Total).Error; err != nil {
		return QuoteCandlePage{}, fmt.Errorf("count quote candles: %w", err)
	}
	if err := query.Select("id, provider, instrument, interval, candle_start, open, high, low, close, volume, is_final, source_kind, volume_status, source_event_count").
		Order("candle_start DESC, id DESC").Limit(filter.Limit).Offset(filter.Offset).Scan(&page.Items).Error; err != nil {
		return QuoteCandlePage{}, fmt.Errorf("read quote candles: %w", err)
	}
	page.HasMore = int64(filter.Offset+len(page.Items)) < page.Total
	return page, nil
}
