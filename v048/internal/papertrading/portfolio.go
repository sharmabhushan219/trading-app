package papertrading

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"time"

	"trading-gate-offline-data-proof/internal/instruments"
)

func (p *Portfolio) SubmitOrder(order Order) error {
	if p == nil {
		return errors.New("portfolio must not be nil")
	}
	if p.EmergencyStopped {
		return errors.New("paper trading is emergency stopped")
	}
	if order.ID == "" {
		return errors.New("order ID is required")
	}
	for _, existing := range p.Orders {
		if existing.ID == order.ID {
			return fmt.Errorf("duplicate order ID %q", order.ID)
		}
	}
	if err := validateCashEquity(order.Instrument); err != nil {
		return err
	}
	if order.Side != Buy && order.Side != Sell {
		return fmt.Errorf("unsupported order side %q", order.Side)
	}
	if order.Quantity <= 0 {
		return errors.New("order quantity must be positive")
	}
	if order.Quantity%int64(order.Instrument.LotSize) != 0 {
		return fmt.Errorf("order quantity must be a multiple of equity lot size %d", order.Instrument.LotSize)
	}
	if order.Type != MarketNextOpen {
		return fmt.Errorf("unsupported order type %q", order.Type)
	}
	if order.CreatedAt.IsZero() || order.EligibleAfter.IsZero() || order.EligibleAfter.Before(order.CreatedAt) {
		return errors.New("eligible-after time must not be before order creation time")
	}
	key := InstrumentKey(order.Instrument)
	if order.Side == Sell && p.Positions[key].Quantity < order.Quantity {
		return errors.New("sell quantity exceeds available long position")
	}
	order.Status = OrderPending
	p.Orders = append(p.Orders, order)
	return nil
}

// ProcessCandle fills eligible pending orders at this candle's open. Call it
// before evaluating strategy signals from this candle to prevent look-ahead.
func (p *Portfolio) ProcessCandle(instrument instruments.Instrument, at time.Time, open float64) ([]Fill, error) {
	if p == nil {
		return nil, errors.New("portfolio must not be nil")
	}
	if p.EmergencyStopped {
		return nil, nil
	}
	if at.IsZero() {
		return nil, errors.New("candle time is required")
	}
	price, err := priceFromRupees(open)
	if err != nil {
		return nil, err
	}
	snapshot := clonePortfolio(p)
	committed := false
	defer func() {
		if !committed {
			*p = *snapshot
		}
	}()
	var fills []Fill
	for i := range p.Orders {
		o := &p.Orders[i]
		if o.Status != OrderPending || InstrumentKey(o.Instrument) != InstrumentKey(instrument) || o.EligibleAfter.After(at) {
			continue
		}
		if o.Instrument.TickSize <= 0 || math.Abs(float64(price)-math.Round(open*100)) > 0.000001 {
			return nil, errors.New("invalid candle open price")
		}
		tick, _ := priceFromRupees(o.Instrument.TickSize)
		if tick <= 0 || price%tick != 0 {
			o.Status = OrderRejected
			rejectedAt := at
			o.RejectedAt = &rejectedAt
			o.RejectReason = "candle open is not aligned to instrument tick size"
			continue
		}
		value, arithmeticErr := multiplyMoneyQuantity(price, o.Quantity)
		if arithmeticErr != nil {
			return nil, fmt.Errorf("order %s value: %w", o.ID, arithmeticErr)
		}
		if p.Risk.MaxOrderValue > 0 && value > p.Risk.MaxOrderValue {
			o.Status = OrderRejected
			rejectedAt := at
			o.RejectedAt = &rejectedAt
			o.RejectReason = "order exceeds maximum order value"
			continue
		}
		key := InstrumentKey(o.Instrument)
		position := p.Positions[key]
		if o.Side == Buy {
			if value > p.Cash {
				o.Status = OrderRejected
				rejectedAt := at
				o.RejectedAt = &rejectedAt
				o.RejectReason = "insufficient simulated cash"
				continue
			}
			newPositionValue, addErr := addMoney(position.CostBasis, value)
			if addErr != nil {
				return nil, fmt.Errorf("order %s position value: %w", o.ID, addErr)
			}
			if p.Risk.MaxPositionValue > 0 && newPositionValue > p.Risk.MaxPositionValue {
				o.Status = OrderRejected
				rejectedAt := at
				o.RejectedAt = &rejectedAt
				o.RejectReason = "position exceeds maximum position value"
				continue
			}
			gross, grossErr := p.grossExposureChecked()
			if grossErr != nil {
				return fills, grossErr
			}
			newGross, addErr := addMoney(gross, value)
			if addErr != nil {
				return fills, addErr
			}
			newGross, addErr = addMoney(newGross, -position.CostBasis)
			if addErr != nil {
				return fills, addErr
			}
			if p.Risk.MaxGrossExposure > 0 && newGross > p.Risk.MaxGrossExposure {
				o.Status = OrderRejected
				rejectedAt := at
				o.RejectedAt = &rejectedAt
				o.RejectReason = "buy exceeds maximum gross exposure"
				continue
			}
		} else if position.Quantity < o.Quantity {
			o.Status = OrderRejected
			rejectedAt := at
			o.RejectedAt = &rejectedAt
			o.RejectReason = "sell quantity exceeds available long position"
			continue
		}
		fill := Fill{ID: fmt.Sprintf("%s-FILL", o.ID), OrderID: o.ID, Instrument: o.Instrument, Side: o.Side, Quantity: o.Quantity, Price: price, Value: value, Timestamp: at}
		if err := p.applyFill(fill); err != nil {
			return nil, fmt.Errorf("apply fill for order %s: %w", o.ID, err)
		}
		o.Status = OrderFilled
		filledAt := at
		o.FilledAt = &filledAt
		p.Fills = append(p.Fills, fill)
		fills = append(fills, fill)
	}
	committed = true
	return fills, nil
}

func (p *Portfolio) applyFill(f Fill) error {
	key := InstrumentKey(f.Instrument)
	pos := p.Positions[key]
	if f.Side == Buy {
		if f.Value > p.Cash {
			return errors.New("insufficient cash")
		}
		if f.Quantity > math.MaxInt64-pos.Quantity {
			return errors.New("position quantity overflows")
		}
		newCost, err := addMoney(pos.CostBasis, f.Value)
		if err != nil {
			return fmt.Errorf("position cost basis: %w", err)
		}
		newCash, err := addMoney(p.Cash, -f.Value)
		if err != nil {
			return fmt.Errorf("cash balance: %w", err)
		}
		pos.Instrument = f.Instrument
		pos.Quantity += f.Quantity
		pos.CostBasis = newCost
		p.Cash = newCash
		p.Positions[key] = pos
		p.appendLedger(LedgerBuy, -f.Value, f, f.Timestamp)
		return nil
	}
	if pos.Quantity < f.Quantity {
		return errors.New("sell exceeds long position")
	}
	allocated, err := proportionalMoney(pos.CostBasis, f.Quantity, pos.Quantity)
	if err != nil {
		return fmt.Errorf("allocate sold cost basis: %w", err)
	}
	proceeds := f.Value
	gain, err := addMoney(proceeds, -allocated)
	if err != nil {
		return fmt.Errorf("realised P&L: %w", err)
	}
	newRealised, err := addMoney(p.RealisedPnL, gain)
	if err != nil {
		return fmt.Errorf("realised P&L total: %w", err)
	}
	newCash, err := addMoney(p.Cash, proceeds)
	if err != nil {
		return fmt.Errorf("cash balance: %w", err)
	}
	p.RealisedPnL = newRealised
	p.Cash = newCash
	pos.Quantity -= f.Quantity
	pos.CostBasis -= allocated
	if pos.Quantity == 0 {
		delete(p.Positions, key)
	} else {
		p.Positions[key] = pos
	}
	p.appendLedger(LedgerSell, proceeds, f, f.Timestamp)
	return nil
}

func (p *Portfolio) appendLedger(kind LedgerKind, amount Money, f Fill, at time.Time) {
	p.Ledger = append(p.Ledger, CashLedgerEntry{Sequence: uint64(len(p.Ledger) + 1), Kind: kind, Amount: amount, OrderID: f.OrderID, FillID: f.ID, Timestamp: at, BalanceAfter: p.Cash})
}

func (p *Portfolio) UnrealisedPnL(prices map[string]Money) (Money, error) {
	var total Money
	for key, pos := range p.Positions {
		if price, ok := prices[key]; ok {
			marketValue, err := multiplyMoneyQuantity(price, pos.Quantity)
			if err != nil {
				return 0, err
			}
			gain, err := addMoney(marketValue, -pos.CostBasis)
			if err != nil {
				return 0, err
			}
			total, err = addMoney(total, gain)
			if err != nil {
				return 0, err
			}
		}
	}
	return total, nil
}

func (p *Portfolio) GrossExposure() Money {
	value, err := p.grossExposureChecked()
	if err != nil {
		return Money(math.MaxInt64)
	}
	return value
}

func (p *Portfolio) grossExposureChecked() (Money, error) {
	if p == nil {
		return 0, nil
	}
	var total Money
	for _, position := range p.Positions {
		var err error
		total, err = addMoney(total, position.CostBasis)
		if err != nil {
			return 0, fmt.Errorf("gross exposure: %w", err)
		}
	}
	return total, nil
}

func addMoney(a, b Money) (Money, error) {
	if (b > 0 && a > Money(math.MaxInt64)-b) || (b < 0 && a < Money(math.MinInt64)-b) {
		return 0, errors.New("money arithmetic overflows")
	}
	return a + b, nil
}

func multiplyMoneyQuantity(value Money, quantity int64) (Money, error) {
	if quantity < 0 {
		return 0, errors.New("quantity must not be negative")
	}
	v := new(big.Int).Mul(big.NewInt(int64(value)), big.NewInt(quantity))
	if !v.IsInt64() {
		return 0, errors.New("money multiplication overflows")
	}
	return Money(v.Int64()), nil
}

func proportionalMoney(total Money, part, whole int64) (Money, error) {
	if part < 0 || whole <= 0 || part > whole {
		return 0, errors.New("invalid proportional quantity")
	}
	v := new(big.Int).Mul(big.NewInt(int64(total)), big.NewInt(part))
	v.Quo(v, big.NewInt(whole))
	if !v.IsInt64() {
		return 0, errors.New("proportional money calculation overflows")
	}
	return Money(v.Int64()), nil
}

func (p *Portfolio) StopEmergency() {
	if p == nil {
		return
	}
	p.EmergencyStopped = true
	for i := range p.Orders {
		if p.Orders[i].Status == OrderPending {
			p.Orders[i].Status = OrderCancelled
			p.Orders[i].RejectReason = "emergency simulation shutdown"
		}
	}
}

func (p *Portfolio) CheckRisk(prices map[string]Money) error {
	if p == nil {
		return errors.New("portfolio must not be nil")
	}
	gross, err := p.grossExposureChecked()
	if err != nil {
		return err
	}
	if p.Risk.MaxGrossExposure > 0 && gross > p.Risk.MaxGrossExposure {
		return errors.New("portfolio gross exposure exceeds configured limit")
	}
	if p.Risk.MaxDailyLoss > 0 {
		marketValue := Money(0)
		for key, position := range p.Positions {
			if price, ok := prices[key]; ok {
				value, mulErr := multiplyMoneyQuantity(price, position.Quantity)
				if mulErr != nil {
					return mulErr
				}
				marketValue, err = addMoney(marketValue, value)
				if err != nil {
					return err
				}
			}
		}
		equity, addErr := addMoney(p.Cash, marketValue)
		if addErr != nil {
			return addErr
		}
		baseline := p.DailyStartingEquity
		if baseline <= 0 {
			baseline = p.StartingCash
		}
		loss, subErr := addMoney(baseline, -equity)
		if subErr != nil {
			return subErr
		}
		if loss > p.Risk.MaxDailyLoss {
			return errors.New("portfolio loss exceeds configured daily loss limit")
		}
	}
	return nil
}

// BeginSessionRiskBaseline resets the daily-loss reference to the portfolio's
// current marked equity. Call once before replaying each new exchange session.
func (p *Portfolio) BeginSessionRiskBaseline(prices map[string]Money) error {
	if p == nil {
		return errors.New("portfolio must not be nil")
	}
	marketValue := Money(0)
	for key, position := range p.Positions {
		price, ok := prices[key]
		if !ok {
			return fmt.Errorf("cannot reset daily risk baseline: missing mark for %s", position.Instrument.TradingSymbol)
		}
		value, err := multiplyMoneyQuantity(price, position.Quantity)
		if err != nil {
			return err
		}
		marketValue, err = addMoney(marketValue, value)
		if err != nil {
			return err
		}
	}
	equity, err := addMoney(p.Cash, marketValue)
	if err != nil {
		return err
	}
	if equity <= 0 {
		return errors.New("daily risk baseline equity must be positive")
	}
	p.DailyStartingEquity = equity
	return nil
}
