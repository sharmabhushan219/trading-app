package instruments

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func testLocation(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func testMasterItems(loc *time.Location) []Instrument {
	makeOption := func(expiry string, strike float64, optionType OptionType, token string) Instrument {
		date, _ := time.ParseInLocation("2006-01-02", expiry, loc)
		return Instrument{Provider: "fixture", Exchange: "NFO", Segment: "NFO-OPT", TradingSymbol: "SYNTH_" + expiry + "_" + formatStrike(strike) + string(optionType), Token: "FIXTURE-" + token, Type: TypeOption, Underlying: "NIFTY", Expiry: date, Strike: strike, OptionType: optionType, LotSize: 1, TickSize: 0.05}
	}
	items := []Instrument{
		{Provider: "fixture", Exchange: "NSE", Segment: "NSE-EQ", TradingSymbol: "RELIANCE", Token: "FIXTURE-1001", Name: "Reliance Industries (synthetic fixture)", Type: TypeEquity, LotSize: 1, TickSize: 0.05},
		{Provider: "fixture", Exchange: "NSE", Segment: "NSE-EQ", TradingSymbol: "INFY", Token: "FIXTURE-1002", Name: "Infosys (synthetic fixture)", Type: TypeEquity, LotSize: 1, TickSize: 0.05},
		{Provider: "fixture", Exchange: "NSE", Segment: "NSE-EQ", TradingSymbol: "TCS", Token: "FIXTURE-1003", Name: "TCS (synthetic fixture)", Type: TypeEquity, LotSize: 1, TickSize: 0.05},
		{Provider: "fixture", Exchange: "NSE", Segment: "NSE-INDEX", TradingSymbol: "NIFTY50", Token: "FIXTURE-NIFTY50", Name: "NIFTY 50 (synthetic fixture)", Type: TypeIndex, LotSize: 1, TickSize: 0.05},
	}
	for _, expiry := range []string{"2026-12-15", "2026-12-22", "2026-12-29"} {
		for _, strike := range []float64{25900, 26000, 26100} {
			items = append(items,
				makeOption(expiry, strike, Call, expiry+"-"+formatStrike(strike)+"-CE"),
				makeOption(expiry, strike, Put, expiry+"-"+formatStrike(strike)+"-PE"),
			)
		}
	}
	return items
}

func formatStrike(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func TestSelectsNextCalendarWeekATMCallPutPair(t *testing.T) {
	loc := testLocation(t)
	master, err := NewMaster(testMasterItems(loc), loc)
	if err != nil {
		t.Fatal(err)
	}
	asOf := time.Date(2026, 12, 18, 15, 10, 0, 0, loc) // Friday of 14-20 Dec week
	selection, err := master.SelectNextWeekATM("fixture", "NIFTY", asOf, 26035, loc)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := selection.Pair.Expiry.Format("2006-01-02"), "2026-12-22"; got != want {
		t.Fatalf("expiry = %s, want %s", got, want)
	}
	if selection.Pair.Strike != 26000 {
		t.Fatalf("strike = %.2f, want 26000", selection.Pair.Strike)
	}
	if selection.Pair.Call.OptionType != Call || selection.Pair.Put.OptionType != Put {
		t.Fatal("expected CE and PE pair")
	}
	if !selection.Pair.Call.Expiry.Equal(selection.Pair.Put.Expiry) {
		t.Fatal("CE and PE expiries differ")
	}
}

func TestATMExactMidpointChoosesLowerStrike(t *testing.T) {
	loc := testLocation(t)
	master, err := NewMaster(testMasterItems(loc), loc)
	if err != nil {
		t.Fatal(err)
	}
	asOf := time.Date(2026, 12, 18, 15, 10, 0, 0, loc)
	selection, err := master.SelectNextWeekATM("fixture", "NIFTY", asOf, 26050, loc)
	if err != nil {
		t.Fatal(err)
	}
	if selection.Pair.Strike != 26000 {
		t.Fatalf("midpoint tie strike = %.2f, want lower strike 26000", selection.Pair.Strike)
	}
}

func TestAsOfTimezoneDeterminesCalendarWeek(t *testing.T) {
	loc := testLocation(t)
	master, err := NewMaster(testMasterItems(loc), loc)
	if err != nil {
		t.Fatal(err)
	}
	// Sunday 20:00 UTC is Monday 01:30 in Kolkata: the current week is now Dec 21-27.
	asOf := time.Date(2026, 12, 20, 20, 0, 0, 0, time.UTC)
	selection, err := master.SelectNextWeekATM("fixture", "NIFTY", asOf, 26000, loc)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := selection.Pair.Expiry.Format("2006-01-02"), "2026-12-29"; got != want {
		t.Fatalf("expiry = %s, want %s", got, want)
	}
}

func TestMissingNextWeekExpiryReturnsError(t *testing.T) {
	loc := testLocation(t)
	items := testMasterItems(loc)
	filtered := make([]Instrument, 0, len(items))
	for _, item := range items {
		if item.Type != TypeOption || item.Expiry.Format("2006-01-02") != "2026-12-22" {
			filtered = append(filtered, item)
		}
	}
	master, err := NewMaster(filtered, loc)
	if err != nil {
		t.Fatal(err)
	}
	_, err = master.SelectNextWeekATM("fixture", "NIFTY", time.Date(2026, 12, 18, 15, 10, 0, 0, loc), 26000, loc)
	if !errors.Is(err, ErrNoNextWeekExpiry) {
		t.Fatalf("error = %v, want ErrNoNextWeekExpiry", err)
	}
}

func TestIncompleteCEPEPairIsRejected(t *testing.T) {
	loc := testLocation(t)
	items := testMasterItems(loc)
	filtered := make([]Instrument, 0, len(items))
	for _, item := range items {
		if item.Expiry.Format("2006-01-02") == "2026-12-22" && item.Strike == 26000 && item.OptionType == Put {
			continue
		}
		filtered = append(filtered, item)
	}
	master, err := NewMaster(filtered, loc)
	if err != nil {
		t.Fatal(err)
	}
	selection, err := master.SelectNextWeekATM("fixture", "NIFTY", time.Date(2026, 12, 18, 15, 10, 0, 0, loc), 26000, loc)
	if err != nil {
		t.Fatal(err)
	}
	if selection.Pair.Strike == 26000 {
		t.Fatal("selected strike without both CE and PE")
	}
}

func TestDuplicateTokenRejected(t *testing.T) {
	loc := testLocation(t)
	items := testMasterItems(loc)
	items = append(items, items[0])
	if _, err := NewMaster(items, loc); err == nil {
		t.Fatal("expected duplicate token/symbol to be rejected")
	}
}

func TestOptionMissingExpiryRejected(t *testing.T) {
	loc := testLocation(t)
	bad := Instrument{Provider: "fixture", Exchange: "NFO", Segment: "NFO-OPT", TradingSymbol: "NIFTY_BAD", Token: "FIXTURE-bad", Type: TypeOption, Underlying: "NIFTY", Strike: 26000, OptionType: Call, LotSize: 1, TickSize: 0.05}
	if _, err := NewMaster([]Instrument{bad}, loc); err == nil {
		t.Fatal("expected option without expiry to be rejected")
	}
}

func TestLoadCSVFixture(t *testing.T) {
	loc := testLocation(t)
	master, err := LoadCSV(filepath.Join("..", "..", "testdata", "instrument_master.csv"), loc)
	if err != nil {
		t.Fatal(err)
	}
	if len(master.Instruments()) != 22 {
		t.Fatalf("instrument count = %d, want 22", len(master.Instruments()))
	}
	in, err := master.Find("fixture", "nse", "nse-eq", "reliance")
	if err != nil {
		t.Fatal(err)
	}
	if in.Type != TypeEquity {
		t.Fatalf("type = %s, want EQUITY", in.Type)
	}
}

func TestLoadCSVRejectsMissingHeader(t *testing.T) {
	loc := testLocation(t)
	path := filepath.Join(t.TempDir(), "bad.csv")
	if err := os.WriteFile(path, []byte("exchange,trading_symbol\nNSE,ABC\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCSV(path, loc); err == nil {
		t.Fatal("expected missing header error")
	}
}

// Keep fixture token uniqueness checks explicit: option tokens must remain distinct.
func TestFindByToken(t *testing.T) {
	loc := testLocation(t)
	master, err := NewMaster(testMasterItems(loc), loc)
	if err != nil {
		t.Fatal(err)
	}
	got, err := master.FindByToken("fixture", "NFO", "NFO-OPT", "FIXTURE-2026-12-22-26000-CE")
	if err != nil {
		t.Fatal(err)
	}
	if got.OptionType != Call || got.Strike != 26000 {
		t.Fatalf("unexpected token lookup result: %+v", got)
	}
	_, err = master.FindByToken("fixture", "NFO", "NFO-OPT", "FIXTURE-does-not-exist")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestSameContractCanExistInDifferentProviderNamespaces(t *testing.T) {
	loc := testLocation(t)
	items := testMasterItems(loc)
	// Add the same logical contract from another broker/provider with different provider token.
	var added []Instrument
	for _, item := range items {
		if item.Type == TypeOption && item.Expiry.Format("2006-01-02") == "2026-12-22" && item.Strike == 26000 {
			item.Provider = "fixture-alt"
			item.Token = "ALT-" + item.Token
			item.TradingSymbol = "ALT-" + item.TradingSymbol
			added = append(added, item)
		}
	}
	items = append(items, added...)
	master, err := NewMaster(items, loc)
	if err != nil {
		t.Fatal(err)
	}
	asOf := time.Date(2026, 12, 18, 15, 10, 0, 0, loc)
	first, err := master.SelectNextWeekATM("fixture", "NIFTY", asOf, 26000, loc)
	if err != nil {
		t.Fatal(err)
	}
	second, err := master.SelectNextWeekATM("fixture-alt", "NIFTY", asOf, 26000, loc)
	if err != nil {
		t.Fatal(err)
	}
	if first.Pair.Call.Provider != "fixture" || first.Pair.Put.Provider != "fixture" {
		t.Fatal("first pair mixed provider namespaces")
	}
	if second.Pair.Call.Provider != "fixture-alt" || second.Pair.Put.Provider != "fixture-alt" {
		t.Fatal("second pair mixed provider namespaces")
	}
}

func TestFindByProviderSymbolResolvesUniqueSymbol(t *testing.T) {
	loc := testLocation(t)
	master, err := NewMaster(testMasterItems(loc), loc)
	if err != nil {
		t.Fatal(err)
	}
	got, err := master.FindByProviderSymbol("FIXTURE", "nifty50")
	if err != nil {
		t.Fatal(err)
	}
	if got.Type != TypeIndex || got.Token != "FIXTURE-NIFTY50" {
		t.Fatalf("unexpected resolved instrument: %+v", got)
	}
}

func TestFindByProviderSymbolRejectsAmbiguousSymbol(t *testing.T) {
	loc := testLocation(t)
	items := []Instrument{
		{Provider: "fixture", Exchange: "NSE", Segment: "NSE-EQ", TradingSymbol: "SAME", Token: "NSE-1", Type: TypeEquity, LotSize: 1, TickSize: 0.05},
		{Provider: "fixture", Exchange: "BSE", Segment: "BSE-EQ", TradingSymbol: "SAME", Token: "BSE-1", Type: TypeEquity, LotSize: 1, TickSize: 0.05},
	}
	master, err := NewMaster(items, loc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := master.FindByProviderSymbol("fixture", "SAME"); err == nil {
		t.Fatal("expected ambiguous symbol to be rejected")
	}
}
