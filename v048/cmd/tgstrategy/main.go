// tgstrategy is a diagnostic harness that proves the strategy interface can be
// driven by historical replay. It intentionally contains no trading rules.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/strategy"
)

type inspectionStrategy struct {
	observed int
}

func (s *inspectionStrategy) Name() string { return "inspection-only" }

func (s *inspectionStrategy) Evaluate(_ context.Context, _ replay.Event) ([]strategy.Signal, error) {
	s.observed++
	return nil, nil
}

func main() {
	input := flag.String("input", "testdata/sample_candles.csv", "input candle CSV")
	flag.Parse()

	candles, report, err := marketdata.ReadCSV(*input)
	if err != nil {
		log.Fatalf("read input: %v", err)
	}
	if len(report.Issues) > 0 {
		log.Fatalf("input contains %d validation issues; refusing to replay", len(report.Issues))
	}

	observer := &inspectionStrategy{}
	signalCount := 0
	handler, err := strategy.NewReplayHandler(observer, func(_ context.Context, signal strategy.Signal) error {
		signalCount++
		fmt.Printf("candidate: strategy=%s kind=%s bias=%s source=%s interval=%s at=%s reason=%q\n",
			signal.StrategyName, signal.Kind, signal.Bias, signal.SourceInstrument,
			signal.SourceInterval, signal.SourceTimestamp.Format("2006-01-02T15:04:05Z07:00"), signal.Reason)
		return nil
	})
	if err != nil {
		log.Fatalf("create strategy handler: %v", err)
	}

	summary, err := replay.Run(context.Background(), candles, replay.Config{}, handler)
	if err != nil {
		log.Fatalf("replay failed: %v", err)
	}

	fmt.Printf("Strategy harness: %s\n", observer.Name())
	fmt.Printf("Candles evaluated: %d\n", observer.observed)
	fmt.Printf("Candidate signals: %d\n", signalCount)
	fmt.Printf("Replay events: %d\n", summary.EventCount)
	fmt.Println("Note: inspection-only harness; no stock or options trading rules are implemented.")
}
