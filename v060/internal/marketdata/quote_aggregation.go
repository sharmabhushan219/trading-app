package marketdata

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	QuoteSnapshotSource    = "QUOTE_SNAPSHOT"
	QuoteVolumeUnavailable = "UNAVAILABLE"
)

// QuoteSample is one persisted, normalized last-price snapshot. It deliberately
// contains no volume because the market_events quote schema does not supply
// traded quantity.
type QuoteSample struct {
	ID           uint64
	Instrument   string
	LastPrice    float64
	ExchangeTime time.Time
}

// QuoteAggregationConfig bounds a deterministic quote-snapshot aggregation.
// From is inclusive and To is exclusive. Both must align to interval boundaries.
type QuoteAggregationConfig struct {
	Instrument string
	Interval   string
	From       time.Time
	To         time.Time
	AsOf       time.Time
}

// QuoteDerivedCandle labels its source so a snapshot-derived bar cannot be
// mistaken for an exchange trade candle. Volume is always unavailable here.
type QuoteDerivedCandle struct {
	Candle            Candle `json:"candle"`
	SourceKind        string `json:"source_kind"`
	VolumeStatus      string `json:"volume_status"`
	SourceEventCount  int    `json:"source_event_count"`
	SourceEventDigest string `json:"source_event_digest"`
}

// QuoteAggregationReport explains what was considered, emitted, or deferred.
type QuoteAggregationReport struct {
	Instrument          string    `json:"instrument"`
	Interval            string    `json:"interval"`
	From                time.Time `json:"from"`
	To                  time.Time `json:"to"`
	AsOf                time.Time `json:"as_of"`
	InputEvents         int       `json:"input_events"`
	OutOfRangeEvents    int       `json:"out_of_range_events"`
	FutureEventsIgnored int       `json:"future_events_ignored"`
	AcceptedEvents      int       `json:"accepted_events"`
	CompletedBuckets    int       `json:"completed_buckets"`
	PendingBuckets      int       `json:"pending_buckets"`
	OutputCandles       int       `json:"output_candles"`
	SourceKind          string    `json:"source_kind"`
	VolumeStatus        string    `json:"volume_status"`
	VolumeExplanation   string    `json:"volume_explanation"`
	TimestampConvention string    `json:"timestamp_convention"`
}

type QuoteAggregationResult struct {
	Candles []QuoteDerivedCandle   `json:"candles"`
	Report  QuoteAggregationReport `json:"report"`
}

type quoteBucket struct {
	start   time.Time
	samples []QuoteSample
}

// AggregateQuoteSamples converts persisted last-price snapshots into closed
// interval OHLC snapshots. It does not infer traded volume, synthesize missing
// events, or emit a still-open interval. Bucket boundaries are UTC epoch
// multiples; 1m, 5m and 15m therefore align with the NSE 09:15 IST session open.
func AggregateQuoteSamples(samples []QuoteSample, cfg QuoteAggregationConfig) (QuoteAggregationResult, error) {
	cfg.Instrument = strings.ToUpper(strings.TrimSpace(cfg.Instrument))
	cfg.Interval = strings.ToLower(strings.TrimSpace(cfg.Interval))
	if cfg.Instrument == "" {
		return QuoteAggregationResult{}, errors.New("instrument is required")
	}
	duration, err := quoteIntervalDuration(cfg.Interval)
	if err != nil {
		return QuoteAggregationResult{}, err
	}
	if cfg.From.IsZero() || cfg.To.IsZero() || !cfg.From.Before(cfg.To) {
		return QuoteAggregationResult{}, errors.New("from must be before to")
	}
	if cfg.AsOf.IsZero() {
		return QuoteAggregationResult{}, errors.New("as-of timestamp is required")
	}
	if cfg.To.Sub(cfg.From) > 31*24*time.Hour {
		return QuoteAggregationResult{}, errors.New("quote aggregation range cannot exceed 31 days")
	}
	from := cfg.From.UTC()
	to := cfg.To.UTC()
	asOf := cfg.AsOf.UTC()
	if !isAlignedQuoteBoundary(from, duration) || !isAlignedQuoteBoundary(to, duration) {
		return QuoteAggregationResult{}, fmt.Errorf("from and to must align to %s boundaries", cfg.Interval)
	}

	result := QuoteAggregationResult{Candles: make([]QuoteDerivedCandle, 0), Report: QuoteAggregationReport{
		Instrument: cfg.Instrument, Interval: cfg.Interval, From: from, To: to, AsOf: asOf,
		InputEvents: len(samples), SourceKind: QuoteSnapshotSource, VolumeStatus: QuoteVolumeUnavailable,
		VolumeExplanation:   "Quote snapshots contain last price but no traded quantity. Volume is stored as 0 with status UNAVAILABLE; it must not be interpreted as zero traded volume.",
		TimestampConvention: "CANDLE_START_UTC",
	}}

	ordered := append([]QuoteSample(nil), samples...)
	sort.Slice(ordered, func(i, j int) bool {
		if !ordered[i].ExchangeTime.Equal(ordered[j].ExchangeTime) {
			return ordered[i].ExchangeTime.Before(ordered[j].ExchangeTime)
		}
		return ordered[i].ID < ordered[j].ID
	})

	seenIDs := make(map[uint64]struct{}, len(ordered))
	buckets := make(map[int64]*quoteBucket)
	for index, sample := range ordered {
		if sample.ID == 0 {
			return QuoteAggregationResult{}, fmt.Errorf("sample %d has a zero event ID", index)
		}
		if _, exists := seenIDs[sample.ID]; exists {
			return QuoteAggregationResult{}, fmt.Errorf("duplicate quote event ID %d", sample.ID)
		}
		seenIDs[sample.ID] = struct{}{}
		if strings.ToUpper(strings.TrimSpace(sample.Instrument)) != cfg.Instrument {
			return QuoteAggregationResult{}, fmt.Errorf("event %d belongs to instrument %q, expected %q", sample.ID, sample.Instrument, cfg.Instrument)
		}
		if sample.ExchangeTime.IsZero() {
			return QuoteAggregationResult{}, fmt.Errorf("event %d has no exchange timestamp", sample.ID)
		}
		if sample.LastPrice <= 0 || math.IsNaN(sample.LastPrice) || math.IsInf(sample.LastPrice, 0) {
			return QuoteAggregationResult{}, fmt.Errorf("event %d has an invalid last price", sample.ID)
		}
		timestamp := sample.ExchangeTime.UTC()
		if timestamp.Before(from) || !timestamp.Before(to) {
			result.Report.OutOfRangeEvents++
			continue
		}
		if timestamp.After(asOf) {
			result.Report.FutureEventsIgnored++
			continue
		}
		bucketStart := floorQuoteBucket(timestamp, duration)
		key := bucketStart.UnixNano()
		bucket := buckets[key]
		if bucket == nil {
			bucket = &quoteBucket{start: bucketStart, samples: make([]QuoteSample, 0)}
			buckets[key] = bucket
		}
		bucket.samples = append(bucket.samples, sample)
	}

	bucketStarts := make([]int64, 0, len(buckets))
	for key := range buckets {
		bucketStarts = append(bucketStarts, key)
	}
	sort.Slice(bucketStarts, func(i, j int) bool { return bucketStarts[i] < bucketStarts[j] })

	for _, key := range bucketStarts {
		bucket := buckets[key]
		if bucket.start.Add(duration).After(asOf) {
			result.Report.PendingBuckets++
			continue
		}
		if len(bucket.samples) == 0 {
			continue
		}
		first := bucket.samples[0]
		candle := Candle{
			Instrument: cfg.Instrument, Interval: cfg.Interval, Timestamp: bucket.start,
			Open: first.LastPrice, High: first.LastPrice, Low: first.LastPrice,
			Close: first.LastPrice, Volume: 0,
		}
		digest := sha256.New()
		for _, sample := range bucket.samples {
			if sample.LastPrice > candle.High {
				candle.High = sample.LastPrice
			}
			if sample.LastPrice < candle.Low {
				candle.Low = sample.LastPrice
			}
			candle.Close = sample.LastPrice
			_, _ = fmt.Fprintf(digest, "%d|%s|%s\n", sample.ID, sample.ExchangeTime.UTC().Format(time.RFC3339Nano), formatQuotePrice(sample.LastPrice))
		}
		result.Candles = append(result.Candles, QuoteDerivedCandle{
			Candle: candle, SourceKind: QuoteSnapshotSource, VolumeStatus: QuoteVolumeUnavailable,
			SourceEventCount: len(bucket.samples), SourceEventDigest: hex.EncodeToString(digest.Sum(nil)),
		})
		result.Report.AcceptedEvents += len(bucket.samples)
		result.Report.CompletedBuckets++
	}
	result.Report.OutputCandles = len(result.Candles)
	return result, nil
}

func quoteIntervalDuration(interval string) (time.Duration, error) {
	switch interval {
	case "1m":
		return time.Minute, nil
	case "5m":
		return 5 * time.Minute, nil
	case "15m":
		return 15 * time.Minute, nil
	default:
		return 0, errors.New("quote snapshot aggregation supports only 1m, 5m, and 15m intervals")
	}
}

func isAlignedQuoteBoundary(value time.Time, duration time.Duration) bool {
	return value.UnixNano()%duration.Nanoseconds() == 0
}

func floorQuoteBucket(value time.Time, duration time.Duration) time.Time {
	unix := value.UTC().UnixNano()
	d := duration.Nanoseconds()
	return time.Unix(0, unix-unix%d).UTC()
}

func formatQuotePrice(value float64) string {
	return fmt.Sprintf("%.8f", value)
}
