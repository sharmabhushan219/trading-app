// tgpaper runs a deterministic offline paper simulation against historical CSV.
// The included momentum strategy is a smoke-test example, not a recommendation.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/datasetaudit"
	"trading-gate-offline-data-proof/internal/datasetloader"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/papersimulation"
	"trading-gate-offline-data-proof/internal/papertrading"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/simulation"
	"trading-gate-offline-data-proof/internal/strategy"
)

type momentum struct {
	target     instruments.Instrument
	previous   float64
	seen       bool
	inPosition bool
}

func (m *momentum) Name() string { return "close-momentum-demo" }
func (m *momentum) EvaluateBatch(_ context.Context, batch replay.EventBatch) ([]strategy.Signal, error) {
	for _, event := range batch.Events {
		if !strings.EqualFold(event.Candle.Instrument, m.target.TradingSymbol) {
			continue
		}
		close := event.Candle.Close
		if !m.seen {
			m.previous, m.seen = close, true
			return nil, nil
		}
		var kind strategy.SignalKind
		if !m.inPosition && close > m.previous {
			kind = strategy.EntryCandidate
			m.inPosition = true
		} else if m.inPosition && close < m.previous {
			kind = strategy.ExitCandidate
			m.inPosition = false
		}
		m.previous = close
		if kind == "" {
			return nil, nil
		}
		target := m.target
		return []strategy.Signal{{Kind: kind, Bias: strategy.Bullish, TargetInstrument: &target, Reason: "demo close-to-close direction change"}}, nil
	}
	return nil, nil
}

func main() {
	masterPath := flag.String("master", "testdata/instrument_master.csv", "normalized instrument master CSV")
	inputPath := flag.String("input", "testdata/paper_equity_fixture.csv", "historical cash-equity candle CSV (used when --dataset is empty)")
	datasetPath := flag.String("dataset", "", "verified dataset directory; when set, --input is ignored")
	provider := flag.String("provider", "fixture", "provider namespace in instrument master")
	symbol := flag.String("symbol", "RELIANCE", "single cash-equity symbol to simulate")
	interval := flag.String("interval", "1m", "candle interval")
	dateText := flag.String("date", "2026-12-18", "exchange session date YYYY-MM-DD")
	from := flag.String("from", "09:15", "inclusive candle start HH:MM")
	to := flag.String("to", "09:20", "exclusive window end HH:MM")
	cashText := flag.String("cash", "100000", "starting simulated cash in rupees")
	quantity := flag.Int64("quantity", 1, "shares per entry")
	maxOrderText := flag.String("max-order-value", "0", "optional max order value in rupees; 0 disables")
	maxPositionText := flag.String("max-position-value", "0", "optional max position cost in rupees; 0 disables")
	maxGrossText := flag.String("max-gross-exposure", "0", "optional portfolio gross exposure limit in rupees; 0 disables")
	maxDailyLossText := flag.String("max-daily-loss", "0", "optional starting-to-current loss limit in rupees; 0 disables")
	reportPath := flag.String("report", "output/paper-simulation-report.json", "JSON report output path")
	flag.Parse()

	loc, err := time.LoadLocation("Asia/Kolkata")
	must(err)
	date, err := time.ParseInLocation("2006-01-02", *dateText, loc)
	must(err)
	master, err := instruments.LoadCSV(*masterPath, loc)
	must(err)
	target, err := master.FindByProviderSymbol(*provider, *symbol)
	must(err)
	if target.Type != instruments.TypeEquity {
		fatal("%s is not a cash equity", *symbol)
	}
	var candles []marketdata.Candle
	var sourceReport marketdata.Report
	var provenance *papersimulation.DatasetProvenance
	if strings.TrimSpace(*datasetPath) != "" {
		loaded, loadErr := datasetloader.Load(datasetloader.Config{DatasetPath: *datasetPath, Provider: *provider, Symbol: *symbol, Interval: *interval, Master: master, Location: loc})
		must(loadErr)
		candles, sourceReport = loaded.Candles, loaded.Source
		provenance = &papersimulation.DatasetProvenance{DatasetID: loaded.Inspection.Manifest.DatasetID, DatasetSHA256: loaded.Inspection.Manifest.DatasetSHA256, DatasetPath: *datasetPath}
	} else {
		candles, sourceReport, err = marketdata.ReadCSVWithOptions(*inputPath, marketdata.CSVReadOptions{Location: loc, TimestampConvention: marketdata.TimestampAtStart})
		must(err)
	}
	cash, err := papertrading.ParseMoney(*cashText)
	must(err)
	maxOrder, err := papertrading.ParseMoney(*maxOrderText)
	must(err)
	maxPosition, err := papertrading.ParseMoney(*maxPositionText)
	must(err)
	maxGross, err := papertrading.ParseMoney(*maxGrossText)
	must(err)
	maxDailyLoss, err := papertrading.ParseMoney(*maxDailyLossText)
	must(err)

	report, runErr := papersimulation.Run(context.Background(), papersimulation.Config{
		Dataset: provenance,
		Simulation: simulation.Config{Provider: *provider, Master: master, Candles: candles, SourceReport: sourceReport,
			Audit: datasetaudit.Config{Provider: *provider, SessionDate: date, WindowStart: *from, WindowEnd: *to, Location: loc,
				ExpectedSeries: []datasetaudit.SeriesKey{{Instrument: target.TradingSymbol, Interval: *interval}}}},
		Resolver: replay.FixedIntradayAvailabilityResolver{},
		Portfolio: papertrading.Config{StartingCash: cash, Risk: papertrading.RiskLimits{
			MaxOrderValue: maxOrder, MaxPositionValue: maxPosition,
			MaxGrossExposure: maxGross, MaxDailyLoss: maxDailyLoss,
		}},
		Strategy: &momentum{target: target}, EntryQuantity: *quantity,
	})
	must(papersimulation.SaveReportAt(*reportPath, report))
	fmt.Printf("Paper simulation: %s | audit=%s | orders=%d | fills=%d | cash=₹%.2f | equity=₹%.2f | realised P&L=₹%.2f | unrealised P&L=₹%.2f\n",
		report.Status, report.Pipeline.Audit.Status, len(report.Portfolio.Orders), len(report.Portfolio.Fills),
		float64(report.Portfolio.Cash)/100, float64(report.EndingEquity)/100,
		float64(report.Portfolio.RealisedPnL)/100, float64(report.UnrealisedPnL)/100)
	fmt.Printf("Report: %s\n", *reportPath)
	if provenance != nil {
		fmt.Printf("Verified dataset: %s (%s)\n", provenance.DatasetID, provenance.DatasetSHA256)
	}
	fmt.Println("OFFLINE PAPER SIMULATION ONLY — verified local dataset or historical CSV, cash equities, long-only; no live feed or broker orders.")
	if runErr != nil {
		fmt.Fprintln(os.Stderr, "simulation failed:", runErr)
		os.Exit(1)
	}
}
func must(err error) {
	if err != nil {
		fatal("%v", err)
	}
}
func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
