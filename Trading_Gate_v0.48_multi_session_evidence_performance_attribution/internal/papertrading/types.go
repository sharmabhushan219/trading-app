package papertrading

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
)

type Side string

const (
	Buy  Side = "BUY"
	Sell Side = "SELL"
)

type OrderStatus string

const (
	OrderPending   OrderStatus = "PENDING"
	OrderFilled    OrderStatus = "FILLED"
	OrderRejected  OrderStatus = "REJECTED"
	OrderCancelled OrderStatus = "CANCELLED"
)

type OrderType string

const (
	MarketNextOpen OrderType = "MARKET_NEXT_OPEN"
)

type Order struct {
	ID            string                 `json:"id"`
	Instrument    instruments.Instrument `json:"instrument"`
	Side          Side                   `json:"side"`
	Quantity      int64                  `json:"quantity"`
	Type          OrderType              `json:"type"`
	Status        OrderStatus            `json:"status"`
	CreatedAt     time.Time              `json:"created_at"`
	EligibleAfter time.Time              `json:"eligible_after"`
	FilledAt      *time.Time             `json:"filled_at,omitempty"`
	RejectedAt    *time.Time             `json:"rejected_at,omitempty"`
	RejectReason  string                 `json:"reject_reason,omitempty"`
}

type Fill struct {
	ID         string                 `json:"id"`
	OrderID    string                 `json:"order_id"`
	Instrument instruments.Instrument `json:"instrument"`
	Side       Side                   `json:"side"`
	Quantity   int64                  `json:"quantity"`
	Price      Money                  `json:"price_paise"`
	Value      Money                  `json:"value_paise"`
	Timestamp  time.Time              `json:"timestamp"`
}

type Position struct {
	Instrument instruments.Instrument `json:"instrument"`
	Quantity   int64                  `json:"quantity"`
	CostBasis  Money                  `json:"cost_basis_paise"`
}

func (p Position) AverageCost() Money {
	if p.Quantity <= 0 {
		return 0
	}
	return p.CostBasis / Money(p.Quantity)
}

type LedgerKind string

const (
	LedgerDeposit LedgerKind = "DEPOSIT"
	LedgerBuy     LedgerKind = "BUY"
	LedgerSell    LedgerKind = "SELL"
)

type CashLedgerEntry struct {
	Sequence     uint64     `json:"sequence"`
	Kind         LedgerKind `json:"kind"`
	Amount       Money      `json:"amount_paise"` // signed cash movement
	OrderID      string     `json:"order_id,omitempty"`
	FillID       string     `json:"fill_id,omitempty"`
	Timestamp    time.Time  `json:"timestamp"`
	BalanceAfter Money      `json:"balance_after_paise"`
}

type RiskLimits struct {
	MaxOrderValue    Money `json:"max_order_value_paise"`
	MaxPositionValue Money `json:"max_position_value_paise"`
	MaxGrossExposure Money `json:"max_gross_exposure_paise"`
	MaxDailyLoss     Money `json:"max_daily_loss_paise"`
}

type Config struct {
	StartingCash Money
	Risk         RiskLimits
}

type Portfolio struct {
	StartingCash        Money               `json:"starting_cash_paise"`
	DailyStartingEquity Money               `json:"daily_starting_equity_paise"`
	Cash                Money               `json:"cash_paise"`
	Risk                RiskLimits          `json:"risk_limits"`
	Positions           map[string]Position `json:"positions"`
	Orders              []Order             `json:"orders"`
	Fills               []Fill              `json:"fills"`
	Ledger              []CashLedgerEntry   `json:"cash_ledger"`
	RealisedPnL         Money               `json:"realised_pnl_paise"`
	EmergencyStopped    bool                `json:"emergency_stopped"`
}

func NewPortfolio(cfg Config, at time.Time) (*Portfolio, error) {
	if cfg.StartingCash <= 0 {
		return nil, errors.New("starting cash must be positive")
	}
	if at.IsZero() {
		return nil, errors.New("portfolio creation time is required")
	}
	if cfg.Risk.MaxOrderValue < 0 || cfg.Risk.MaxPositionValue < 0 ||
		cfg.Risk.MaxGrossExposure < 0 || cfg.Risk.MaxDailyLoss < 0 {
		return nil, errors.New("risk limits must not be negative")
	}
	p := &Portfolio{StartingCash: cfg.StartingCash, DailyStartingEquity: cfg.StartingCash, Cash: cfg.StartingCash, Risk: cfg.Risk, Positions: map[string]Position{}}
	p.Ledger = append(p.Ledger, CashLedgerEntry{Sequence: 1, Kind: LedgerDeposit, Amount: cfg.StartingCash, Timestamp: at, BalanceAfter: cfg.StartingCash})
	return p, nil
}

func InstrumentKey(in instruments.Instrument) string {
	return strings.ToLower(strings.TrimSpace(in.Provider)) + "|" + strings.ToUpper(strings.TrimSpace(in.Exchange)) + "|" + strings.ToUpper(strings.TrimSpace(in.Segment)) + "|" + strings.ToUpper(strings.TrimSpace(in.TradingSymbol)) + "|" + strings.TrimSpace(in.Token)
}

func validateCashEquity(in instruments.Instrument) error {
	if in.Type != instruments.TypeEquity {
		return fmt.Errorf("paper trading supports cash equities only; got instrument type %q", in.Type)
	}
	if strings.TrimSpace(in.Provider) == "" || strings.TrimSpace(in.Exchange) == "" || strings.TrimSpace(in.Segment) == "" || strings.TrimSpace(in.TradingSymbol) == "" || strings.TrimSpace(in.Token) == "" {
		return errors.New("instrument identity fields are required")
	}
	if in.LotSize <= 0 {
		return errors.New("equity lot size must be positive")
	}
	if _, err := priceFromRupees(in.TickSize); err != nil {
		return fmt.Errorf("invalid instrument tick size: %w", err)
	}
	return nil
}
