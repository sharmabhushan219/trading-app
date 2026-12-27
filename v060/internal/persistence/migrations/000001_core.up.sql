CREATE TABLE instruments (
    id BIGSERIAL PRIMARY KEY,
    provider VARCHAR(32) NOT NULL,
    exchange VARCHAR(24) NOT NULL,
    segment VARCHAR(32) NOT NULL,
    trading_symbol VARCHAR(100) NOT NULL,
    token VARCHAR(80) NOT NULL,
    name VARCHAR(180) NOT NULL DEFAULT '',
    instrument_type VARCHAR(20) NOT NULL,
    tick_size NUMERIC(20,8) NOT NULL CHECK (tick_size > 0),
    lot_size INTEGER NOT NULL CHECK (lot_size > 0),
    active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ux_instrument_identity UNIQUE (provider, exchange, segment, trading_symbol, token)
);
CREATE INDEX idx_instruments_symbol ON instruments (trading_symbol);

CREATE TABLE market_sessions (
    id BIGSERIAL PRIMARY KEY,
    exchange VARCHAR(24) NOT NULL,
    session_date DATE NOT NULL,
    status VARCHAR(24) NOT NULL,
    provider VARCHAR(32) NOT NULL,
    started_at TIMESTAMPTZ,
    ended_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ux_market_session UNIQUE (exchange, session_date)
);
CREATE INDEX idx_market_sessions_status ON market_sessions (status);

CREATE TABLE market_events (
    id BIGSERIAL PRIMARY KEY,
    provider VARCHAR(32) NOT NULL,
    instrument VARCHAR(100) NOT NULL,
    event_type VARCHAR(32) NOT NULL,
    exchange_time TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL,
    last_price NUMERIC(20,8) NOT NULL CHECK (last_price > 0),
    bid NUMERIC(20,8),
    ask NUMERIC(20,8),
    payload JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_market_events_symbol_time ON market_events (provider, instrument, exchange_time DESC);
CREATE INDEX idx_market_events_received_at ON market_events (received_at DESC);

CREATE TABLE candles (
    id BIGSERIAL PRIMARY KEY,
    provider VARCHAR(32) NOT NULL,
    instrument VARCHAR(100) NOT NULL,
    interval VARCHAR(12) NOT NULL,
    candle_start TIMESTAMPTZ NOT NULL,
    open NUMERIC(20,8) NOT NULL CHECK (open > 0),
    high NUMERIC(20,8) NOT NULL CHECK (high > 0),
    low NUMERIC(20,8) NOT NULL CHECK (low > 0),
    close NUMERIC(20,8) NOT NULL CHECK (close > 0),
    volume NUMERIC(24,4) NOT NULL CHECK (volume >= 0),
    is_final BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ux_candle_identity UNIQUE (provider, instrument, interval, candle_start),
    CONSTRAINT ck_candle_ohlc CHECK (high >= GREATEST(open, close, low) AND low <= LEAST(open, close, high))
);
CREATE INDEX idx_candle_lookup ON candles (instrument, interval, candle_start DESC);

CREATE TABLE strategy_runs (
    id BIGSERIAL PRIMARY KEY,
    run_key VARCHAR(120) NOT NULL UNIQUE,
    strategy_name VARCHAR(120) NOT NULL,
    status VARCHAR(32) NOT NULL,
    data_mode VARCHAR(24) NOT NULL,
    configuration JSONB NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_strategy_runs_status ON strategy_runs (status);

CREATE TABLE strategy_decisions (
    id BIGSERIAL PRIMARY KEY,
    run_id BIGINT NOT NULL REFERENCES strategy_runs(id),
    instrument VARCHAR(100) NOT NULL,
    decision VARCHAR(24) NOT NULL,
    reason TEXT NOT NULL,
    observed_at TIMESTAMPTZ NOT NULL,
    market_event_id BIGINT REFERENCES market_events(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_strategy_decisions_run ON strategy_decisions (run_id, observed_at);

CREATE TABLE paper_orders (
    id BIGSERIAL PRIMARY KEY,
    run_id BIGINT NOT NULL REFERENCES strategy_runs(id),
    client_ref VARCHAR(120) NOT NULL UNIQUE,
    instrument VARCHAR(100) NOT NULL,
    side VARCHAR(8) NOT NULL CHECK (side IN ('BUY','SELL')),
    quantity BIGINT NOT NULL CHECK (quantity > 0),
    order_type VARCHAR(24) NOT NULL,
    status VARCHAR(32) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_paper_orders_run ON paper_orders (run_id, created_at);
CREATE INDEX idx_paper_orders_instrument ON paper_orders (instrument);
CREATE INDEX idx_paper_orders_status ON paper_orders (status);

CREATE TABLE paper_fills (
    id BIGSERIAL PRIMARY KEY,
    order_id BIGINT NOT NULL REFERENCES paper_orders(id),
    quantity BIGINT NOT NULL CHECK (quantity > 0),
    price NUMERIC(20,8) NOT NULL CHECK (price > 0),
    filled_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_paper_fills_order ON paper_fills (order_id, filled_at);


CREATE TABLE paper_positions (
    id BIGSERIAL PRIMARY KEY,
    run_id BIGINT NOT NULL REFERENCES strategy_runs(id),
    instrument VARCHAR(100) NOT NULL,
    quantity BIGINT NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    average_price NUMERIC(20,8) NOT NULL DEFAULT 0 CHECK (average_price >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ux_paper_position UNIQUE (run_id, instrument)
);

CREATE TABLE portfolio_ledger (
    id BIGSERIAL PRIMARY KEY,
    run_id BIGINT NOT NULL REFERENCES strategy_runs(id),
    entry_type VARCHAR(32) NOT NULL,
    amount NUMERIC(20,8) NOT NULL,
    currency VARCHAR(8) NOT NULL DEFAULT 'INR',
    reference VARCHAR(120) NOT NULL DEFAULT '',
    occurred_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_portfolio_ledger_run_time ON portfolio_ledger (run_id, occurred_at);

CREATE TABLE equity_snapshots (
    id BIGSERIAL PRIMARY KEY,
    run_id BIGINT NOT NULL REFERENCES strategy_runs(id),
    observed_at TIMESTAMPTZ NOT NULL,
    cash NUMERIC(20,8) NOT NULL,
    market_value NUMERIC(20,8) NOT NULL,
    equity NUMERIC(20,8) NOT NULL,
    realized_pnl NUMERIC(20,8) NOT NULL,
    unrealized_pnl NUMERIC(20,8) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_equity_run_time ON equity_snapshots (run_id, observed_at);
