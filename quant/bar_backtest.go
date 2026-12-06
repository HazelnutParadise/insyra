package quant

import (
	"errors"
	"fmt"
	"math"

	"github.com/HazelnutParadise/insyra"
)

// BothHitRule decides which level a bar reached first when its high and low
// reach both the stop and the target of a held position. OHLC bars do not
// record the order, so each rule is an assumption.
type BothHitRule int

const (
	// BothHitStopFirst exits at the stop, the worse of the two. It is what
	// vectorbt and backtesting.py assume, and the default.
	BothHitStopFirst BothHitRule = iota
	// BothHitTargetFirst exits at the target, the better of the two. Use it
	// with BothHitStopFirst to bound the answer.
	BothHitTargetFirst
	// BothHitNearerFirst follows TradingView's broker emulator: the price goes
	// from the open to the high first when the high is nearer the open than
	// the low, and to the low first otherwise, a tie included.
	BothHitNearerFirst
)

// ExitReason says why a trade ended.
type ExitReason int

const (
	// ExitEndOfData means the trade was still open after the last row; it is
	// valued at the last close, with no exit cost.
	ExitEndOfData ExitReason = iota
	// ExitSignal means the signal changed sign or went to 0, and the trade was
	// closed at that row's close.
	ExitSignal
	// ExitStopLoss means the stop was reached, at the open or inside the bar.
	ExitStopLoss
	// ExitTakeProfit means the target was reached, at the open or inside the
	// bar.
	ExitTakeProfit
)

// BacktestBarsOptions are the optional settings of BacktestBars.
type BacktestBarsOptions struct {
	// BacktestOptions holds the cash returns, costs, borrow fee, initial
	// position and funding rates, with the meanings they have in
	// BacktestSignal.
	BacktestOptions
	// StopLoss and TakeProfit are fractions of the average cost of the units
	// the trade holds, its entry price until it changes size; 0 means none. A long is stopped at entry*(1-StopLoss) and takes profit at
	// entry*(1+TakeProfit); a short is stopped at entry*(1+StopLoss) and takes
	// profit at entry*(1-TakeProfit). StopLoss is from 0 up to, not including,
	// 1; TakeProfit is finite and at least 0, and may be 1 or more.
	StopLoss, TakeProfit float64
	// StopPrices and TargetPrices give one price level per row. The level of
	// row t is decided at its close and active during row t+1. NaN means no
	// level for that row. A level already at or beyond the close it was set at
	// fills at the next open. When a fraction and a price level are both set,
	// the nearer one is used.
	StopPrices, TargetPrices insyra.IDataList
	// FixLevelsAtEntry reads StopPrices and TargetPrices once, at the row
	// whose close entered the trade, and keeps them for the whole trade (a
	// fixed stop). When false they are read again every row (a moving or
	// trailing stop).
	FixLevelsAtEntry bool
	// BothHit decides a bar that reaches both the stop and the target.
	BothHit BothHitRule
	// WaitForNewSignal keeps the position at 0 after a stop or target exit
	// until the signal changes sign or goes to 0. A signal going from 1 to 0.5
	// is not a new signal.
	WaitForNewSignal bool
}

// BacktestBarsResult is the result of BacktestBars. The embedded
// BacktestResult keeps the meanings it has in BacktestSignal: Positions[t] is
// the position held from the previous close, even on a row where a stop
// closed it.
type BacktestBarsResult struct {
	BacktestResult
	// TradeLog has one entry per trade, in order.
	TradeLog []Trade
}

// Trade is one run of consecutive rows held on the same side.
type Trade struct {
	// EntryRow is the row at whose close the trade was entered, -1 for a
	// trade held from InitialPosition. ExitRow is the row during which, or at
	// whose close, it ended. Rows count from 0.
	EntryRow, ExitRow int
	// EntryPrice is the average price paid for everything the trade bought:
	// its total size over the units that size bought at the close of each row
	// that added to it (the open of row 0 for a trade held from
	// InitialPosition). ExitPrice is the price the rest was closed at.
	EntryPrice, ExitPrice float64
	// Position is the size added over the trade with its sign: negative for a
	// short.
	Position float64
	// Exit is why the trade ended.
	Exit ExitReason
	// Return is the trade's profit, net of the trading costs, borrow fee and
	// funding it paid, divided by |Position|, what it paid for what it bought.
	Return float64
}

// BacktestBars backtests a position signal on OHLC bars, with stop-losses and
// take-profits that exit inside a bar. signal[t] is the position, from -1 to
// 1, decided at the close of row t and entered at that close; InitialPosition
// is held from the open of row 0.
//
// With no stop or target reached it returns what BacktestSignal returns for
// asset returns close[0]/open[0]-1 on row 0 and close[t]/close[t-1]-1 after,
// bit for bit.
//
// For each held row the open is checked first: an open at or beyond a level,
// or a level set at or beyond the previous close, fills at the open. Then the
// high and low: a level they reach fills at the level, with BothHit deciding
// a bar that reaches both. A row that exits returns
// position*(exit/previousClose-1) plus its cash return once, as a flat
// portfolio would, less the cost of the change at its start, the exit cost
// (SellCost for a long, BuyCost for a short), the borrow fee and the funding
// on the position held at the open. The position from that close is signal[t]
// unless WaitForNewSignal holds it at 0, and its cost is charged on the next
// row, as in BacktestSignal.
func BacktestBars(signal, open, high, low, close insyra.IDataList, opts ...BacktestBarsOptions) (*BacktestBarsResult, error) {
	if len(opts) > 1 {
		return nil, errors.New("BacktestBars accepts at most one BacktestBarsOptions")
	}
	var o BacktestBarsOptions
	if len(opts) == 1 {
		o = opts[0]
	}
	if err := checkBacktestOptions(o.BacktestOptions); err != nil {
		return nil, err
	}
	if math.IsNaN(o.StopLoss) || o.StopLoss < 0 || o.StopLoss >= 1 {
		return nil, errors.New("StopLoss must be a fraction from 0 up to, not including, 1")
	}
	if math.IsNaN(o.TakeProfit) || math.IsInf(o.TakeProfit, 0) || o.TakeProfit < 0 {
		return nil, errors.New("TakeProfit must be a finite fraction of at least 0")
	}
	if o.BothHit < BothHitStopFirst || o.BothHit > BothHitNearerFirst {
		return nil, fmt.Errorf("unknown BothHit %v", o.BothHit)
	}
	sig, err := numericSeries(signal, "signal")
	if err != nil {
		return nil, err
	}
	if err := checkPositions(sig); err != nil {
		return nil, err
	}
	bars, err := readBars(open, high, low, close)
	if err != nil {
		return nil, err
	}
	n := len(bars.close)
	if len(sig) != n {
		return nil, fmt.Errorf("signal has %d rows and close has %d", len(sig), n)
	}
	cash, funding, err := backtestSeries(o.BacktestOptions, n, "close")
	if err != nil {
		return nil, err
	}
	stopPrices, err := readLevels(o.StopPrices, "StopPrices", n)
	if err != nil {
		return nil, err
	}
	targetPrices, err := readLevels(o.TargetPrices, "TargetPrices", n)
	if err != nil {
		return nil, err
	}

	r := barRun{o: o, bars: bars, stopPrices: stopPrices, targetPrices: targetPrices}
	net, pos, turn := make([]any, n), make([]any, n), make([]any, n)
	res := &BacktestBarsResult{}
	next, previous := o.InitialPosition, o.InitialPosition
	if n > 0 && next != 0 {
		r.open(-1, next, bars.open[0])
	}
	waitSign := 0.0
	for t := 0; t < n; t++ {
		held := next
		change := held - previous
		cost := tradeCost(change, o.BacktestOptions)
		borrow := borrowCost(held, o.BorrowFee)
		prev := bars.open[0]
		if t > 0 {
			prev = bars.close[t-1]
		}
		if held != 0 {
			r.trade.fees += borrow
			if funding != nil {
				r.trade.fees += held * funding[t]
			}
		}
		exitPrice, reason, exited := r.exit(t, held, prev)
		if exited {
			exitCost := tradeCost(-held, o.BacktestOptions)
			ret := held*(exitPrice/prev-1) + cash[t] - cost - exitCost - borrow
			if funding != nil {
				ret -= held * funding[t]
			}
			net[t] = ret
			turn[t] = math.Abs(change) + math.Abs(held)
			res.Trades++
			r.trade.fees += exitCost
			res.TradeLog = append(res.TradeLog, r.close(t, exitPrice, reason))
			previous = 0
			if o.WaitForNewSignal {
				waitSign = sign(held)
			}
		} else {
			net[t] = heldRowReturn(held, bars.asset[t], cash[t], cost, borrow, funding, t)
			turn[t] = math.Abs(change)
			if change != 0 {
				res.Trades++
			}
			previous = held
		}
		pos[t] = held
		if t == n-1 {
			break
		}
		// The position from this close.
		desired := sig[t]
		if waitSign != 0 {
			if sign(desired) == waitSign {
				desired = 0
			} else {
				waitSign = 0
			}
		}
		res.TradeLog = r.move(t, previous, desired, res.TradeLog)
		next = desired
	}
	if r.trade.active {
		res.TradeLog = append(res.TradeLog, r.close(n-1, bars.close[n-1], ExitEndOfData))
	}
	res.NetReturns = insyra.NewDataList(net...)
	res.Positions = insyra.NewDataList(pos...)
	res.Turnover = insyra.NewDataList(turn...)
	return res, nil
}

// ohlc holds the bars and the asset return of each row.
type ohlc struct {
	open, high, low, close, asset []float64
}

// readBars reads and checks the four price lists and computes the asset
// returns BacktestSignal would be given.
func readBars(open, high, low, close insyra.IDataList) (ohlc, error) {
	var b ohlc
	var err error
	for _, l := range []struct {
		list  insyra.IDataList
		label string
		dst   *[]float64
	}{{open, "open", &b.open}, {high, "high", &b.high}, {low, "low", &b.low}, {close, "close", &b.close}} {
		if *l.dst, err = numericSeries(l.list, l.label); err != nil {
			return b, err
		}
	}
	n := len(b.close)
	for _, l := range []struct {
		label string
		v     []float64
	}{{"open", b.open}, {"high", b.high}, {"low", b.low}} {
		if len(l.v) != n {
			return b, fmt.Errorf("%s has %d rows and close has %d", l.label, len(l.v), n)
		}
	}
	b.asset = make([]float64, n)
	for t := 0; t < n; t++ {
		for _, p := range []struct {
			label string
			v     float64
		}{{"open", b.open[t]}, {"high", b.high[t]}, {"low", b.low[t]}, {"close", b.close[t]}} {
			if p.v <= 0 {
				return b, fmt.Errorf("%s holds %v at row index %d; a price must be above 0", p.label, p.v, t)
			}
		}
		if b.high[t] < b.open[t] || b.high[t] < b.close[t] {
			return b, fmt.Errorf("high %v at row index %d is below the open %v or the close %v", b.high[t], t, b.open[t], b.close[t])
		}
		if b.low[t] > b.open[t] || b.low[t] > b.close[t] {
			return b, fmt.Errorf("low %v at row index %d is above the open %v or the close %v", b.low[t], t, b.open[t], b.close[t])
		}
		if t == 0 {
			b.asset[t] = b.close[0]/b.open[0] - 1
		} else {
			b.asset[t] = b.close[t]/b.close[t-1] - 1
		}
	}
	return b, nil
}

// readLevels reads StopPrices or TargetPrices: nil gives nil, and NaN is kept
// as "no level".
func readLevels(list insyra.IDataList, label string, n int) ([]float64, error) {
	if list == nil {
		return nil, nil
	}
	v, err := numericSeriesAllowNaN(list, label)
	if err != nil {
		return nil, err
	}
	if len(v) != n {
		return nil, fmt.Errorf("%s has %d rows and close has %d", label, len(v), n)
	}
	for i, x := range v {
		if x <= 0 {
			return nil, fmt.Errorf("%s holds %v at row index %d; a price level must be above 0, or NaN for none", label, x, i)
		}
	}
	return v, nil
}

// openTrade is the trade being held.
type openTrade struct {
	active      bool
	sign        float64 // 1 for a long, -1 for a short
	entryRow    int
	size        float64 // the size held now
	added       float64 // the size added over the trade
	unitsAdded  float64 // the units bought over the trade, each size over its price
	units       float64 // the units held now
	cost        float64 // what the units held now cost, as a share of the portfolio
	realized    float64 // profit from reductions, as a share of the portfolio
	fees        float64 // costs, borrow fee and funding paid
	fixedStop   float64 // StopPrices at entry, NaN for none
	fixedTarget float64 // TargetPrices at entry, NaN for none
}

// averageCost is the average price of the units held now; fraction stops
// and targets are taken from it.
func (tr *openTrade) averageCost() float64 { return tr.cost / tr.units }

// add buys size at price.
func (tr *openTrade) add(size, price float64) {
	tr.added += size
	tr.unitsAdded += size / price
	tr.units += size / price
	tr.cost += size
	tr.size += size
}

// barRun is the state BacktestBars carries from row to row.
type barRun struct {
	o                        BacktestBarsOptions
	bars                     ohlc
	stopPrices, targetPrices []float64
	trade                    openTrade
}

// levelAt returns list[row], or NaN when there is no list or no such row.
func levelAt(list []float64, row int) float64 {
	if list == nil || row < 0 {
		return math.NaN()
	}
	return list[row]
}

// open starts a trade of signed size at price, entered at the close of row.
func (r *barRun) open(row int, size, price float64) {
	r.trade = openTrade{
		active: true, sign: sign(size), entryRow: row,
		fixedStop: levelAt(r.stopPrices, row), fixedTarget: levelAt(r.targetPrices, row),
	}
	r.trade.add(math.Abs(size), price)
}

// close ends the trade at price on row and returns its log entry.
func (r *barRun) close(row int, price float64, reason ExitReason) Trade {
	tr := &r.trade
	tr.realized += tr.sign * (tr.units*price - tr.cost)
	out := Trade{
		EntryRow: tr.entryRow, ExitRow: row, EntryPrice: tr.added / tr.unitsAdded, ExitPrice: price,
		Position: tr.sign * tr.added, Exit: reason, Return: (tr.realized - tr.fees) / tr.added,
	}
	r.trade = openTrade{}
	return out
}

// move takes the position from current to desired at the close of row t,
// logging a trade the move ends. The move's cost is charged on row t+1 and
// belongs to the trades it closes and opens.
func (r *barRun) move(t int, current, desired float64, log []Trade) []Trade {
	if current == desired {
		return log
	}
	price := r.bars.close[t]
	if current != 0 && (desired == 0 || sign(desired) != sign(current)) {
		r.trade.fees += tradeCost(-current, r.o.BacktestOptions)
		log = append(log, r.close(t, price, ExitSignal))
		current = 0
	}
	if desired == 0 {
		return log
	}
	if current == 0 {
		r.open(t, desired, price)
		r.trade.fees += tradeCost(desired, r.o.BacktestOptions)
		return log
	}
	tr := &r.trade
	tr.fees += tradeCost(desired-current, r.o.BacktestOptions)
	if d := math.Abs(desired) - math.Abs(current); d > 0 {
		tr.add(d, price)
	} else {
		// Sell the same share of the units and of their cost.
		f := -d / tr.size
		tr.realized += tr.sign * f * (tr.units*price - tr.cost)
		tr.units -= f * tr.units
		tr.cost -= f * tr.cost
		tr.size = math.Abs(desired)
	}
	return log
}

// exit says whether the position held during row t, after a previous close
// of prev, is stopped or reaches its target, and at what price.
func (r *barRun) exit(t int, held, prev float64) (float64, ExitReason, bool) {
	if held == 0 || !r.trade.active {
		return 0, 0, false
	}
	o, tr := r.o, &r.trade
	s := tr.sign
	entry := tr.averageCost()
	stop, target := math.NaN(), math.NaN()
	if o.StopLoss > 0 {
		stop = entry * (1 - s*o.StopLoss)
	}
	if o.TakeProfit > 0 {
		target = entry * (1 + s*o.TakeProfit)
	}
	priceStop, priceTarget := tr.fixedStop, tr.fixedTarget
	if !o.FixLevelsAtEntry {
		priceStop, priceTarget = levelAt(r.stopPrices, t-1), levelAt(r.targetPrices, t-1)
	}
	// The nearer stop is the higher one for a long and the lower for a short;
	// the nearer target is the lower one for a long and the higher for a short.
	stop = nearer(stop, priceStop, s)
	target = nearer(target, priceTarget, -s)
	if math.IsNaN(stop) && math.IsNaN(target) {
		return 0, 0, false
	}
	op, hi, lo := r.bars.open[t], r.bars.high[t], r.bars.low[t]
	// beyond(a, b, d) is a at or beyond b in direction d.
	beyond := func(a, b, d float64) bool { return !math.IsNaN(b) && (a-b)*d >= 0 }
	// The open: a level the open is at or beyond, or one set at or beyond
	// the previous close.
	stopAtOpen := beyond(-op, -stop, s) || beyond(-prev, -stop, s)
	targetAtOpen := beyond(op, target, s) || beyond(prev, target, s)
	if stopAtOpen && targetAtOpen {
		if o.BothHit == BothHitTargetFirst {
			return op, ExitTakeProfit, true
		}
		return op, ExitStopLoss, true
	}
	if stopAtOpen {
		return op, ExitStopLoss, true
	}
	if targetAtOpen {
		return op, ExitTakeProfit, true
	}
	// Inside the bar: the low reaches a long's stop and a short's target, the
	// high a long's target and a short's stop.
	adverse, favourable := lo, hi
	if s < 0 {
		adverse, favourable = hi, lo
	}
	stopHit := beyond(-adverse, -stop, s)
	targetHit := beyond(favourable, target, s)
	switch {
	case stopHit && targetHit:
		stopFirst := true
		switch o.BothHit {
		case BothHitTargetFirst:
			stopFirst = false
		case BothHitNearerFirst:
			highFirst := hi-op < op-lo
			// A long's target is on the high side, a short's on the low side.
			stopFirst = highFirst == (s < 0)
		}
		if stopFirst {
			return stop, ExitStopLoss, true
		}
		return target, ExitTakeProfit, true
	case stopHit:
		return stop, ExitStopLoss, true
	case targetHit:
		return target, ExitTakeProfit, true
	}
	return 0, 0, false
}

// nearer returns whichever of a and b is larger when d is 1 and smaller when
// d is -1, ignoring a NaN.
func nearer(a, b, d float64) float64 {
	if math.IsNaN(a) {
		return b
	}
	if math.IsNaN(b) || (a-b)*d >= 0 {
		return a
	}
	return b
}

// sign returns 1, -1 or 0.
func sign(x float64) float64 {
	switch {
	case x > 0:
		return 1
	case x < 0:
		return -1
	}
	return 0
}
