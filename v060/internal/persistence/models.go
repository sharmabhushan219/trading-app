package persistence

import "time"

// Instrument is the provider-neutral instrument record used by persistence.
type Instrument struct {
	ID             uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Provider       string    `gorm:"size:32;not null;uniqueIndex:ux_instrument_identity,priority:1" json:"provider"`
	Exchange       string    `gorm:"size:24;not null;uniqueIndex:ux_instrument_identity,priority:2" json:"exchange"`
	Segment        string    `gorm:"size:32;not null;uniqueIndex:ux_instrument_identity,priority:3" json:"segment"`
	TradingSymbol  string    `gorm:"size:100;not null;uniqueIndex:ux_instrument_identity,priority:4;index:idx_instruments_symbol" json:"trading_symbol"`
	Token          string    `gorm:"size:80;not null;uniqueIndex:ux_instrument_identity,priority:5" json:"token"`
	Name           string    `gorm:"size:180;not null;default:''" json:"name"`
	InstrumentType string    `gorm:"size:20;not null" json:"instrument_type"`
	TickSize       float64   `gorm:"type:numeric(20,8);not null" json:"tick_size"`
	LotSize        int       `gorm:"not null" json:"lot_size"`
	Active         bool      `gorm:"not null;default:true" json:"active"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (Instrument) TableName() string { return "instruments" }

// MarketSession records the lifecycle of one exchange session.
type MarketSession struct {
	ID          uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Exchange    string     `gorm:"size:24;not null;uniqueIndex:ux_market_session,priority:1" json:"exchange"`
	SessionDate time.Time  `gorm:"type:date;not null;uniqueIndex:ux_market_session,priority:2" json:"session_date"`
	Status      string     `gorm:"size:24;not null;index:idx_market_sessions_status" json:"status"`
	Provider    string     `gorm:"size:32;not null" json:"provider"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	EndedAt     *time.Time `json:"ended_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (MarketSession) TableName() string { return "market_sessions" }

// MarketEvent stores a normalized quote or provider event. Payload is JSON text
// mapped to PostgreSQL JSONB by the migration.
type MarketEvent struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Provider     string    `gorm:"size:32;not null;index:idx_market_events_symbol_time,priority:1" json:"provider"`
	Instrument   string    `gorm:"size:100;not null;index:idx_market_events_symbol_time,priority:2" json:"instrument"`
	EventType    string    `gorm:"size:32;not null" json:"event_type"`
	ExchangeTime time.Time `gorm:"not null;index:idx_market_events_symbol_time,priority:3" json:"exchange_time"`
	ReceivedAt   time.Time `gorm:"not null;index:idx_market_events_received_at" json:"received_at"`
	LastPrice    float64   `gorm:"type:numeric(20,8);not null" json:"last_price"`
	Bid          *float64  `gorm:"type:numeric(20,8)" json:"bid,omitempty"`
	Ask          *float64  `gorm:"type:numeric(20,8)" json:"ask,omitempty"`
	Payload      string    `gorm:"type:jsonb;not null" json:"payload"`
	CreatedAt    time.Time `json:"created_at"`
}

func (MarketEvent) TableName() string { return "market_events" }

// Candle is the durable canonical candle record. Timestamp is the candle start.
type Candle struct {
	ID                uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	Provider          string    `gorm:"size:32;not null;uniqueIndex:ux_candle_identity,priority:1" json:"provider"`
	Instrument        string    `gorm:"size:100;not null;uniqueIndex:ux_candle_identity,priority:2;index:idx_candle_lookup,priority:1" json:"instrument"`
	Interval          string    `gorm:"size:12;not null;uniqueIndex:ux_candle_identity,priority:3;index:idx_candle_lookup,priority:2" json:"interval"`
	CandleStart       time.Time `gorm:"not null;uniqueIndex:ux_candle_identity,priority:4;index:idx_candle_lookup,priority:3,sort:desc" json:"candle_start"`
	Open              float64   `gorm:"type:numeric(20,8);not null" json:"open"`
	High              float64   `gorm:"type:numeric(20,8);not null" json:"high"`
	Low               float64   `gorm:"type:numeric(20,8);not null" json:"low"`
	Close             float64   `gorm:"type:numeric(20,8);not null" json:"close"`
	Volume            float64   `gorm:"type:numeric(24,4);not null" json:"volume"`
	IsFinal           bool      `gorm:"not null;default:false" json:"is_final"`
	SourceKind        string    `gorm:"size:32;not null;default:LEGACY_UNKNOWN" json:"source_kind"`
	VolumeStatus      string    `gorm:"size:24;not null;default:UNKNOWN" json:"volume_status"`
	SourceEventCount  int       `gorm:"not null;default:0" json:"source_event_count"`
	SourceEventDigest string    `gorm:"size:64;not null;default:''" json:"source_event_digest"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func (Candle) TableName() string { return "candles" }

// StrategyRun provides a persistent parent record for future simulations.
type StrategyRun struct {
	ID            uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	RunKey        string     `gorm:"size:120;not null;uniqueIndex" json:"run_key"`
	StrategyName  string     `gorm:"size:120;not null" json:"strategy_name"`
	Status        string     `gorm:"size:32;not null;index:idx_strategy_runs_status" json:"status"`
	DataMode      string     `gorm:"size:24;not null" json:"data_mode"`
	Configuration string     `gorm:"type:jsonb;not null" json:"configuration"`
	StartedAt     time.Time  `json:"started_at"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (StrategyRun) TableName() string { return "strategy_runs" }

// StrategyDecision records an explainable strategy result against an optional
// market event. It contains no broker order identifier or execution request.
type StrategyDecision struct {
	ID            uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	RunID         uint64    `gorm:"not null;index:idx_strategy_decisions_run,priority:1" json:"run_id"`
	Instrument    string    `gorm:"size:100;not null" json:"instrument"`
	Decision      string    `gorm:"size:24;not null" json:"decision"`
	Reason        string    `gorm:"type:text;not null" json:"reason"`
	ObservedAt    time.Time `gorm:"not null;index:idx_strategy_decisions_run,priority:2" json:"observed_at"`
	MarketEventID *uint64   `json:"market_event_id,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

func (StrategyDecision) TableName() string { return "strategy_decisions" }

// PaperOrder is explicitly a simulated order; it has no broker order identifier.
type PaperOrder struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	RunID      uint64    `gorm:"not null;index:idx_paper_orders_run,priority:1" json:"run_id"`
	ClientRef  string    `gorm:"size:120;not null;uniqueIndex" json:"client_ref"`
	Instrument string    `gorm:"size:100;not null;index:idx_paper_orders_instrument" json:"instrument"`
	Side       string    `gorm:"size:8;not null" json:"side"`
	Quantity   int64     `gorm:"not null" json:"quantity"`
	OrderType  string    `gorm:"size:24;not null" json:"order_type"`
	Status     string    `gorm:"size:32;not null;index:idx_paper_orders_status" json:"status"`
	CreatedAt  time.Time `gorm:"index:idx_paper_orders_run,priority:2" json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func (PaperOrder) TableName() string { return "paper_orders" }

// PaperFill is a simulated fill linked to a paper order.
type PaperFill struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	OrderID   uint64    `gorm:"not null;index:idx_paper_fills_order,priority:1" json:"order_id"`
	Quantity  int64     `gorm:"not null" json:"quantity"`
	Price     float64   `gorm:"type:numeric(20,8);not null" json:"price"`
	FilledAt  time.Time `gorm:"not null;index:idx_paper_fills_order,priority:2" json:"filled_at"`
	CreatedAt time.Time `json:"created_at"`
}

func (PaperFill) TableName() string { return "paper_fills" }

// PaperPosition is a simulated long position within one strategy run.
type PaperPosition struct {
	ID           uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	RunID        uint64    `gorm:"not null;uniqueIndex:ux_paper_position,priority:1" json:"run_id"`
	Instrument   string    `gorm:"size:100;not null;uniqueIndex:ux_paper_position,priority:2" json:"instrument"`
	Quantity     int64     `gorm:"not null;default:0" json:"quantity"`
	AveragePrice float64   `gorm:"type:numeric(20,8);not null;default:0" json:"average_price"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (PaperPosition) TableName() string { return "paper_positions" }

// PortfolioLedger is an append-only simulated cash/portfolio event.
type PortfolioLedger struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	RunID      uint64    `gorm:"not null;index:idx_portfolio_ledger_run_time,priority:1" json:"run_id"`
	EntryType  string    `gorm:"size:32;not null" json:"entry_type"`
	Amount     float64   `gorm:"type:numeric(20,8);not null" json:"amount"`
	Currency   string    `gorm:"size:8;not null;default:'INR'" json:"currency"`
	Reference  string    `gorm:"size:120;not null;default:''" json:"reference"`
	OccurredAt time.Time `gorm:"not null;index:idx_portfolio_ledger_run_time,priority:2" json:"occurred_at"`
	CreatedAt  time.Time `json:"created_at"`
}

func (PortfolioLedger) TableName() string { return "portfolio_ledger" }

// EquitySnapshot stores a point-in-time simulated portfolio valuation.
type EquitySnapshot struct {
	ID            uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	RunID         uint64    `gorm:"not null;index:idx_equity_run_time,priority:1" json:"run_id"`
	ObservedAt    time.Time `gorm:"not null;index:idx_equity_run_time,priority:2" json:"observed_at"`
	Cash          float64   `gorm:"type:numeric(20,8);not null" json:"cash"`
	MarketValue   float64   `gorm:"type:numeric(20,8);not null" json:"market_value"`
	Equity        float64   `gorm:"type:numeric(20,8);not null" json:"equity"`
	RealizedPnL   float64   `gorm:"type:numeric(20,8);not null" json:"realized_pnl"`
	UnrealizedPnL float64   `gorm:"type:numeric(20,8);not null" json:"unrealized_pnl"`
	CreatedAt     time.Time `json:"created_at"`
}

func (EquitySnapshot) TableName() string { return "equity_snapshots" }
