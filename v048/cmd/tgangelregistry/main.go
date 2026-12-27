// Command tgangelregistry inspects a local Angel One scrip-master fixture.
// It performs no network requests, authentication, quote retrieval, or orders.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"trading-gate-offline-data-proof/internal/instrumentimport"
	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/marketdata/angelone"
)

type report struct {
	Source             string                       `json:"source"`
	RowsRead           int                          `json:"rows_read"`
	Imported           int                          `json:"imported"`
	SkippedUnsupported int                          `json:"skipped_unsupported"`
	CashEquities       int                          `json:"nse_cash_equities"`
	Resolved           *angelone.ResolvedCashEquity `json:"resolved,omitempty"`
}

func main() {
	input := flag.String("input", "testdata/angel_scrip_master_fixture.json", "path to a local Angel One scrip-master JSON file")
	token := flag.String("token", "", "optional NSE cash-equity token to resolve")
	flag.Parse()

	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		fail("load exchange timezone: %v", err)
	}
	master, imported, err := instrumentimport.LoadAngelOneJSON(*input, instrumentimport.Options{Provider: "angel_one", Location: loc, DefaultUnderlying: "NIFTY"})
	if err != nil {
		fail("load local scrip master: %v", err)
	}
	out := report{Source: imported.Source, RowsRead: imported.RowsRead, Imported: imported.Imported, SkippedUnsupported: imported.SkippedUnsupported}
	for _, in := range master.Instruments() {
		if in.Type == instruments.TypeEquity && in.Exchange == "NSE" && in.Segment == "NSE-EQ" {
			out.CashEquities++
		}
	}
	if *token != "" {
		resolved, err := angelone.ResolveCashEquity(master, "angel_one", *token)
		if err != nil {
			fail("resolve token: %v", err)
		}
		out.Resolved = &resolved
	}
	encoded, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		fail("encode report: %v", err)
	}
	fmt.Println(string(encoded))
	fmt.Println("Local fixture/file only: no network, credentials, live quotes, or orders.")
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
