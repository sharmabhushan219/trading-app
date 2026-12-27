package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
)

type output struct {
	Provider    string                `json:"provider"`
	Instruments int                   `json:"instrument_count"`
	Equities    int                   `json:"equity_count"`
	Indices     int                   `json:"index_count"`
	Options     int                   `json:"option_count"`
	Selection   instruments.Selection `json:"selection"`
}

func main() {
	provider := flag.String("provider", "fixture", "provider namespace in the normalized CSV master")
	masterPath := flag.String("master", "testdata/instrument_master.csv", "normalized instrument-master CSV (fixture format)")
	underlying := flag.String("underlying", "NIFTY", "option underlying symbol")
	asOfRaw := flag.String("as-of", "2026-12-18T15:10:00+05:30", "selection timestamp (RFC3339 or YYYY-MM-DD)")
	spot := flag.Float64("spot", 26035, "underlying spot/index value")
	tzName := flag.String("timezone", "Asia/Kolkata", "exchange timezone")
	jsonPath := flag.String("json", "", "optional path for selection JSON output")
	flag.Parse()

	location, err := time.LoadLocation(*tzName)
	if err != nil {
		fatalf("load timezone %q: %v", *tzName, err)
	}
	asOf, err := parseAsOf(*asOfRaw, location)
	if err != nil {
		fatalf("parse --as-of: %v", err)
	}
	master, err := instruments.LoadCSV(*masterPath, location)
	if err != nil {
		fatalf("load instrument master: %v", err)
	}

	counts := output{Provider: *provider + " (offline CSV fixture; no broker connection)", Instruments: len(master.Instruments())}
	for _, item := range master.Instruments() {
		switch item.Type {
		case instruments.TypeEquity:
			counts.Equities++
		case instruments.TypeIndex:
			counts.Indices++
		case instruments.TypeOption:
			counts.Options++
		}
	}
	selection, err := master.SelectNextWeekATM(*provider, *underlying, asOf, *spot, location)
	if err != nil {
		fatalf("select next-week ATM pair: %v", err)
	}
	counts.Selection = selection

	fmt.Printf("Instrument master: %s\n", counts.Provider)
	indexLabel := "indices"
	if counts.Indices == 1 {
		indexLabel = "index"
	}
	fmt.Printf("Loaded: %d instruments (%d equities, %d %s, %d options)\n", counts.Instruments, counts.Equities, counts.Indices, indexLabel, counts.Options)
	fmt.Printf("As of: %s (%s)\n", asOf.In(location).Format(time.RFC3339), location)
	fmt.Printf("Underlying spot: %.2f\n", *spot)
	fmt.Printf("Next calendar week: %s to %s (end exclusive)\n", selection.NextWeekStart.Format("2006-01-02"), selection.NextWeekEnd.Format("2006-01-02"))
	fmt.Printf("Selected expiry: %s\n", selection.Pair.Expiry.Format("2006-01-02"))
	fmt.Printf("Selected ATM strike: %.2f\n", selection.Pair.Strike)
	fmt.Printf("CALL: %s | token=%s | lot=%d | tick=%.2f\n", selection.Pair.Call.TradingSymbol, selection.Pair.Call.Token, selection.Pair.Call.LotSize, selection.Pair.Call.TickSize)
	fmt.Printf("PUT:  %s | token=%s | lot=%d | tick=%.2f\n", selection.Pair.Put.TradingSymbol, selection.Pair.Put.Token, selection.Pair.Put.LotSize, selection.Pair.Put.TickSize)
	fmt.Println("Selection rule: next calendar week's earliest complete CE/PE expiry; nearest available strike; midpoint ties choose lower strike.")
	fmt.Println("Offline diagnostic only: fixture metadata is synthetic; no broker authentication, live data, or order placement is included.")

	if strings.TrimSpace(*jsonPath) != "" {
		if err := writeJSON(*jsonPath, counts); err != nil {
			fatalf("write JSON: %v", err)
		}
		fmt.Printf("Wrote selection JSON to %s\n", *jsonPath)
	}
}

func parseAsOf(raw string, location *time.Location) (time.Time, error) {
	if value, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return value.In(location), nil
	}
	if value, err := time.ParseInLocation("2006-01-02", raw, location); err == nil {
		return value, nil
	}
	return time.Time{}, fmt.Errorf("expected RFC3339 timestamp or YYYY-MM-DD, got %q", raw)
}

func writeJSON(path string, value any) error {
	if err := os.MkdirAll(dirOf(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0644)
}

func dirOf(path string) string {
	idx := strings.LastIndexAny(path, `/\\`)
	if idx < 0 {
		return "."
	}
	if idx == 0 {
		return path[:1]
	}
	return path[:idx]
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
