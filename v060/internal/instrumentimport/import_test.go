package instrumentimport

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
)

func testOptions(t *testing.T, provider string) Options {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	return Options{Provider: provider, Location: loc, DefaultUnderlying: "NIFTY"}
}

func TestLoadAngelOneJSONNormalizesScaledFields(t *testing.T) {
	master, report, err := LoadAngelOneJSON(filepath.Join("..", "..", "testdata", "angel_scrip_master_fixture.json"), testOptions(t, "angel_one"))
	if err != nil {
		t.Fatal(err)
	}
	if report.RowsRead != 5 || report.Imported != 4 || report.SkippedUnsupported != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	call, err := master.Find("angel_one", "NFO", "NFO-OPT", "NIFTY22DEC202626000CE")
	if err != nil {
		t.Fatal(err)
	}
	if call.Strike != 26000 || call.TickSize != 0.05 || call.LotSize != 65 || call.OptionType != instruments.Call {
		t.Fatalf("unexpected normalized Angel One contract: %+v", call)
	}
}

func TestLoadZerodhaCSVUsesDefaultUnderlyingWhenNameBlank(t *testing.T) {
	master, report, err := LoadZerodhaCSV(filepath.Join("..", "..", "testdata", "zerodha_instruments_fixture.csv"), testOptions(t, "zerodha"))
	if err != nil {
		t.Fatal(err)
	}
	if report.RowsRead != 5 || report.Imported != 4 || report.SkippedUnsupported != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	call, err := master.Find("zerodha", "NFO", "NFO-OPT", "NIFTY26DEC26000CE")
	if err != nil {
		t.Fatal(err)
	}
	if call.Underlying != "NIFTY" || call.Strike != 26000 || call.TickSize != 0.05 || call.LotSize != 65 {
		t.Fatalf("unexpected normalized Zerodha contract: %+v", call)
	}
}

func TestNormalizedCSVCanBeLoadedByExistingMaster(t *testing.T) {
	options := testOptions(t, "angel_one")
	master, _, err := LoadAngelOneJSON(filepath.Join("..", "..", "testdata", "angel_scrip_master_fixture.json"), options)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "normalized", "master.csv")
	if err := WriteNormalizedCSV(path, master); err != nil {
		t.Fatal(err)
	}
	loaded, err := instruments.LoadCSV(path, options.Location)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Instruments()) != len(master.Instruments()) {
		t.Fatalf("round-trip instrument count = %d, want %d", len(loaded.Instruments()), len(master.Instruments()))
	}
}

func TestAngelOneRejectsBadExpiry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.json")
	data := `[{"token":"1","symbol":"NIFTYBADCE","name":"NIFTY","expiry":"not-a-date","strike":"2600000","lotsize":"65","instrumenttype":"OPTIDX","exch_seg":"NFO","tick_size":"5"}]`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadAngelOneJSON(path, testOptions(t, "angel_one")); err == nil {
		t.Fatal("expected invalid expiry to be rejected")
	}
}

func TestZerodhaRequiresDefaultUnderlyingWhenOptionNameBlank(t *testing.T) {
	options := testOptions(t, "zerodha")
	options.DefaultUnderlying = ""
	if _, _, err := LoadZerodhaCSV(filepath.Join("..", "..", "testdata", "zerodha_instruments_fixture.csv"), options); err == nil {
		t.Fatal("expected missing option underlying to be rejected")
	}
}

func TestWriteNormalizedCSVRefusesToOverwrite(t *testing.T) {
	options := testOptions(t, "angel_one")
	master, _, err := LoadAngelOneJSON(filepath.Join("..", "..", "testdata", "angel_scrip_master_fixture.json"), options)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "master.csv")
	original := []byte("keep existing content")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := WriteNormalizedCSV(path, master); err == nil {
		t.Fatal("expected existing normalized master to be protected")
	}
	actual, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(actual) != string(original) {
		t.Fatalf("existing file was modified: %q", actual)
	}
}
