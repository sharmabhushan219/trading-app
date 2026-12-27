package aggregation

import (
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/marketdata"
)

func testLocation() *time.Location {
	return time.FixedZone("IST", 5*60*60+30*60)
}

func makeMinuteCandles(start time.Time, count int, instrument string) []marketdata.Candle {
	candles := make([]marketdata.Candle, 0, count)
	for i := 0; i < count; i++ {
		open := 100.0 + float64(i)
		candles = append(candles, marketdata.Candle{
			Instrument: instrument,
			Interval:   "1m",
			Timestamp:  start.Add(time.Duration(i) * time.Minute),
			Open:       open,
			High:       open + 2,
			Low:        open - 1,
			Close:      open + 1,
			Volume:     float64(10 + i),
		})
	}
	return candles
}

func TestAggregateFiveMinuteOHLCV(t *testing.T) {
	start := time.Date(2026, 12, 17, 9, 15, 0, 0, testLocation())
	result, err := Aggregate1m(makeMinuteCandles(start, 5, "SAMPLE_CE"), Config{
		TargetInterval:      "5m",
		TimestampConvention: TimestampAtStart,
		Location:            testLocation(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Candles) != 1 {
		t.Fatalf("expected one output candle, got %d", len(result.Candles))
	}
	got := result.Candles[0]
	if !got.Timestamp.Equal(start) {
		t.Fatalf("expected timestamp %s, got %s", start, got.Timestamp)
	}
	if got.Open != 100 || got.High != 106 || got.Low != 99 || got.Close != 105 || got.Volume != 60 {
		t.Fatalf("unexpected aggregated OHLCV: %+v", got)
	}
}

func TestEndTimestampInputIsNormalizedToCanonicalStartOutput(t *testing.T) {
	start := time.Date(2026, 12, 17, 9, 15, 0, 0, testLocation())
	input := makeMinuteCandles(start, 5, "SAMPLE_CE")
	for i := range input {
		input[i].Timestamp = input[i].Timestamp.Add(time.Minute)
	}
	result, err := Aggregate1m(input, Config{
		TargetInterval:      "5m",
		TimestampConvention: TimestampAtEnd,
		Location:            testLocation(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Candles) != 1 {
		t.Fatalf("expected one output candle, got %d", len(result.Candles))
	}
	if !result.Candles[0].Timestamp.Equal(start) {
		t.Fatalf("expected canonical start timestamp %s, got %s", start, result.Candles[0].Timestamp)
	}
}

func TestIncompleteBucketIsReportedAndNotEmitted(t *testing.T) {
	start := time.Date(2026, 12, 17, 9, 15, 0, 0, testLocation())
	result, err := Aggregate1m(makeMinuteCandles(start, 4, "SAMPLE_CE"), Config{
		TargetInterval: "5m",
		Location:       testLocation(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Candles) != 0 {
		t.Fatalf("expected incomplete bucket to be omitted, got %d candles", len(result.Candles))
	}
	if len(result.Report.IncompleteBuckets) != 1 {
		t.Fatalf("expected one incomplete bucket, got %+v", result.Report.IncompleteBuckets)
	}
	bucket := result.Report.IncompleteBuckets[0]
	if bucket.ExpectedCandles != 5 || bucket.ObservedCandles != 4 || len(bucket.MissingTimestamps) != 1 {
		t.Fatalf("unexpected incomplete bucket report: %+v", bucket)
	}
	if !bucket.MissingTimestamps[0].Equal(start.Add(4 * time.Minute)) {
		t.Fatalf("unexpected missing timestamp: %s", bucket.MissingTimestamps[0])
	}
}

func TestSessionAnchoredBuckets(t *testing.T) {
	start := time.Date(2026, 12, 17, 9, 15, 0, 0, testLocation())
	input := makeMinuteCandles(start, 10, "SAMPLE_CE")
	result, err := Aggregate1m(input, Config{
		TargetInterval: "5m",
		Location:       testLocation(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Candles) != 2 {
		t.Fatalf("expected two 5m candles, got %d", len(result.Candles))
	}
	if !result.Candles[0].Timestamp.Equal(start) || !result.Candles[1].Timestamp.Equal(start.Add(5*time.Minute)) {
		t.Fatalf("unexpected bucket timestamps: %s, %s", result.Candles[0].Timestamp, result.Candles[1].Timestamp)
	}
}

func TestRejectsDuplicateMinute(t *testing.T) {
	start := time.Date(2026, 12, 17, 9, 15, 0, 0, testLocation())
	input := makeMinuteCandles(start, 5, "SAMPLE_CE")
	input = append(input, input[0])
	_, err := Aggregate1m(input, Config{TargetInterval: "5m", Location: testLocation()})
	if err == nil {
		t.Fatal("expected duplicate source minute to be rejected")
	}
}

func TestRejectsUnsupportedInputInterval(t *testing.T) {
	start := time.Date(2026, 12, 17, 9, 15, 0, 0, testLocation())
	input := makeMinuteCandles(start, 1, "SAMPLE_CE")
	input[0].Interval = "5m"
	_, err := Aggregate1m(input, Config{TargetInterval: "15m", Location: testLocation()})
	if err == nil {
		t.Fatal("expected non-1m input to be rejected")
	}
}

func TestIgnoresOutOfSessionCandles(t *testing.T) {
	start := time.Date(2026, 12, 17, 9, 14, 0, 0, testLocation())
	input := makeMinuteCandles(start, 6, "SAMPLE_CE")
	result, err := Aggregate1m(input, Config{TargetInterval: "5m", Location: testLocation()})
	if err != nil {
		t.Fatal(err)
	}
	if result.Report.OutOfSessionCandles != 1 {
		t.Fatalf("expected one out-of-session candle, got %d", result.Report.OutOfSessionCandles)
	}
	if len(result.Candles) != 1 {
		t.Fatalf("expected one complete in-session bucket, got %d", len(result.Candles))
	}
}

func TestAggregateFifteenMinuteOHLCV(t *testing.T) {
	start := time.Date(2026, 12, 17, 9, 15, 0, 0, testLocation())
	result, err := Aggregate1m(makeMinuteCandles(start, 15, "SAMPLE_CE"), Config{
		TargetInterval: "15m",
		Location:       testLocation(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Candles) != 1 {
		t.Fatalf("expected one 15m candle, got %d", len(result.Candles))
	}
	got := result.Candles[0]
	if got.Open != 100 || got.High != 116 || got.Low != 99 || got.Close != 115 || got.Volume != 255 {
		t.Fatalf("unexpected 15m OHLCV: %+v", got)
	}
}
