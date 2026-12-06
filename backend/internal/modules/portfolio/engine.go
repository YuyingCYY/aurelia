package portfolio

import (
	"errors"
	"fmt"

	"github.com/shopspring/decimal"
)

var (
	ErrInsufficientShares = errors.New("insufficient shares held for SELL transaction")
	ErrInvalidAction      = errors.New("invalid stock action")
	ErrNotFound           = errors.New("resource not found")
	ErrInvalidInput       = errors.New("invalid input")
)

// TradeEvent is a single chronological stock transaction input to the cost engine.
type TradeEvent struct {
	Action      string
	Shares      decimal.Decimal
	Price       decimal.Decimal
	Fee         decimal.Decimal
	Tax         decimal.Decimal
	TotalAmount decimal.Decimal
}

// PositionSnapshot is the deterministic output of replaying all TradeEvents for one symbol.
type PositionSnapshot struct {
	HeldShares      decimal.Decimal
	AvgCost         decimal.Decimal
	CostBasis       decimal.Decimal
	RealizedPnL     decimal.Decimal
	TotalDividends  decimal.Decimal
	MarketValue     *decimal.Decimal
	UnrealizedPnL   *decimal.Decimal
	ReturnPercent   *decimal.Decimal
}

// ReplayWeightedAverageCost replays chronological stock transactions using the
// Weighted Average Cost method (zero floating-point errors).
//   - BUY: adds shares & (shares*price + fee + tax) to cost basis.
//   - SELL: validates heldShares >= shares (prevents oversell); removes avgCost*shares;
//     when selling 100% of position, resets costBasis and avgCost cleanly to 0 so
//     subsequent re-entry starts fresh.
//   - STOCK_DIVIDEND: adds shares without increasing costBasis (dilutes avgCost).
//   - DIVIDEND: accumulates cash dividends without changing heldShares or costBasis.
//   - SPLIT: multiplies heldShares by split ratio (Shares), keeping costBasis intact.
func ReplayWeightedAverageCost(events []TradeEvent, latestClose *decimal.Decimal) (*PositionSnapshot, error) {
	held := decimal.Zero
	costBasis := decimal.Zero
	avgCost := decimal.Zero
	realizedPnL := decimal.Zero
	totalDividends := decimal.Zero

	for i, ev := range events {
		switch ev.Action {
		case "BUY":
			if !ev.Shares.IsPositive() || ev.Price.IsNegative() {
				return nil, fmt.Errorf("%w: BUY requires shares > 0 and price >= 0", ErrInvalidInput)
			}
			buyCost := ev.Shares.Mul(ev.Price).Add(ev.Fee).Add(ev.Tax)
			held = held.Add(ev.Shares)
			costBasis = costBasis.Add(buyCost)
			avgCost = costBasis.Div(held)

		case "SELL":
			if !ev.Shares.IsPositive() || ev.Price.IsNegative() {
				return nil, fmt.Errorf("%w: SELL requires shares > 0 and price >= 0", ErrInvalidInput)
			}
			if ev.Shares.GreaterThan(held) {
				return nil, fmt.Errorf("%w at trade #%d: trying to sell %s while holding %s",
					ErrInsufficientShares, i+1, ev.Shares.String(), held.String())
			}
			netProceeds := ev.Shares.Mul(ev.Price).Sub(ev.Fee).Sub(ev.Tax)
			var costRemoved decimal.Decimal
			if ev.Shares.Equal(held) {
				// Full exit: clear costBasis and avgCost cleanly to prevent residual rounding dust
				costRemoved = costBasis
				held = decimal.Zero
				costBasis = decimal.Zero
				avgCost = decimal.Zero
			} else {
				costRemoved = avgCost.Mul(ev.Shares)
				held = held.Sub(ev.Shares)
				costBasis = costBasis.Sub(costRemoved)
				avgCost = costBasis.Div(held)
			}
			realizedPnL = realizedPnL.Add(netProceeds.Sub(costRemoved))

		case "STOCK_DIVIDEND":
			if !ev.Shares.IsPositive() {
				return nil, fmt.Errorf("%w: STOCK_DIVIDEND requires shares > 0", ErrInvalidInput)
			}
			held = held.Add(ev.Shares)
			if held.IsPositive() {
				avgCost = costBasis.Div(held)
			}

		case "DIVIDEND":
			amt := ev.TotalAmount
			if amt.IsZero() && ev.Shares.IsPositive() && ev.Price.IsPositive() {
				amt = ev.Shares.Mul(ev.Price).Sub(ev.Fee).Sub(ev.Tax)
			}
			totalDividends = totalDividends.Add(amt)

		case "SPLIT":
			if !ev.Shares.IsPositive() {
				return nil, fmt.Errorf("%w: SPLIT ratio (shares) must be > 0", ErrInvalidInput)
			}
			held = held.Mul(ev.Shares)
			if held.IsPositive() {
				avgCost = costBasis.Div(held)
			}

		default:
			return nil, fmt.Errorf("%w: %s", ErrInvalidAction, ev.Action)
		}
	}

	snap := &PositionSnapshot{
		HeldShares:     held.Round(6),
		AvgCost:        avgCost.Round(4),
		CostBasis:      costBasis.Round(4),
		RealizedPnL:    realizedPnL.Round(4),
		TotalDividends: totalDividends.Round(4),
	}

	if latestClose != nil && held.IsPositive() {
		mv := held.Mul(*latestClose).Round(4)
		unrealized := mv.Sub(snap.CostBasis).Round(4)
		snap.MarketValue = &mv
		snap.UnrealizedPnL = &unrealized
		if snap.CostBasis.IsPositive() {
			ret := unrealized.Div(snap.CostBasis).Mul(decimal.NewFromInt(100)).Round(2)
			snap.ReturnPercent = &ret
		}
	}

	return snap, nil
}
