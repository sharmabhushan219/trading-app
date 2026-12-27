// tgresearchcontext builds completed daily/weekly/monthly cash-equity context
// from a local historical CSV. It performs no network access or order actions.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata"
	"trading-gate-offline-data-proof/internal/researchcontext"
	"trading-gate-offline-data-proof/internal/sessioncalendar"
)

func main() {
	input := flag.String("input", "", "local historical daily-candle CSV")
	masterPath := flag.String("master", "testdata/instrument_master.csv", "normalized instrument master CSV")
	provider := flag.String("provider", "fixture", "provider namespace in instrument master")
	asOfText := flag.String("as-of", "", "exclusive exchange-local cutoff YYYY-MM-DD")
	output := flag.String("output", "output/research/context.json", "JSON report output path")
	calendarPath := flag.String("calendar", "", "optional offline exchange calendar JSON for session-completeness audit")
	flag.Parse()
	if strings.TrimSpace(*input) == "" || strings.TrimSpace(*asOfText) == "" {
		fatal("--input and --as-of are required")
	}
	loc, err := time.LoadLocation("Asia/Kolkata")
	must(err)
	asOf, err := time.ParseInLocation("2006-01-02", *asOfText, loc)
	must(err)
	master, err := instruments.LoadCSV(*masterPath, loc)
	must(err)
	candles, _, err := marketdata.ReadCSVWithOptions(*input, marketdata.CSVReadOptions{Location: loc, TimestampConvention: marketdata.TimestampAtStart})
	must(err)
	for _, c := range candles {
		instrument, findErr := master.FindByProviderSymbol(*provider, c.Instrument)
		if findErr != nil {
			fatal("resolve %q: %v", c.Instrument, findErr)
		}
		if instrument.Type != instruments.TypeEquity {
			fatal("%s is %s; research context accepts cash equities only", instrument.TradingSymbol, instrument.Type)
		}
	}
	report, err := researchcontext.Build(candles, asOf, loc)
	must(err)
	if strings.TrimSpace(*calendarPath) != "" {
		calendar, loadErr := sessioncalendar.LoadJSON(*calendarPath)
		must(loadErr)
		if calendar.Timezone != loc.String() {
			fatal("calendar timezone %q does not match research timezone %q", calendar.Timezone, loc.String())
		}
		coverage, auditErr := researchcontext.AuditCalendar(candles, asOf, calendar)
		must(auditErr)
		report.CalendarCoverage = &coverage
	} else {
		report.CalendarCoverage = &researchcontext.CalendarCoverage{Status: "NOT_ASSESSED", Note: "No --calendar supplied. Source-day counts are observations, not proof of exchange-session completeness."}
	}
	researchcontext.ApplyReadiness(&report)
	if dir := filepath.Dir(*output); dir != "." {
		must(os.MkdirAll(dir, 0750))
	}
	file, err := os.Create(*output)
	must(err)
	enc := json.NewEncoder(file)
	enc.SetIndent("", "  ")
	if err = enc.Encode(report); err != nil {
		_ = file.Close()
		fatal("write report: %v", err)
	}
	must(file.Close())
	fmt.Printf("Research context: BUILT | instruments=%d | as-of=%s | calendar_coverage=%s | output=%s\n", len(report.Instruments), report.AsOf.Format("2006-01-02"), report.CalendarCoverage.Status, *output)
	fmt.Println("OFFLINE HISTORICAL RESEARCH ONLY — completed daily/weekly/monthly bars; no live feed or broker orders.")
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
