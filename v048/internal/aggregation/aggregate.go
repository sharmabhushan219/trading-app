// Package aggregation converts validated one-minute candles into larger bars.
// It intentionally does not infer missing prices or fabricate no-trade bars.
package aggregation

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

// TimestampConvention is shared with marketdata. It describes only the input
// source convention. Aggregated Candle.Timestamp values are always canonical
// candle-start timestamps.
type TimestampConvention = marketdata.TimestampConvention

const (
	TimestampAtStart = marketdata.TimestampAtStart
	TimestampAtEnd   = marketdata.TimestampAtEnd
)

// Config controls aggregation. TimestampConvention describes input data; output timestamps are always candle-start. The default session is NSE regular hours
// (09:15-15:30 Asia/Kolkata). Location defaults to Asia/Kolkata.
type Config struct {
	TargetInterval      string
	TimestampConvention TimestampConvention
	Location            *time.Location
	SessionOpen         time.Duration
	SessionClose        time.Duration
}

// IncompleteBucket describes a target interval for which one or more
// one-minute source candles were absent. Such a bucket is not emitted.
type IncompleteBucket struct {
	Instrument        string      `json:"instrument"`
	Interval          string      `json:"interval"`
	Start             time.Time   `json:"start"`
	End               time.Time   `json:"end"`
	ExpectedCandles   int         `json:"expected_candles"`
	ObservedCandles   int         `json:"observed_candles"`
	MissingTimestamps []time.Time `json:"missing_timestamps"`
}

// Report records the result of aggregation. OutOfSessionCandles are ignored;
// incomplete buckets are reported and excluded rather than filled in.
type Report struct {
	InputCandles              int                 `json:"input_candles"`
	OutputCandles             int                 `json:"output_candles"`
	OutOfSessionCandles       int                 `json:"out_of_session_candles"`
	IncompleteBuckets         []IncompleteBucket  `json:"incomplete_buckets"`
	InputTimestampConvention  TimestampConvention `json:"input_timestamp_convention"`
	OutputTimestampConvention TimestampConvention `json:"output_timestamp_convention"`
}

// Result contains aggregated candles and a report.
type Result struct {
	Candles []marketdata.Candle `json:"candles"`
	Report  Report              `json:"report"`
}

type bucketKey struct {
	instrument string
	startUnix  int64
}

type bucket struct {
	instrument string
	interval   string
	start      time.Time
	minutes    map[int]marketdata.Candle
}

// Aggregate1m converts 1-minute candles into complete 5-minute or 15-minute
// candles. Input candles must already have passed marketdata validation.
// TimestampConvention describes the input timestamps; output timestamps are
// always normalized to candle-start semantics. Duplicate source minutes and
// invalid configuration return errors. Missing source minutes make a bucket
// incomplete; those buckets are reported, not emitted. No prices or volumes
// are synthesized.
func Aggregate1m(input []marketdata.Candle, cfg Config) (Result, error) {
	cfg, targetDuration, targetMinutes, err := normalizeConfig(cfg)
	if err != nil {
		return Result{}, err
	}

	result := Result{Candles: []marketdata.Candle{}, Report: Report{
		InputCandles: len(input), IncompleteBuckets: []IncompleteBucket{},
		InputTimestampConvention: cfg.TimestampConvention, OutputTimestampConvention: TimestampAtStart,
	}}
	buckets := make(map[bucketKey]*bucket)
	seenMinutes := make(map[string]struct{}, len(input))

	for i, candle := range input {
		if strings.ToLower(strings.TrimSpace(candle.Interval)) != "1m" && strings.ToLower(strings.TrimSpace(candle.Interval)) != "minute" {
			return Result{}, fmt.Errorf("input candle %d has interval %q; Aggregate1m accepts only 1m candles", i, candle.Interval)
		}
		if strings.TrimSpace(candle.Instrument) == "" {
			return Result{}, fmt.Errorf("input candle %d has an empty instrument", i)
		}
		if candle.Timestamp.IsZero() {
			return Result{}, fmt.Errorf("input candle %d has a zero timestamp", i)
		}
		if err := marketdata.ValidateCandle(candle); err != nil {
			return Result{}, fmt.Errorf("input candle %d (%s): %w", i, candle.Instrument, err)
		}
		if candle.Timestamp.Second() != 0 || candle.Timestamp.Nanosecond() != 0 {
			return Result{}, fmt.Errorf("input candle %d timestamp %s is not aligned to a whole minute", i, candle.Timestamp.Format(time.RFC3339Nano))
		}

		candleStart := candle.Timestamp
		if cfg.TimestampConvention == TimestampAtEnd {
			candleStart = candleStart.Add(-time.Minute)
		}
		localStart := candleStart.In(cfg.Location)
		sessionStart := time.Date(localStart.Year(), localStart.Month(), localStart.Day(), 0, 0, 0, 0, cfg.Location).Add(cfg.SessionOpen)
		sessionEnd := time.Date(localStart.Year(), localStart.Month(), localStart.Day(), 0, 0, 0, 0, cfg.Location).Add(cfg.SessionClose)

		if localStart.Before(sessionStart) || !localStart.Before(sessionEnd) || localStart.Add(time.Minute).After(sessionEnd) {
			result.Report.OutOfSessionCandles++
			continue
		}

		minutesFromOpen := int(localStart.Sub(sessionStart) / time.Minute)
		bucketOffset := (minutesFromOpen / targetMinutes) * targetMinutes
		bucketStart := sessionStart.Add(time.Duration(bucketOffset) * time.Minute)
		minuteIndex := minutesFromOpen - bucketOffset
		key := bucketKey{instrument: candle.Instrument, startUnix: bucketStart.UTC().UnixNano()}

		minuteKey := fmt.Sprintf("%s|%d", candle.Instrument, localStart.UTC().UnixNano())
		if _, exists := seenMinutes[minuteKey]; exists {
			return Result{}, fmt.Errorf("duplicate 1m candle for %s at %s", candle.Instrument, localStart.Format(time.RFC3339))
		}
		seenMinutes[minuteKey] = struct{}{}

		b := buckets[key]
		if b == nil {
			b = &bucket{
				instrument: candle.Instrument,
				interval:   cfg.TargetInterval,
				start:      bucketStart,
				minutes:    make(map[int]marketdata.Candle, targetMinutes),
			}
			buckets[key] = b
		}
		b.minutes[minuteIndex] = candle
	}

	ordered := make([]*bucket, 0, len(buckets))
	for _, b := range buckets {
		ordered = append(ordered, b)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if !ordered[i].start.Equal(ordered[j].start) {
			return ordered[i].start.Before(ordered[j].start)
		}
		return ordered[i].instrument < ordered[j].instrument
	})

	for _, b := range ordered {
		if len(b.minutes) != targetMinutes {
			missing := make([]time.Time, 0, targetMinutes-len(b.minutes))
			for minuteIndex := 0; minuteIndex < targetMinutes; minuteIndex++ {
				if _, ok := b.minutes[minuteIndex]; !ok {
					missingStart := b.start.Add(time.Duration(minuteIndex) * time.Minute)
					if cfg.TimestampConvention == TimestampAtEnd {
						missingStart = missingStart.Add(time.Minute)
					}
					missing = append(missing, missingStart)
				}
			}
			result.Report.IncompleteBuckets = append(result.Report.IncompleteBuckets, IncompleteBucket{
				Instrument:        b.instrument,
				Interval:          cfg.TargetInterval,
				Start:             outputBucketTimestamp(b.start, targetDuration, TimestampAtStart),
				End:               outputBucketTimestamp(b.start, targetDuration, TimestampAtEnd),
				ExpectedCandles:   targetMinutes,
				ObservedCandles:   len(b.minutes),
				MissingTimestamps: missing,
			})
			continue
		}

		var aggregated marketdata.Candle
		for minuteIndex := 0; minuteIndex < targetMinutes; minuteIndex++ {
			source, ok := b.minutes[minuteIndex]
			if !ok {
				// Defensive: the map length and index coverage should agree.
				return Result{}, errors.New("internal aggregation error: complete bucket has a missing minute")
			}
			if minuteIndex == 0 {
				aggregated = marketdata.Candle{
					Instrument: b.instrument,
					Interval:   cfg.TargetInterval,
					Open:       source.Open,
					High:       source.High,
					Low:        source.Low,
					Close:      source.Close,
					Volume:     source.Volume,
				}
			} else {
				if source.High > aggregated.High {
					aggregated.High = source.High
				}
				if source.Low < aggregated.Low {
					aggregated.Low = source.Low
				}
				aggregated.Close = source.Close
				aggregated.Volume += source.Volume
			}
		}
		aggregated.Timestamp = outputBucketTimestamp(b.start, targetDuration, TimestampAtStart)
		result.Candles = append(result.Candles, aggregated)
	}

	result.Report.OutputCandles = len(result.Candles)
	return result, nil
}

func normalizeConfig(cfg Config) (Config, time.Duration, int, error) {
	if cfg.TimestampConvention == "" {
		cfg.TimestampConvention = TimestampAtStart
	}
	if cfg.TimestampConvention != TimestampAtStart && cfg.TimestampConvention != TimestampAtEnd {
		return Config{}, 0, 0, fmt.Errorf("timestamp convention must be %q or %q", TimestampAtStart, TimestampAtEnd)
	}
	if cfg.Location == nil {
		loc, err := time.LoadLocation("Asia/Kolkata")
		if err != nil {
			return Config{}, 0, 0, fmt.Errorf("load Asia/Kolkata timezone: %w", err)
		}
		cfg.Location = loc
	}
	if cfg.SessionOpen == 0 {
		cfg.SessionOpen = 9*time.Hour + 15*time.Minute
	}
	if cfg.SessionClose == 0 {
		cfg.SessionClose = 15*time.Hour + 30*time.Minute
	}
	if cfg.SessionOpen < 0 || cfg.SessionClose > 24*time.Hour || cfg.SessionClose <= cfg.SessionOpen {
		return Config{}, 0, 0, errors.New("session must have 0 <= open < close <= 24h")
	}
	if cfg.TargetInterval != "5m" && cfg.TargetInterval != "15m" {
		return Config{}, 0, 0, errors.New("target interval must be 5m or 15m")
	}
	minutes := 5
	if cfg.TargetInterval == "15m" {
		minutes = 15
	}
	return cfg, time.Duration(minutes) * time.Minute, minutes, nil
}

func outputBucketTimestamp(bucketStart time.Time, duration time.Duration, convention TimestampConvention) time.Time {
	if convention == TimestampAtEnd {
		return bucketStart.Add(duration)
	}
	return bucketStart
}
