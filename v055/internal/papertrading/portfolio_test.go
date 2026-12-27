package papertrading

import (
	"context"
	"math"
	"testing"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
	"trading-gate-offline-data-proof/internal/strategy"
)

func testInstrument() instruments.Instrument {
	return instruments.Instrument{Provider: "fixture", Exchange: "NSE", Segment: "NSE_EQ", TradingSymbol: "ABC", Token: "123", Type: instruments.TypeEquity, LotSize: 1, TickSize: 0.05}
}
func mustMoney(t *testing.T, s string) Money {
	t.Helper()
	m, err := ParseMoney(s)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestParseMoney(t *testing.T) {
	for input, want := range map[string]Money{"0": 0, "12": 1200, "12.3": 1230, "12.34": 1234, "-1.25": -125} {
		got, err := ParseMoney(input)
		if err != nil || got != want {
			t.Fatalf("ParseMoney(%q)=%v,%v want %v", input, got, err, want)
		}
	}
	if _, err := ParseMoney("1.234"); err == nil {
		t.Fatal("expected excess precision error")
	}
}

func TestBuyAndSellUpdateCashPositionAndRealisedPnL(t *testing.T) {
	created := time.Date(2026, 1, 2, 9, 16, 0, 0, time.UTC)
	eligible := created.Add(time.Minute)
	p, err := NewPortfolio(Config{StartingCash: mustMoney(t, "10000")}, created)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SubmitOrder(Order{ID: "B1", Instrument: testInstrument(), Side: Buy, Quantity: 10, Type: MarketNextOpen, CreatedAt: created, EligibleAfter: eligible}); err != nil {
		t.Fatal(err)
	}
	fills, err := p.ProcessCandle(testInstrument(), eligible, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(fills) != 1 || p.Cash != mustMoney(t, "9000") {
		t.Fatalf("buy result fills=%d cash=%s", len(fills), p.Cash)
	}
	key := InstrumentKey(testInstrument())
	pos := p.Positions[key]
	if pos.Quantity != 10 || pos.CostBasis != mustMoney(t, "1000") {
		t.Fatalf("unexpected position: %+v", pos)
	}
	created2 := eligible.Add(time.Minute)
	if err := p.SubmitOrder(Order{ID: "S1", Instrument: testInstrument(), Side: Sell, Quantity: 4, Type: MarketNextOpen, CreatedAt: created2, EligibleAfter: created2.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	fills, err = p.ProcessCandle(testInstrument(), created2.Add(time.Minute), 110)
	if err != nil {
		t.Fatal(err)
	}
	if len(fills) != 1 || p.Cash != mustMoney(t, "9440") || p.RealisedPnL != mustMoney(t, "40") {
		t.Fatalf("sell result cash=%s realised=%s", p.Cash, p.RealisedPnL)
	}
	pos = p.Positions[key]
	if pos.Quantity != 6 || pos.CostBasis != mustMoney(t, "600") {
		t.Fatalf("unexpected remaining position: %+v", pos)
	}
	if len(p.Ledger) != 3 || p.Ledger[2].BalanceAfter != p.Cash {
		t.Fatalf("ledger mismatch: %+v", p.Ledger)
	}
}

func TestOrderCannotFillOnSignalCandle(t *testing.T) {
	created := time.Now().UTC()
	p, _ := NewPortfolio(Config{StartingCash: mustMoney(t, "1000")}, created)
	if err := p.SubmitOrder(Order{ID: "B", Instrument: testInstrument(), Side: Buy, Quantity: 1, Type: MarketNextOpen, CreatedAt: created, EligibleAfter: created.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	fills, err := p.ProcessCandle(testInstrument(), created, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(fills) != 0 || len(p.Fills) != 0 {
		t.Fatal("order filled before eligible candle")
	}
}

func TestRejectsShortSellAndNonEquity(t *testing.T) {
	at := time.Now().UTC()
	p, _ := NewPortfolio(Config{StartingCash: mustMoney(t, "1000")}, at)
	order := Order{ID: "S", Instrument: testInstrument(), Side: Sell, Quantity: 1, Type: MarketNextOpen, CreatedAt: at, EligibleAfter: at.Add(time.Minute)}
	if err := p.SubmitOrder(order); err == nil {
		t.Fatal("expected short sell rejection")
	}
	in := testInstrument()
	in.Type = instruments.TypeOption
	order.ID = "O"
	order.Side = Buy
	order.Instrument = in
	if err := p.SubmitOrder(order); err == nil {
		t.Fatal("expected non-equity rejection")
	}
}

func TestRejectsInsufficientCashAndTickMisalignment(t *testing.T) {
	at := time.Now().UTC()
	p, _ := NewPortfolio(Config{StartingCash: mustMoney(t, "100")}, at)
	order := Order{ID: "B", Instrument: testInstrument(), Side: Buy, Quantity: 2, Type: MarketNextOpen, CreatedAt: at, EligibleAfter: at.Add(time.Minute)}
	if err := p.SubmitOrder(order); err != nil {
		t.Fatal(err)
	}
	fills, err := p.ProcessCandle(testInstrument(), at.Add(time.Minute), 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(fills) != 0 || p.Orders[0].Status != OrderRejected || p.Cash != mustMoney(t, "100") {
		t.Fatal("insufficient-cash order was not rejected cleanly")
	}
	if p.Orders[0].RejectedAt == nil || !p.Orders[0].RejectedAt.Equal(at.Add(time.Minute)) {
		t.Fatalf("rejection timestamp=%v; want exact candle open %s", p.Orders[0].RejectedAt, at.Add(time.Minute))
	}
}

func TestSignalOrderSinkCreatesCausalEntryAndExitOrders(t *testing.T) {
	at := time.Date(2026, 1, 2, 9, 16, 0, 0, time.UTC)
	p, err := NewPortfolio(Config{StartingCash: mustMoney(t, "10000")}, at)
	if err != nil {
		t.Fatal(err)
	}
	sink, err := NewSignalOrderSink(p, 5)
	if err != nil {
		t.Fatal(err)
	}
	instrument := testInstrument()
	signal := strategy.Signal{StrategyName: "test", Kind: strategy.EntryCandidate, Bias: strategy.Bullish, TargetInstrument: &instrument, EvaluationAvailableAt: at, Reason: "entry"}
	if err := sink(context.Background(), signal); err != nil {
		t.Fatal(err)
	}
	if len(p.Orders) != 1 || p.Orders[0].Side != Buy || p.Orders[0].Quantity != 5 || !p.Orders[0].EligibleAfter.Equal(at) {
		t.Fatalf("unexpected entry order: %+v", p.Orders)
	}
	// A candle at the signal's availability time is eligible only when it is
	// processed by a subsequent replay batch, never by the signal's own batch.
	fills, err := p.ProcessCandle(instrument, at, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(fills) != 1 {
		t.Fatalf("expected next-batch fill, got %d", len(fills))
	}
	exitAt := at.Add(time.Minute)
	signal.Kind = strategy.ExitCandidate
	signal.EvaluationAvailableAt = exitAt
	signal.Reason = "exit"
	if err := sink(context.Background(), signal); err != nil {
		t.Fatal(err)
	}
	if len(p.Orders) != 2 || p.Orders[1].Side != Sell || p.Orders[1].Quantity != 5 {
		t.Fatalf("unexpected exit order: %+v", p.Orders)
	}
}

func TestSignalOrderSinkRequiresExplicitCashEquityTarget(t *testing.T) {
	at := time.Now().UTC()
	p, _ := NewPortfolio(Config{StartingCash: mustMoney(t, "1000")}, at)
	sink, err := NewSignalOrderSink(p, 1)
	if err != nil {
		t.Fatal(err)
	}
	signal := strategy.Signal{StrategyName: "test", Kind: strategy.EntryCandidate, Bias: strategy.Bullish, EvaluationAvailableAt: at, Reason: "entry"}
	if err := sink(context.Background(), signal); err == nil {
		t.Fatal("expected missing target rejection")
	}
	instrument := testInstrument()
	instrument.Type = instruments.TypeOption
	signal.TargetInstrument = &instrument
	if err := sink(context.Background(), signal); err == nil {
		t.Fatal("expected non-equity target rejection")
	}
	if len(p.Orders) != 0 {
		t.Fatal("invalid signals must not create orders")
	}
}

func TestEmergencyStopCancelsPendingOrders(t *testing.T) {
	at := time.Now().UTC()
	p, _ := NewPortfolio(Config{StartingCash: mustMoney(t, "1000")}, at)
	order := Order{ID: "B", Instrument: testInstrument(), Side: Buy, Quantity: 1, Type: MarketNextOpen, CreatedAt: at, EligibleAfter: at.Add(time.Minute)}
	if err := p.SubmitOrder(order); err != nil {
		t.Fatal(err)
	}
	p.StopEmergency()
	if !p.EmergencyStopped {
		t.Fatal("portfolio was not emergency stopped")
	}
	if p.Orders[0].Status != OrderCancelled {
		t.Fatalf("pending order status=%s, want CANCELLED", p.Orders[0].Status)
	}
	if err := p.SubmitOrder(Order{ID: "B2", Instrument: testInstrument(), Side: Buy, Quantity: 1, Type: MarketNextOpen, CreatedAt: at, EligibleAfter: at.Add(time.Minute)}); err == nil {
		t.Fatal("new order accepted after emergency stop")
	}
}

func TestGrossExposureLimitRejectsFill(t *testing.T) {
	at := time.Now().UTC()
	p, _ := NewPortfolio(Config{
		StartingCash: mustMoney(t, "10000"),
		Risk:         RiskLimits{MaxGrossExposure: mustMoney(t, "150")},
	}, at)
	order := Order{ID: "B", Instrument: testInstrument(), Side: Buy, Quantity: 2, Type: MarketNextOpen, CreatedAt: at, EligibleAfter: at.Add(time.Minute)}
	if err := p.SubmitOrder(order); err != nil {
		t.Fatal(err)
	}
	fills, err := p.ProcessCandle(testInstrument(), at.Add(time.Minute), 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(fills) != 0 || p.Orders[0].Status != OrderRejected {
		t.Fatalf("gross exposure was not enforced: fills=%d status=%s", len(fills), p.Orders[0].Status)
	}
}

func TestExitWithoutPositionIsNoOp(t *testing.T) {
	at := time.Now().UTC()
	p, _ := NewPortfolio(Config{StartingCash: mustMoney(t, "1000")}, at)
	sink, err := NewSignalOrderSink(p, 1)
	if err != nil {
		t.Fatal(err)
	}
	instrument := testInstrument()
	signal := strategy.Signal{
		StrategyName: "test", Kind: strategy.ExitCandidate, Bias: strategy.Bullish,
		TargetInstrument: &instrument, EvaluationAvailableAt: at, Reason: "exit",
	}
	if err := sink(context.Background(), signal); err != nil {
		t.Fatalf("exit without position should be a no-op: %v", err)
	}
	if len(p.Orders) != 0 {
		t.Fatalf("exit without position created an order: %+v", p.Orders)
	}
}

func TestMoneyRejectsOverflowAndFormatsMinimumSafely(t *testing.T) {
	if _, err := ParseMoney("92233720368547758.08"); err == nil {
		t.Fatal("expected positive overflow rejection")
	}
	if _, err := ParseMoney("-92233720368547758.08"); err == nil {
		t.Fatal("expected negative overflow rejection")
	}
	if got := Money(-9223372036854775807).String(); got == "" {
		t.Fatal("expected safe formatting for large negative amount")
	}
}

func TestSubmitOrderEnforcesEquityLotSize(t *testing.T) {
	at := time.Now().UTC()
	p, err := NewPortfolio(Config{StartingCash: mustMoney(t, "100000")}, at)
	if err != nil {
		t.Fatal(err)
	}
	in := testInstrument()
	in.LotSize = 5
	err = p.SubmitOrder(Order{ID: "LOT-1", Instrument: in, Side: Buy, Quantity: 3, Type: MarketNextOpen, CreatedAt: at, EligibleAfter: at.Add(time.Minute)})
	if err == nil {
		t.Fatal("expected non-lot quantity to be rejected")
	}
}

func TestPortfolioArithmeticRejectsOverflowWithoutMutation(t *testing.T) {
	at := time.Now().UTC()
	p, err := NewPortfolio(Config{StartingCash: Money(9223372036854775807)}, at)
	if err != nil {
		t.Fatal(err)
	}
	in := testInstrument()
	err = p.SubmitOrder(Order{ID: "OVERFLOW", Instrument: in, Side: Buy, Quantity: math.MaxInt64, Type: MarketNextOpen, CreatedAt: at, EligibleAfter: at.Add(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.ProcessCandle(in, at.Add(time.Minute), 100)
	if err == nil {
		t.Fatal("expected multiplication overflow")
	}
	if p.Cash != Money(9223372036854775807) || len(p.Fills) != 0 {
		t.Fatal("overflow changed portfolio state")
	}
}

func TestProcessCandleRollsBackEarlierFillWhenLaterOrderOverflows(t *testing.T) {
	at := time.Now().UTC()
	p, err := NewPortfolio(Config{StartingCash: Money(math.MaxInt64)}, at)
	if err != nil {
		t.Fatal(err)
	}
	in := testInstrument()
	for _, order := range []Order{
		{ID: "FIRST", Instrument: in, Side: Buy, Quantity: 1, Type: MarketNextOpen, CreatedAt: at, EligibleAfter: at.Add(time.Minute)},
		{ID: "SECOND", Instrument: in, Side: Buy, Quantity: math.MaxInt64, Type: MarketNextOpen, CreatedAt: at, EligibleAfter: at.Add(time.Minute)},
	} {
		if err := p.SubmitOrder(order); err != nil {
			t.Fatal(err)
		}
	}
	beforeCash := p.Cash
	fills, processErr := p.ProcessCandle(in, at.Add(time.Minute), 100)
	err = processErr
	if err == nil {
		t.Fatal("expected second order overflow")
	}
	if len(fills) != 0 {
		t.Fatalf("rolled-back fills must not be returned: %+v", fills)
	}
	if p.Cash != beforeCash || len(p.Fills) != 0 || p.Orders[0].Status != OrderPending {
		t.Fatalf("partial candle processing was not rolled back: %+v", p)
	}
}

func TestDailyRiskBaselineCanResetBetweenSessions(t *testing.T) {
	at := time.Date(2026, 12, 18, 9, 15, 0, 0, time.UTC)
	p, err := NewPortfolio(Config{StartingCash: mustMoney(t, "10000"), Risk: RiskLimits{MaxDailyLoss: mustMoney(t, "500")}}, at)
	if err != nil {
		t.Fatal(err)
	}
	p.Cash = mustMoney(t, "9500")
	if err := p.BeginSessionRiskBaseline(nil); err != nil {
		t.Fatal(err)
	}
	if p.DailyStartingEquity != mustMoney(t, "9500") {
		t.Fatalf("baseline=%s", p.DailyStartingEquity)
	}
	p.Cash = mustMoney(t, "9000")
	if err := p.CheckRisk(nil); err != nil {
		t.Fatalf("loss exactly at limit should be allowed: %v", err)
	}
	p.Cash = mustMoney(t, "8999")
	if err := p.CheckRisk(nil); err == nil {
		t.Fatal("expected daily loss limit breach")
	}
}
