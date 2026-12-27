package angelone

import (
	"strings"
	"testing"
	"time"
)

func sampleRequest() HistoricalRequest {
	loc, _ := time.LoadLocation("Asia/Kolkata")
	from := time.Date(2026, 12, 18, 9, 15, 0, 0, loc)
	return HistoricalRequest{Exchange: "NSE", SymbolToken: "12345", Instrument: "RELIANCE", Interval: "1m", From: from, To: from.Add(time.Minute)}
}

func TestPayloadUsesSmartAPIFieldsAndIST(t *testing.T) {
	payload, err := sampleRequest().Payload()
	if err != nil {
		t.Fatal(err)
	}
	if payload.Exchange != "NSE" || payload.SymbolToken != "12345" || payload.Interval != "ONE_MINUTE" {
		t.Fatalf("unexpected payload identity: %+v", payload)
	}
	if payload.FromDate != "2026-12-18 09:15" || payload.ToDate != "2026-12-18 09:16" {
		t.Fatalf("unexpected date range: %+v", payload)
	}
}

func TestParseHistoricalResponseNormalizesCandle(t *testing.T) {
	body := `{"status":true,"message":"SUCCESS","errorcode":"","data":[["2026-12-18T09:15:00+05:30",100,103,99,102,1234]]}`
	candles, err := ParseHistoricalResponse([]byte(body), sampleRequest())
	if err != nil {
		t.Fatal(err)
	}
	if len(candles) != 1 {
		t.Fatalf("got %d candles", len(candles))
	}
	c := candles[0]
	if c.Instrument != "RELIANCE" || c.Interval != "1m" || c.Open != 100 || c.High != 103 || c.Low != 99 || c.Close != 102 || c.Volume != 1234 {
		t.Fatalf("unexpected normalized candle: %+v", c)
	}
	if c.Timestamp.Location().String() != "Asia/Kolkata" || c.Timestamp.Hour() != 9 || c.Timestamp.Minute() != 15 {
		t.Fatalf("timestamp not normalized to IST: %s (%s)", c.Timestamp, c.Timestamp.Location())
	}
}

func TestParseHistoricalResponseRejectsBadRowsAndProviderFailure(t *testing.T) {
	req := sampleRequest()
	for _, tc := range []struct{ name, body, want string }{
		{"provider_failure", `{"status":false,"message":"failed","errorcode":"E1","data":[]}`, "failed"},
		{"wrong_field_count", `{"status":true,"data":[["2026-12-18T09:15:00+05:30",100,101]]}`, "want 6"},
		{"invalid_ohlc", `{"status":true,"data":[["2026-12-18T09:15:00+05:30",100,99,98,99,1]]}`, "invalid"},
		{"duplicate_time", `{"status":true,"data":[["2026-12-18T09:15:00+05:30",100,101,99,100,1],["2026-12-18T09:15:00+05:30",100,101,99,100,1]]}`, "duplicate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseHistoricalResponse([]byte(tc.body), req)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.want)) {
				t.Fatalf("error = %v, want containing %q", err, tc.want)
			}
		})
	}
}

func TestRequestRejectsUnsupportedInterval(t *testing.T) {
	req := sampleRequest()
	req.Interval = "2m"
	if _, err := req.Payload(); err == nil {
		t.Fatal("expected unsupported interval error")
	}
}

func TestRequestEnforcesDocumentedDateWindow(t *testing.T) {
	req := sampleRequest()
	req.To = req.From.Add(31 * 24 * time.Hour)
	if _, err := req.Payload(); err == nil || !strings.Contains(err.Error(), "30 days") {
		t.Fatalf("expected one-minute 30-day window error, got %v", err)
	}
}

func TestParserRejectsCandleOutsideRequestedRange(t *testing.T) {
	body := `{"status":true,"data":[["2026-12-18T09:16:00+05:30",100,101,99,100,1]]}`
	if _, err := ParseHistoricalResponse([]byte(body), sampleRequest()); err == nil || !strings.Contains(err.Error(), "outside requested") {
		t.Fatalf("expected out-of-range timestamp error, got %v", err)
	}
}

func TestRequestRejectsNonNSEExchange(t *testing.T) {
	req := sampleRequest()
	req.Exchange = "NFO"
	if _, err := req.Payload(); err == nil || !strings.Contains(err.Error(), "NSE cash-equity") {
		t.Fatalf("expected non-cash exchange rejection, got %v", err)
	}
}
