package papersimulation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/paperanalytics"
	"trading-gate-offline-data-proof/internal/papertrading"
	"trading-gate-offline-data-proof/internal/replay"
	"trading-gate-offline-data-proof/internal/simulation"
	"trading-gate-offline-data-proof/internal/strategy"
)

type SessionConfig struct {
	Simulation simulation.Config
	Resolver   replay.AvailabilityResolver
}

type MultiSessionReport struct {
	Status            string                        `json:"status"`
	Sessions          []simulation.Result           `json:"sessions"`
	SessionEvidence   []SessionEvidence             `json:"session_evidence"`
	Attribution       PerformanceAttribution        `json:"performance_attribution"`
	Portfolio         *papertrading.Portfolio       `json:"portfolio"`
	EndingMarketValue papertrading.Money            `json:"ending_market_value_paise"`
	EndingEquity      papertrading.Money            `json:"ending_equity_paise"`
	UnrealisedPnL     papertrading.Money            `json:"unrealised_pnl_paise"`
	OpenPositions     int                           `json:"open_positions"`
	PendingOrders     int                           `json:"pending_orders"`
	RejectedOrders    int                           `json:"rejected_orders"`
	Marks             map[string]papertrading.Money `json:"closing_marks_paise"`
	Analytics         paperanalytics.Report         `json:"analytics"`
	EmergencyStopped  bool                          `json:"emergency_stopped"`
}

// DecisionEvidence records a strategy candidate at the exact causal availability
// time. It is a candidate record, not proof that an order was accepted or filled.
type DecisionEvidence struct {
	SessionDate string          `json:"session_date"`
	AvailableAt time.Time       `json:"available_at"`
	Outcome     string          `json:"outcome"`
	Signal      strategy.Signal `json:"signal"`
}

type RiskEvent struct {
	Timestamp time.Time `json:"timestamp"`
	Kind      string    `json:"kind"`
	OrderID   string    `json:"order_id,omitempty"`
	Detail    string    `json:"detail"`
}

type SessionEvidence struct {
	SessionDate        string                         `json:"session_date"`
	Status             string                         `json:"status"`
	AuditStatus        string                         `json:"audit_status"`
	CausalEventCount   int                            `json:"causal_event_count"`
	CausalBatchCount   int                            `json:"causal_batch_count"`
	StartingCash       papertrading.Money             `json:"starting_cash_paise"`
	EndingCash         papertrading.Money             `json:"ending_cash_paise"`
	StartingEquity     papertrading.Money             `json:"starting_equity_paise"`
	EndingEquity       papertrading.Money             `json:"ending_equity_paise"`
	NetEquityChange    papertrading.Money             `json:"net_equity_change_paise"`
	RealisedPnLChange  papertrading.Money             `json:"realised_pnl_change_paise"`
	UnrealisedPnLAtEnd papertrading.Money             `json:"unrealised_pnl_at_end_paise"`
	Decisions          []DecisionEvidence             `json:"decisions"`
	OrdersCreated      []papertrading.Order           `json:"orders_created"`
	Fills              []papertrading.Fill            `json:"fills"`
	LedgerEntries      []papertrading.CashLedgerEntry `json:"cash_ledger_entries"`
	RiskEvents         []RiskEvent                    `json:"risk_events"`
}

type PerformanceAttribution struct {
	SessionCount           int                `json:"session_count"`
	DecisionCandidateCount int                `json:"decision_candidate_count"`
	OrderCount             int                `json:"order_count"`
	FillCount              int                `json:"fill_count"`
	CompletedTradeCount    int                `json:"completed_trade_count"`
	RejectedOrderCount     int                `json:"rejected_order_count"`
	StartingCash           papertrading.Money `json:"starting_cash_paise"`
	EndingEquity           papertrading.Money `json:"ending_equity_paise"`
	NetEquityChange        papertrading.Money `json:"net_equity_change_paise"`
	RealisedPnL            papertrading.Money `json:"realised_pnl_paise"`
	UnrealisedPnL          papertrading.Money `json:"unrealised_pnl_paise"`
	MaxDrawdownPercent     float64            `json:"max_drawdown_percent"`
	MetricBasis            string             `json:"metric_basis"`
}

// RunSessions runs strictly chronological, independently audited exchange
// sessions through one persistent paper portfolio and one causal strategy
// instance. Daily-loss limits reset to marked equity at each session boundary.
func RunSessions(ctx context.Context, sessions []SessionConfig, portfolioCfg papertrading.Config, s strategy.BatchStrategy, entryQuantity int64) (MultiSessionReport, error) {
	if s == nil {
		return MultiSessionReport{}, errors.New("batch strategy must not be nil")
	}
	return RunSessionsWithFactory(ctx, sessions, portfolioCfg, func(*papertrading.Portfolio) (strategy.BatchStrategy, error) { return s, nil }, entryQuantity)
}

// RunSessionsWithFactory constructs the strategy after creating the shared
// portfolio, allowing state-aware strategies to inspect current positions.
func RunSessionsWithFactory(ctx context.Context, sessions []SessionConfig, portfolioCfg papertrading.Config, factory func(*papertrading.Portfolio) (strategy.BatchStrategy, error), entryQuantity int64) (MultiSessionReport, error) {
	if ctx == nil {
		return MultiSessionReport{}, errors.New("context must not be nil")
	}
	if len(sessions) == 0 {
		return MultiSessionReport{}, errors.New("at least one session is required")
	}
	if factory == nil {
		return MultiSessionReport{}, errors.New("strategy factory must not be nil")
	}
	if entryQuantity <= 0 {
		return MultiSessionReport{}, errors.New("entry quantity must be positive")
	}

	loc := sessions[0].Simulation.Audit.Location
	if loc == nil {
		var err error
		loc, err = time.LoadLocation("Asia/Kolkata")
		if err != nil {
			return MultiSessionReport{}, err
		}
	}
	dates := make([]time.Time, len(sessions))
	for i, session := range sessions {
		if session.Simulation.Master == nil {
			return MultiSessionReport{}, fmt.Errorf("session %d: instrument master is required", i+1)
		}
		if i > 0 && session.Simulation.Master != sessions[0].Simulation.Master {
			return MultiSessionReport{}, errors.New("all sessions must use the same immutable instrument master snapshot")
		}
		if !strings.EqualFold(strings.TrimSpace(session.Simulation.Provider), strings.TrimSpace(sessions[0].Simulation.Provider)) {
			return MultiSessionReport{}, errors.New("all sessions must use the same provider namespace")
		}
		if session.Simulation.Audit.Provider != "" && !strings.EqualFold(strings.TrimSpace(session.Simulation.Audit.Provider), strings.TrimSpace(session.Simulation.Provider)) {
			return MultiSessionReport{}, fmt.Errorf("session %d audit provider does not match simulation provider", i+1)
		}
		if session.Resolver == nil {
			return MultiSessionReport{}, fmt.Errorf("session %d: availability resolver is required", i+1)
		}
		date := session.Simulation.Audit.SessionDate
		if date.IsZero() {
			return MultiSessionReport{}, fmt.Errorf("session %d: session date is required", i+1)
		}
		y, m, d := date.In(loc).Date()
		dates[i] = time.Date(y, m, d, 0, 0, 0, 0, loc)
		if i > 0 && !dates[i].After(dates[i-1]) {
			return MultiSessionReport{}, errors.New("sessions must be unique and strictly chronological")
		}
	}

	portfolio, err := papertrading.NewPortfolio(portfolioCfg, dates[0])
	if err != nil {
		return MultiSessionReport{}, err
	}
	s, err := factory(portfolio)
	if err != nil {
		return MultiSessionReport{}, fmt.Errorf("create portfolio-aware strategy: %w", err)
	}
	if s == nil {
		return MultiSessionReport{}, errors.New("strategy factory returned nil")
	}
	decisions := make([]DecisionEvidence, 0)
	s = &evidenceBatchStrategy{delegate: s, location: loc, decisions: &decisions}
	handler, err := papertrading.NewBatchPaperTradingHandler(s, portfolio, entryQuantity)
	if err != nil {
		return MultiSessionReport{}, err
	}
	latestMarks := make(map[string]papertrading.Money)
	points := make([]paperanalytics.EquityPoint, 0)
	results := make([]simulation.Result, 0, len(sessions))
	sessionEvidence := make([]SessionEvidence, 0, len(sessions))
	status := "COMPLETED"

	for i, session := range sessions {
		if err := ctx.Err(); err != nil {
			status = "CANCELLED"
			return finishWithEvidence(status, results, sessionEvidence, portfolio, latestMarks, points, err)
		}
		auditLoc := session.Simulation.Audit.Location
		if auditLoc == nil {
			session.Simulation.Audit.Location = loc
		} else if auditLoc.String() != loc.String() {
			return MultiSessionReport{}, errors.New("all sessions must use the same exchange timezone")
		}
		if i > 0 {
			if err := portfolio.BeginSessionRiskBaseline(latestMarks); err != nil {
				return finishMultiSession("FAILED", results, portfolio, latestMarks, points, fmt.Errorf("reset daily risk baseline for %s: %w", dates[i].Format("2006-01-02"), err))
			}
		}
		dateKey := dates[i].Format("2006-01-02")
		startingEquity, err := markedEquity(portfolio, latestMarks)
		if err != nil {
			return MultiSessionReport{}, err
		}
		startingCash := portfolio.Cash
		startingRealised := portfolio.RealisedPnL
		orderStart, fillStart, ledgerStart := len(portfolio.Orders), len(portfolio.Fills), len(portfolio.Ledger)
		orderStatusesBefore := make(map[string]papertrading.OrderStatus, len(portfolio.Orders))
		for _, order := range portfolio.Orders {
			orderStatusesBefore[order.ID] = order.Status
		}
		sessionRiskEvents := make([]RiskEvent, 0)
		tracking := func(ctx context.Context, batch replay.EventBatch) error {
			if err := handler(ctx, batch); err != nil {
				return err
			}
			for _, event := range batch.Events {
				if event.Instrument == nil {
					return errors.New("causal replay event has no resolved instrument")
				}
				mark, err := papertrading.ParseMoney(fmt.Sprintf("%.2f", event.Candle.Close))
				if err != nil {
					return fmt.Errorf("mark %s: %w", event.Instrument.TradingSymbol, err)
				}
				latestMarks[papertrading.InstrumentKey(*event.Instrument)] = mark
			}
			equity, err := markedEquity(portfolio, latestMarks)
			if err != nil {
				return err
			}
			points = append(points, paperanalytics.EquityPoint{Timestamp: batch.AvailableAt, EquityPaise: int64(equity), CashPaise: int64(portfolio.Cash)})
			if err := portfolio.CheckRisk(latestMarks); err != nil {
				portfolio.StopEmergency()
				sessionRiskEvents = append(sessionRiskEvents, RiskEvent{Timestamp: batch.AvailableAt, Kind: "CENTRAL_RISK_STOP", Detail: err.Error()})
				return fmt.Errorf("centralized risk stop: %w", err)
			}
			return nil
		}
		result, runErr := simulation.RunCausal(ctx, session.Simulation, session.Resolver, tracking)
		results = append(results, result)
		endEquity, equityErr := markedEquity(portfolio, latestMarks)
		if equityErr != nil {
			return MultiSessionReport{}, equityErr
		}
		unrealised, unrealisedErr := portfolio.UnrealisedPnL(latestMarks)
		if unrealisedErr != nil {
			return MultiSessionReport{}, unrealisedErr
		}
		evidence := SessionEvidence{SessionDate: dateKey, Status: result.Status, AuditStatus: result.Audit.Status,
			StartingCash: startingCash, EndingCash: portfolio.Cash, StartingEquity: startingEquity, EndingEquity: endEquity,
			NetEquityChange: endEquity - startingEquity, RealisedPnLChange: portfolio.RealisedPnL - startingRealised,
			UnrealisedPnLAtEnd: unrealised, Decisions: decisionsForDate(decisions, dateKey, loc), RiskEvents: append([]RiskEvent(nil), sessionRiskEvents...)}
		if result.CausalReplay != nil {
			evidence.CausalEventCount = result.CausalReplay.EventCount
			evidence.CausalBatchCount = result.CausalReplay.BatchCount
		}
		for _, order := range portfolio.Orders[orderStart:] {
			if sameLocalDate(order.CreatedAt, dates[i], loc) {
				evidence.OrdersCreated = append(evidence.OrdersCreated, order)
			}
		}
		for _, order := range portfolio.Orders {
			if order.Status == papertrading.OrderRejected && orderStatusesBefore[order.ID] != papertrading.OrderRejected && order.RejectedAt != nil && sameLocalDate(*order.RejectedAt, dates[i], loc) {
				evidence.RiskEvents = append(evidence.RiskEvents, RiskEvent{Timestamp: *order.RejectedAt, Kind: "ORDER_REJECTED", OrderID: order.ID, Detail: order.RejectReason})
			}
		}
		for _, fill := range portfolio.Fills[fillStart:] {
			if sameLocalDate(fill.Timestamp, dates[i], loc) {
				evidence.Fills = append(evidence.Fills, fill)
			}
		}
		for _, entry := range portfolio.Ledger[ledgerStart:] {
			if sameLocalDate(entry.Timestamp, dates[i], loc) {
				evidence.LedgerEntries = append(evidence.LedgerEntries, entry)
			}
		}
		sessionEvidence = append(sessionEvidence, evidence)
		if runErr != nil {
			status = "FAILED"
			if portfolio.EmergencyStopped {
				status = "RISK_STOPPED"
			}
			return finishWithEvidence(status, results, sessionEvidence, portfolio, latestMarks, points, runErr)
		}
	}
	report, err := finishMultiSession(status, results, portfolio, latestMarks, points, nil)
	if err != nil {
		return report, err
	}
	report.SessionEvidence = sessionEvidence
	report.Attribution = buildAttribution(report, sessionEvidence)
	return report, nil
}

func finishMultiSession(status string, sessions []simulation.Result, portfolio *papertrading.Portfolio, latestMarks map[string]papertrading.Money, points []paperanalytics.EquityPoint, runErr error) (MultiSessionReport, error) {
	report := MultiSessionReport{Status: status, Sessions: sessions, Portfolio: portfolio, Marks: make(map[string]papertrading.Money), EmergencyStopped: portfolio.EmergencyStopped}
	for key, position := range portfolio.Positions {
		if position.Quantity <= 0 {
			continue
		}
		mark, ok := latestMarks[key]
		if !ok {
			continue
		}
		value, err := multiplyForReport(mark, position.Quantity)
		if err != nil {
			return report, err
		}
		report.Marks[key] = mark
		report.EndingMarketValue, err = addForReport(report.EndingMarketValue, value)
		if err != nil {
			return report, err
		}
		report.OpenPositions++
	}
	var err error
	report.UnrealisedPnL, err = portfolio.UnrealisedPnL(report.Marks)
	if err != nil {
		return report, err
	}
	report.EndingEquity, err = addForReport(portfolio.Cash, report.EndingMarketValue)
	if err != nil {
		return report, err
	}
	report.Analytics = paperanalytics.Calculate(int64(portfolio.StartingCash), int64(report.EndingEquity), completedTradeCount(portfolio.Fills), points)
	for _, order := range portfolio.Orders {
		switch order.Status {
		case papertrading.OrderPending:
			report.PendingOrders++
		case papertrading.OrderRejected:
			report.RejectedOrders++
		}
	}
	if runErr != nil {
		return report, runErr
	}
	return report, nil
}

func finishWithEvidence(status string, results []simulation.Result, evidence []SessionEvidence, portfolio *papertrading.Portfolio, marks map[string]papertrading.Money, points []paperanalytics.EquityPoint, runErr error) (MultiSessionReport, error) {
	report, finishErr := finishMultiSession(status, results, portfolio, marks, points, runErr)
	if finishErr != nil {
		return report, finishErr
	}
	report.SessionEvidence = evidence
	report.Attribution = buildAttribution(report, evidence)
	return report, runErr
}

func buildAttribution(report MultiSessionReport, sessions []SessionEvidence) PerformanceAttribution {
	result := PerformanceAttribution{SessionCount: len(sessions), StartingCash: report.Portfolio.StartingCash,
		EndingEquity: report.EndingEquity, NetEquityChange: report.EndingEquity - report.Portfolio.StartingCash,
		RealisedPnL: report.Portfolio.RealisedPnL, UnrealisedPnL: report.UnrealisedPnL,
		MaxDrawdownPercent: report.Analytics.MaxDrawdownPercent,
		MetricBasis:        "descriptive historical paper-simulation attribution; no fees/slippage model; not predictive"}
	for _, session := range sessions {
		result.DecisionCandidateCount += len(session.Decisions)
		result.OrderCount += len(session.OrdersCreated)
		result.FillCount += len(session.Fills)
		for _, order := range session.OrdersCreated {
			if order.Status == papertrading.OrderRejected {
				result.RejectedOrderCount++
			}
		}
	}
	result.CompletedTradeCount = report.Analytics.TradeCount
	return result
}

func decisionsForDate(all []DecisionEvidence, date string, loc *time.Location) []DecisionEvidence {
	out := make([]DecisionEvidence, 0)
	for _, decision := range all {
		if decision.SessionDate == date {
			out = append(out, decision)
		}
	}
	return out
}

func sameLocalDate(value, date time.Time, loc *time.Location) bool {
	if value.IsZero() {
		return false
	}
	y, m, d := value.In(loc).Date()
	dy, dm, dd := date.In(loc).Date()
	return y == dy && m == dm && d == dd
}

type evidenceBatchStrategy struct {
	delegate  strategy.BatchStrategy
	location  *time.Location
	decisions *[]DecisionEvidence
}

func (s *evidenceBatchStrategy) Name() string { return s.delegate.Name() }

func (s *evidenceBatchStrategy) EvaluateBatch(ctx context.Context, batch replay.EventBatch) ([]strategy.Signal, error) {
	candidates, err := s.delegate.EvaluateBatch(ctx, batch)
	if err != nil {
		return nil, err
	}
	date := batch.AvailableAt.In(s.location).Format("2006-01-02")
	references := make([]strategy.EventReference, 0, len(batch.Events))
	for _, event := range batch.Events {
		references = append(references, strategy.EventReference{Sequence: event.Sequence, Instrument: event.Candle.Instrument,
			Interval: event.Candle.Interval, CandleStart: event.Timestamp, AvailableAt: event.AvailableAt})
	}
	for _, candidate := range candidates {
		candidate.StrategyName = s.delegate.Name()
		candidate.EvaluationAvailableAt = batch.AvailableAt
		candidate.EvaluationEvents = append([]strategy.EventReference(nil), references...)
		if len(batch.Events) == 1 {
			candidate.SourceInstrument = batch.Events[0].Candle.Instrument
			candidate.SourceInterval = batch.Events[0].Candle.Interval
			candidate.SourceTimestamp = batch.Events[0].Timestamp
		}
		*s.decisions = append(*s.decisions, DecisionEvidence{SessionDate: date, AvailableAt: batch.AvailableAt, Outcome: "CANDIDATE_EMITTED", Signal: candidate})
	}
	return candidates, nil
}

func markedEquity(portfolio *papertrading.Portfolio, marks map[string]papertrading.Money) (papertrading.Money, error) {
	marketValue := papertrading.Money(0)
	for key, position := range portfolio.Positions {
		mark, ok := marks[key]
		if !ok {
			continue
		}
		value, err := multiplyForReport(mark, position.Quantity)
		if err != nil {
			return 0, err
		}
		marketValue, err = addForReport(marketValue, value)
		if err != nil {
			return 0, err
		}
	}
	return addForReport(portfolio.Cash, marketValue)
}
