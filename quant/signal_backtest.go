package quant

import (
	"errors"
	"fmt"
	"math"

	"github.com/HazelnutParadise/insyra"
)

// BacktestOptions are the optional settings of BacktestSignal.
type BacktestOptions struct {
	// CashReturns is the per-period return on the part of the portfolio not in
	// the asset. Nil means 0.
	CashReturns insyra.IDataList
	// BuyCost and SellCost are the costs of moving the position, as fractions of
	// the portfolio traded: moving from 0 to 1 costs BuyCost, from 1 to 0 costs
	// SellCost, and half a position costs half as much.
	BuyCost, SellCost float64
	// BorrowFee is the fee for borrowing the asset while it is sold short, per
	// row and as a fraction of the short position (the cash rate less the rebate
	// the lender pays on the proceeds). Zero means shorting is free. It is charged
	// on every row whose position is below 0.
	BorrowFee float64
	// InitialPosition is the position held before the first row, from -1 (fully
	// short) to 1 (fully long). The first row then pays to move from it to the
	// first effective position.
	InitialPosition float64
	// FundingRates is a holding cost per row, such as a perpetual futures
	// funding rate: positive means longs pay and shorts receive, and a row is
	// charged position * rate. A row that spans several funding settlements
	// takes their sum. Nil means 0. It may be combined with BorrowFee. For a
	// perpetual, CashReturns should normally be nil: the cash leg models a spot
	// short whose proceeds earn interest, which a perpetual does not have.
	FundingRates insyra.IDataList
}

// BacktestResult is the result of BacktestSignal. All lists have one value per
// row of the input.
type BacktestResult struct {
	// NetReturns is the portfolio return after costs.
	NetReturns *insyra.DataList
	// Positions is the share of the portfolio in the asset during each row;
	// negative means short.
	Positions *insyra.DataList
	// Turnover is how much of the portfolio was traded at the start of each row,
	// the absolute change in position.
	Turnover *insyra.DataList
	// Trades is the number of rows on which the position changed.
	Trades int
}

// BacktestSignal turns a position signal into a net return series. signal[t] is
// the position, from -1 (fully short) to 1 (fully long), decided from the close of row t; it takes effect
// one row later, so the position during row t is signal[t-1] and the row-t asset
// return is never earned by a signal that saw it. Row 0 is held at
// InitialPosition.
//
// The return of row t is position * assetReturn + (1 - position) * cashReturn,
// less BorrowFee times the short position, less position * FundingRates[t],
// and less BuyCost times the position added and SellCost times the position
// removed at the start of that row. For a
// short (position -1) this is -assetReturn + 2 * cashReturn: the capital and the
// proceeds of the sale, held as collateral, both earn the cash return. Use total
// returns, so that a dividend the short owes is already in assetReturn. Going from
// +1 to -1 removes 2 and so pays twice SellCost. The portfolio is taken to be rebalanced to the
// target position every row, so drift between rows is ignored.
func BacktestSignal(signal, assetReturns insyra.IDataList, opts ...BacktestOptions) (*BacktestResult, error) {
	if len(opts) > 1 {
		return nil, errors.New("BacktestSignal accepts at most one BacktestOptions")
	}
	var o BacktestOptions
	if len(opts) == 1 {
		o = opts[0]
	}
	if err := checkBacktestOptions(o); err != nil {
		return nil, err
	}
	sig, err := numericSeries(signal, "signal")
	if err != nil {
		return nil, err
	}
	if err := checkPositions(sig); err != nil {
		return nil, err
	}
	asset, err := numericSeries(assetReturns, "assetReturns")
	if err != nil {
		return nil, err
	}
	if len(sig) != len(asset) {
		return nil, fmt.Errorf("signal has %d rows and assetReturns has %d", len(sig), len(asset))
	}
	cash, funding, err := backtestSeries(o, len(asset), "assetReturns")
	if err != nil {
		return nil, err
	}

	net, pos, turn := make([]any, len(sig)), make([]any, len(sig)), make([]any, len(sig))
	res := &BacktestResult{}
	previous := o.InitialPosition
	for t := range sig {
		held := o.InitialPosition
		if t > 0 {
			held = sig[t-1]
		}
		change := held - previous
		cost := tradeCost(change, o)
		if change != 0 {
			res.Trades++
		}
		borrow := borrowCost(held, o.BorrowFee)
		net[t] = heldRowReturn(held, asset[t], cash[t], cost, borrow, funding, t)
		pos[t] = held
		turn[t] = math.Abs(change)
		previous = held
	}
	res.NetReturns = insyra.NewDataList(net...)
	res.Positions = insyra.NewDataList(pos...)
	res.Turnover = insyra.NewDataList(turn...)
	return res, nil
}

// checkBacktestOptions refuses costs and an initial position BacktestSignal
// and BacktestBars cannot use.
func checkBacktestOptions(o BacktestOptions) error {
	for _, c := range []struct {
		name  string
		value float64
	}{{"BuyCost", o.BuyCost}, {"SellCost", o.SellCost}, {"BorrowFee", o.BorrowFee}} {
		if math.IsNaN(c.value) || c.value < 0 || c.value >= 1 {
			return fmt.Errorf("%s must be a fraction from 0 up to, not including, 1", c.name)
		}
	}
	if math.IsNaN(o.InitialPosition) || o.InitialPosition < -1 || o.InitialPosition > 1 {
		return errors.New("InitialPosition must be from -1 to 1")
	}
	return nil
}

// checkPositions refuses a signal value outside [-1, 1].
func checkPositions(sig []float64) error {
	for i, s := range sig {
		if s < -1 || s > 1 {
			return fmt.Errorf("signal holds %v at row index %d; a position must be from -1 to 1", s, i)
		}
	}
	return nil
}

// backtestSeries reads CashReturns (zeros when nil) and FundingRates (nil when
// nil), each of n rows; ref names the list they are measured against.
func backtestSeries(o BacktestOptions, n int, ref string) (cash, funding []float64, err error) {
	cash = make([]float64, n)
	if o.CashReturns != nil {
		if cash, err = numericSeries(o.CashReturns, "CashReturns"); err != nil {
			return nil, nil, err
		}
		if len(cash) != n {
			return nil, nil, fmt.Errorf("CashReturns has %d rows and %s has %d", len(cash), ref, n)
		}
	}
	if o.FundingRates != nil {
		if funding, err = numericSeries(o.FundingRates, "FundingRates"); err != nil {
			return nil, nil, err
		}
		if len(funding) != n {
			return nil, nil, fmt.Errorf("FundingRates has %d rows and %s has %d", len(funding), ref, n)
		}
	}
	return cash, funding, nil
}

// tradeCost is what moving the position by change costs: BuyCost per unit
// added, SellCost per unit removed.
func tradeCost(change float64, o BacktestOptions) float64 {
	if change > 0 {
		return change * o.BuyCost
	}
	return -change * o.SellCost
}

// borrowCost is the borrow fee of a row held at position held.
func borrowCost(held, fee float64) float64 {
	if held < 0 {
		return -held * fee
	}
	return 0
}

// heldRowReturn is the return of a row held at one position throughout. It is
// shared by BacktestSignal and BacktestBars so the two give the same bits.
// Funding is subtracted only when it is set, so a backtest without it returns
// what it did before FundingRates existed.
func heldRowReturn(held, asset, cash, cost, borrow float64, funding []float64, t int) float64 {
	r := held*asset + (1-held)*cash - cost - borrow
	if funding != nil {
		r -= held * funding[t]
	}
	return r
}
