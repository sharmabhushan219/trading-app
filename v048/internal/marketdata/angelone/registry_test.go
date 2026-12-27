package angelone

import (
	"path/filepath"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"

	"trading-gate-offline-data-proof/internal/instrumentimport"
)

func loadFixtureMaster(t *testing.T) (*instruments.Master, *time.Location) {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	master, _, err := instrumentimport.LoadAngelOneJSON(filepath.Join("..", "..", "..", "testdata", "angel_scrip_master_fixture.json"), instrumentimport.Options{Provider: "angel_one", Location: loc, DefaultUnderlying: "NIFTY"})
	if err != nil {
		t.Fatal(err)
	}
	return master, loc
}

func TestResolveCashEquityToken(t *testing.T) {
	master, _ := loadFixtureMaster(t)
	got, err := ResolveCashEquity(master, "ANGEL_ONE", "2885")
	if err != nil {
		t.Fatal(err)
	}
	if got.Instrument != "RELIANCE" || got.TradingSymbol != "RELIANCE-EQ" || got.Exchange != "NSE" || got.Segment != "NSE-EQ" {
		t.Fatalf("unexpected resolution: %+v", got)
	}
}

func TestResolveCashEquityRejectsIndexAndOptionTokens(t *testing.T) {
	master, _ := loadFixtureMaster(t)
	for _, token := range []string{"26000", "900001"} {
		if _, err := ResolveCashEquity(master, "angel_one", token); err == nil {
			t.Errorf("token %s should not resolve as an NSE cash equity", token)
		}
	}
}

func TestHistoricalRequestForTokenUsesCanonicalIdentity(t *testing.T) {
	master, loc := loadFixtureMaster(t)
	from := time.Date(2026, 12, 1, 9, 15, 0, 0, loc)
	to := from.Add(time.Hour)
	request, err := HistoricalRequestForToken(master, "angel_one", "2885", "5m", from, to)
	if err != nil {
		t.Fatal(err)
	}
	if request.Instrument != "RELIANCE" || request.SymbolToken != "2885" || request.Exchange != "NSE" {
		t.Fatalf("unexpected request: %+v", request)
	}
}
