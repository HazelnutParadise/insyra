package quant

import (
	"math"
	"strings"
	"testing"

	"github.com/HazelnutParadise/insyra"
)

// bar is one OHLC row in a test.
type bar struct{ o, h, l, c float64 }

// barLists splits bars into the four price lists.
func barLists(bs ...bar) (open, high, low, close *insyra.DataList) {
	var o, h, l, c []float64
	for _, b := range bs {
		o, h, l, c = append(o, b.o), append(h, b.h), append(l, b.l), append(c, b.c)
	}
	return prices(o...), prices(h...), prices(l...), prices(c...)
}

func runBars(t *testing.T, signal []float64, bs []bar, opts ...BacktestBarsOptions) *BacktestBarsResult {
	t.Helper()
	o, h, l, c := barLists(bs...)
	res, err := BacktestBars(prices(signal...), o, h, l, c, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func flat(p float64) bar { return bar{p, p, p, p} }

func wantTrade(t *testing.T, got Trade, want Trade) {
	t.Helper()
	if got.EntryRow != want.EntryRow || got.ExitRow != want.ExitRow || got.Exit != want.Exit ||
		math.Abs(got.EntryPrice-want.EntryPrice) > 1e-12 || math.Abs(got.ExitPrice-want.ExitPrice) > 1e-12 ||
		math.Abs(got.Position-want.Position) > 1e-12 || math.Abs(got.Return-want.Return) > 1e-12 {
		t.Errorf("trade: got %+v, want %+v", got, want)
	}
}

// With no stop or target reached, BacktestBars is BacktestSignal on the
// close-to-close returns, bit for bit, whatever costs, cash, borrow fee,
// funding and initial position are set.
func TestBacktestBarsWithoutStopsIsBacktestSignalBitForBit(t *testing.T) {
	rng := newTestRand(762)
	const n = 400
	var bs []bar
	sig, cash, fund, asset := make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
	levels := []float64{-1, -0.5, 0, 0.5, 1}
	p := 100.0
	for i := 0; i < n; i++ {
		o := p * math.Exp(0.003*rng.NormFloat64())
		c := o * math.Exp(0.02*rng.NormFloat64())
		h := math.Max(o, c) * (1 + 0.01*rng.Float64())
		l := math.Min(o, c) * (1 - 0.01*rng.Float64())
		bs = append(bs, bar{o, h, l, c})
		if i == 0 {
			asset[i] = c/o - 1
		} else {
			asset[i] = c/p - 1
		}
		p = c
		sig[i] = levels[rng.Intn(len(levels))]
		cash[i] = 0.0001 * rng.Float64()
		fund[i] = 0.0002 * rng.NormFloat64()
	}
	base := BacktestOptions{
		CashReturns: prices(cash...), BuyCost: 0.0015, SellCost: 0.0045, BorrowFee: 0.0002,
		InitialPosition: -0.5, FundingRates: prices(fund...),
	}
	want, err := BacktestSignal(prices(sig...), prices(asset...), base)
	if err != nil {
		t.Fatal(err)
	}
	for name, o := range map[string]BacktestBarsOptions{
		"no stops":        {BacktestOptions: base},
		"stops never hit": {BacktestOptions: base, StopLoss: 0.9, TakeProfit: 100},
		"no levels":       {BacktestOptions: base, StopPrices: prices(fill(n, math.NaN())...), TargetPrices: prices(fill(n, math.NaN())...)},
	} {
		got := runBars(t, sig, bs, o)
		for _, l := range []struct {
			name      string
			got, want *insyra.DataList
		}{{"net", got.NetReturns, want.NetReturns}, {"positions", got.Positions, want.Positions}, {"turnover", got.Turnover, want.Turnover}} {
			g, w := floats(t, l.got), floats(t, l.want)
			for i := range w {
				if g[i] != w[i] {
					t.Fatalf("%s: %s row index %d: got %v, want %v", name, l.name, i, g[i], w[i])
				}
			}
		}
		if got.Trades != want.Trades {
			t.Errorf("%s: trades %d, want %d", name, got.Trades, want.Trades)
		}
	}
}

func fill(n int, v float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = v
	}
	return out
}

// A long entered at the close of 100 with a 5% stop opens at 90 on the next
// bar: the stop is gapped through and fills at the open, not at 95. The signal
// is still 1 at that close, so the long is taken again at 91.
func TestBacktestBarsGapThroughStopFillsAtTheOpen(t *testing.T) {
	res := runBars(t, []float64{1, 1, 1}, []bar{flat(100), {90, 92, 88, 91}, {91, 92, 90, 92}},
		BacktestBarsOptions{StopLoss: 0.05})
	nearlyAll(t, "net", res.NetReturns, []float64{0, -0.10, 92.0/91 - 1})
	nearlyAll(t, "positions", res.Positions, []float64{0, 1, 1})
	nearlyAll(t, "turnover", res.Turnover, []float64{0, 2, 1})
	if res.Trades != 2 || len(res.TradeLog) != 2 {
		t.Fatalf("trades %d, log %+v", res.Trades, res.TradeLog)
	}
	wantTrade(t, res.TradeLog[0], Trade{EntryRow: 0, ExitRow: 1, EntryPrice: 100, ExitPrice: 90, Position: 1, Exit: ExitStopLoss, Return: -0.10})
	wantTrade(t, res.TradeLog[1], Trade{EntryRow: 1, ExitRow: 2, EntryPrice: 91, ExitPrice: 92, Position: 1, Exit: ExitEndOfData, Return: 92.0/91 - 1})
}

// A stop touched inside the bar fills at the stop. On that row the long pays
// for its entry (BuyCost) and its exit (SellCost), earns the cash return once,
// and both trades count in Turnover.
func TestBacktestBarsIntrabarStopFillsAtTheLevel(t *testing.T) {
	res := runBars(t, []float64{1, 0, 0}, []bar{flat(100), {99, 101, 94, 96}, flat(96)},
		BacktestBarsOptions{
			BacktestOptions: BacktestOptions{CashReturns: prices(0.001, 0.001, 0.001), BuyCost: 0.002, SellCost: 0.003},
			StopLoss:        0.05,
		})
	nearlyAll(t, "net", res.NetReturns, []float64{0.001, -0.05 + 0.001 - 0.002 - 0.003, 0.001})
	nearlyAll(t, "turnover", res.Turnover, []float64{0, 2, 0})
	nearlyAll(t, "positions", res.Positions, []float64{0, 1, 0})
	if res.Trades != 1 || len(res.TradeLog) != 1 {
		t.Fatalf("trades %d, log %+v", res.Trades, res.TradeLog)
	}
	wantTrade(t, res.TradeLog[0], Trade{EntryRow: 0, ExitRow: 1, EntryPrice: 100, ExitPrice: 95, Position: 1, Exit: ExitStopLoss, Return: -0.05 - 0.002 - 0.003})
}

// A bar that reaches both a long's stop (95) and its target (105).
func TestBacktestBarsBothHitRules(t *testing.T) {
	cases := []struct {
		name   string
		b      bar
		side   float64
		rule   BothHitRule
		price  float64
		reason ExitReason
	}{
		{"long stop first", bar{100, 106, 94, 100}, 1, BothHitStopFirst, 95, ExitStopLoss},
		{"long target first", bar{100, 106, 94, 100}, 1, BothHitTargetFirst, 105, ExitTakeProfit},
		// High and low equally far from the open: the low comes first.
		{"long nearer, tie", bar{100, 106, 94, 100}, 1, BothHitNearerFirst, 95, ExitStopLoss},
		{"long nearer, high first", bar{104, 105.5, 94, 100}, 1, BothHitNearerFirst, 105, ExitTakeProfit},
		{"long nearer, low first", bar{96, 106, 95, 100}, 1, BothHitNearerFirst, 95, ExitStopLoss},
		// A short's stop is 105 and its target 95.
		{"short stop first", bar{100, 106, 94, 100}, -1, BothHitStopFirst, 105, ExitStopLoss},
		{"short target first", bar{100, 106, 94, 100}, -1, BothHitTargetFirst, 95, ExitTakeProfit},
		{"short nearer, high first", bar{104, 105.5, 94, 100}, -1, BothHitNearerFirst, 105, ExitStopLoss},
		{"short nearer, low first", bar{96, 106, 95, 100}, -1, BothHitNearerFirst, 95, ExitTakeProfit},
	}
	for _, c := range cases {
		res := runBars(t, []float64{c.side, 0}, []bar{flat(100), c.b},
			BacktestBarsOptions{StopLoss: 0.05, TakeProfit: 0.05, BothHit: c.rule})
		if len(res.TradeLog) != 1 || res.TradeLog[0].ExitPrice != c.price || res.TradeLog[0].Exit != c.reason {
			t.Errorf("%s: got %+v, want exit at %v by %v", c.name, res.TradeLog, c.price, c.reason)
			continue
		}
		nearlyAll(t, c.name, res.NetReturns, []float64{0, c.side * (c.price/100 - 1)})
	}
}

// A short's stop is above the entry and its target below it.
func TestBacktestBarsShortStopAndTarget(t *testing.T) {
	// Held short from the open of row 0 at 100: the stop at 105 is touched.
	res := runBars(t, []float64{-1}, []bar{{100, 106, 99, 104}},
		BacktestBarsOptions{BacktestOptions: BacktestOptions{InitialPosition: -1, BuyCost: 0.001}, StopLoss: 0.05})
	nearlyAll(t, "net", res.NetReturns, []float64{-0.05 - 0.001})
	nearlyAll(t, "turnover", res.Turnover, []float64{1})
	nearlyAll(t, "positions", res.Positions, []float64{-1})
	wantTrade(t, res.TradeLog[0], Trade{EntryRow: -1, ExitRow: 0, EntryPrice: 100, ExitPrice: 105, Position: -1, Exit: ExitStopLoss, Return: -0.05 - 0.001})

	// Entered short at 100, the 10% target at 90 is touched by the low.
	res = runBars(t, []float64{-1, 0}, []bar{flat(100), {98, 99, 89, 92}}, BacktestBarsOptions{TakeProfit: 0.10})
	nearlyAll(t, "net", res.NetReturns, []float64{0, 0.10})
	wantTrade(t, res.TradeLog[0], Trade{EntryRow: 0, ExitRow: 1, EntryPrice: 100, ExitPrice: 90, Position: -1, Exit: ExitTakeProfit, Return: 0.10})

	// A short's target of 100% or more is a price of 0 or below, never reached.
	res = runBars(t, []float64{-1, 0}, []bar{flat(100), {98, 99, 1, 2}}, BacktestBarsOptions{TakeProfit: 1})
	if res.TradeLog[0].Exit == ExitTakeProfit {
		t.Errorf("TakeProfit 1 on a short: %+v", res.TradeLog[0])
	}
}

// After a stop the long is not taken again while the signal stays positive;
// 0.5 is not a new signal, and the 0 that follows is.
func TestBacktestBarsWaitForNewSignal(t *testing.T) {
	sig := []float64{1, 1, 0.5, 0, 1, 1}
	bs := []bar{flat(100), {99, 100, 90, 92}, flat(93), flat(94), flat(95), flat(96)}
	res := runBars(t, sig, bs, BacktestBarsOptions{StopLoss: 0.05, WaitForNewSignal: true})
	nearlyAll(t, "positions", res.Positions, []float64{0, 1, 0, 0, 0, 1})
	if len(res.TradeLog) != 2 || res.TradeLog[1].EntryRow != 4 {
		t.Errorf("trade log: %+v", res.TradeLog)
	}
	res = runBars(t, sig, bs, BacktestBarsOptions{StopLoss: 0.05})
	nearlyAll(t, "positions without waiting", res.Positions, []float64{0, 1, 1, 0.5, 0, 1})

	// A signal of the opposite side ends the wait at once: stop and reverse.
	res = runBars(t, []float64{1, -1, -1}, []bar{flat(100), {99, 100, 90, 92}, flat(93)},
		BacktestBarsOptions{StopLoss: 0.05, WaitForNewSignal: true})
	nearlyAll(t, "reverse", res.Positions, []float64{0, 1, -1})
}

// StopPrices is read again every row unless FixLevelsAtEntry keeps the level
// read at the entry.
func TestBacktestBarsFixedAndMovingLevels(t *testing.T) {
	bs := []bar{flat(100), {100, 101, 96, 100}, {100, 101, 97, 99}}
	stops := prices(95, 98, math.NaN())
	res := runBars(t, []float64{1, 1, 1}, bs, BacktestBarsOptions{StopPrices: stops})
	if len(res.TradeLog) != 1 || res.TradeLog[0].ExitRow != 2 || res.TradeLog[0].ExitPrice != 98 {
		t.Errorf("moving stop: %+v", res.TradeLog)
	}
	res = runBars(t, []float64{1, 1, 1}, bs, BacktestBarsOptions{StopPrices: stops, FixLevelsAtEntry: true})
	if len(res.TradeLog) != 1 || res.TradeLog[0].Exit != ExitEndOfData {
		t.Errorf("fixed stop: %+v", res.TradeLog)
	}
}

// The nearer of a fraction and a price level triggers, and a level set on the
// wrong side of the close fills at the next open.
func TestBacktestBarsLevelChoice(t *testing.T) {
	res := runBars(t, []float64{1, 0}, []bar{flat(100), {100, 101, 96, 99}},
		BacktestBarsOptions{StopLoss: 0.10, StopPrices: prices(97, math.NaN())})
	if res.TradeLog[0].ExitPrice != 97 {
		t.Errorf("nearer stop: %+v", res.TradeLog)
	}
	res = runBars(t, []float64{1, 0}, []bar{flat(100), {100, 112, 99, 111}},
		BacktestBarsOptions{TakeProfit: 0.05, TargetPrices: prices(110, math.NaN())})
	if res.TradeLog[0].ExitPrice != 105 || res.TradeLog[0].Exit != ExitTakeProfit {
		t.Errorf("nearer target: %+v", res.TradeLog)
	}
	res = runBars(t, []float64{1, 0}, []bar{flat(100), {102, 103, 101, 102}},
		BacktestBarsOptions{StopPrices: prices(101, math.NaN())})
	if res.TradeLog[0].ExitPrice != 102 || res.TradeLog[0].Exit != ExitStopLoss {
		t.Errorf("stop above the close: %+v", res.TradeLog)
	}
}

// Funding is position * rate: a long pays a positive rate and a short
// receives it, in both backtests, and it is charged on a row a stop exits.
func TestFundingRatesSign(t *testing.T) {
	fund := prices(0.0001, 0.0001, 0.0001)
	res, err := BacktestSignal(prices(1, -1, 0), prices(0, 0, 0), BacktestOptions{FundingRates: fund})
	if err != nil {
		t.Fatal(err)
	}
	nearlyAll(t, "signal", res.NetReturns, []float64{0, -0.0001, 0.0001})

	bres := runBars(t, []float64{1, -1, 0}, []bar{flat(100), flat(100), flat(100)},
		BacktestBarsOptions{BacktestOptions: BacktestOptions{FundingRates: fund}})
	nearlyAll(t, "bars", bres.NetReturns, []float64{0, -0.0001, 0.0001})
	wantTrade(t, bres.TradeLog[0], Trade{EntryRow: 0, ExitRow: 1, EntryPrice: 100, ExitPrice: 100, Position: 1, Exit: ExitSignal, Return: -0.0001})
	wantTrade(t, bres.TradeLog[1], Trade{EntryRow: 1, ExitRow: 2, EntryPrice: 100, ExitPrice: 100, Position: -1, Exit: ExitEndOfData, Return: 0.0001})

	bres = runBars(t, []float64{1, 0}, []bar{flat(100), {99, 100, 94, 96}},
		BacktestBarsOptions{BacktestOptions: BacktestOptions{FundingRates: prices(0.001, 0.001)}, StopLoss: 0.05})
	nearlyAll(t, "stopped row", bres.NetReturns, []float64{0, -0.05 - 0.001})
}

// A flip pays twice the sell cost on its row; the trade log splits it between
// the long it closes and the short it opens.
func TestBacktestBarsFlipCostIsSplitBetweenTrades(t *testing.T) {
	res := runBars(t, []float64{1, -1, -1}, []bar{flat(100), flat(100), flat(100)},
		BacktestBarsOptions{BacktestOptions: BacktestOptions{SellCost: 0.01}})
	nearlyAll(t, "net", res.NetReturns, []float64{0, 0, -0.02})
	if len(res.TradeLog) != 2 || math.Abs(res.TradeLog[0].Return+0.01) > 1e-12 || math.Abs(res.TradeLog[1].Return+0.01) > 1e-12 {
		t.Errorf("trade log: %+v", res.TradeLog)
	}
}

// A trade that grows is entered at the average price of the units it bought,
// and a trade held from InitialPosition starts at the open of row 0.
func TestBacktestBarsTradeEntryPrice(t *testing.T) {
	res := runBars(t, []float64{0.5, 1, 1, 0, 0}, []bar{flat(100), flat(110), flat(120), flat(90), flat(90)})
	if len(res.TradeLog) != 1 {
		t.Fatalf("trade log: %+v", res.TradeLog)
	}
	wantTrade(t, res.TradeLog[0], Trade{EntryRow: 0, ExitRow: 3, EntryPrice: 1 / (0.5/100 + 0.5/110), ExitPrice: 90, Position: 1, Exit: ExitSignal, Return: 90*(0.5/100+0.5/110) - 1})

	// Reduced from 1 to 0.5 at 110, then closed at 90: half gains 10%, half loses 10%.
	res = runBars(t, []float64{1, 0.5, 0, 0}, []bar{flat(100), flat(110), flat(90), flat(90)})
	wantTrade(t, res.TradeLog[0], Trade{EntryRow: 0, ExitRow: 2, EntryPrice: 100, ExitPrice: 90, Position: 1, Exit: ExitSignal, Return: 0})

	res = runBars(t, []float64{1}, []bar{{50, 52, 49, 51}}, BacktestBarsOptions{BacktestOptions: BacktestOptions{InitialPosition: 1}})
	wantTrade(t, res.TradeLog[0], Trade{EntryRow: -1, ExitRow: 0, EntryPrice: 50, ExitPrice: 51, Position: 1, Exit: ExitEndOfData, Return: 0.02})
}

func TestBacktestBarsRefusesBadInput(t *testing.T) {
	good := []bar{flat(100), flat(100)}
	sig := []float64{1, 1}
	try := func(signal []float64, bs []bar, opts ...BacktestBarsOptions) error {
		o, h, l, c := barLists(bs...)
		_, err := BacktestBars(prices(signal...), o, h, l, c, opts...)
		return err
	}
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"high below close", try(sig, []bar{flat(100), {100, 100, 99, 101}}), "row index 1"},
		{"low above open", try(sig, []bar{flat(100), {99, 101, 100, 100}}), "row index 1"},
		{"price zero", try(sig, []bar{flat(100), {0, 1, 0, 1}}), "row index 1"},
		{"NaN close", try(sig, []bar{flat(100), {100, 100, 100, math.NaN()}}), "row index 1"},
		{"signal range", try([]float64{1, 2}, good), "row index 1"},
		{"length", try([]float64{1}, good), "rows"},
		{"stop loss 1", try(sig, good, BacktestBarsOptions{StopLoss: 1}), "StopLoss"},
		{"negative stop loss", try(sig, good, BacktestBarsOptions{StopLoss: -0.1}), "StopLoss"},
		{"take profit inf", try(sig, good, BacktestBarsOptions{TakeProfit: math.Inf(1)}), "TakeProfit"},
		{"negative take profit", try(sig, good, BacktestBarsOptions{TakeProfit: -0.1}), "TakeProfit"},
		{"both hit", try(sig, good, BacktestBarsOptions{BothHit: BothHitRule(7)}), "BothHitRule(7)"},
		{"level zero", try(sig, good, BacktestBarsOptions{StopPrices: prices(0, 1)}), "row index 0"},
		{"level length", try(sig, good, BacktestBarsOptions{TargetPrices: prices(1)}), "TargetPrices"},
		{"funding length", try(sig, good, BacktestBarsOptions{BacktestOptions: BacktestOptions{FundingRates: prices(0)}}), "FundingRates"},
		{"funding NaN", try(sig, good, BacktestBarsOptions{BacktestOptions: BacktestOptions{FundingRates: prices(0, math.NaN())}}), "row index 1"},
		{"cost", try(sig, good, BacktestBarsOptions{BacktestOptions: BacktestOptions{BuyCost: 1}}), "BuyCost"},
		{"two options", try(sig, good, BacktestBarsOptions{}, BacktestBarsOptions{}), "at most one"},
	}
	for _, c := range cases {
		if c.err == nil || !strings.Contains(c.err.Error(), c.want) {
			t.Errorf("%s: error %v, want one containing %q", c.name, c.err, c.want)
		}
	}
	if _, err := BacktestSignal(prices(1), prices(0), BacktestOptions{FundingRates: prices(0, 0)}); err == nil {
		t.Error("BacktestSignal: FundingRates of the wrong length is accepted")
	}
}

// Sizes are shares of the portfolio, so a trade that adds at a new price
// buys fewer units there: its average cost weighs each lot by units, and its
// return is the profit over everything it paid for. Half at 100 and half at
// 120, closed at 120, makes 0.5*0.2 = 0.1 on a cost of 1.
func TestBacktestBarsTradeAveragesByUnits(t *testing.T) {
	res := runBars(t, []float64{0.5, 1, 1}, []bar{flat(100), flat(120), flat(120)})
	wantTrade(t, res.TradeLog[0], Trade{EntryRow: 0, ExitRow: 2, EntryPrice: 1 / (0.5/100 + 0.5/120), ExitPrice: 120, Position: 1, Exit: ExitEndOfData, Return: 0.1})

	// 1 at 100, half sold at 110 (+0.05), half bought back at 120, ended at
	// 120: the held half gains 0.1 and the new half nothing, 0.15 on a cost of 1.5.
	res = runBars(t, []float64{1, 0.5, 1, 1}, []bar{flat(100), flat(110), flat(120), flat(120)})
	wantTrade(t, res.TradeLog[0], Trade{EntryRow: 0, ExitRow: 3, EntryPrice: 1.5 / (1.0/100 + 0.5/120), ExitPrice: 120, Position: 1.5, Exit: ExitEndOfData, Return: 0.1})

	// A fraction stop after an add is taken from the average cost of what is
	// held, 1/(0.005+0.5/120) = 109.09, so a 5% stop sits at 103.64.
	res = runBars(t, []float64{0.5, 1, 1}, []bar{flat(100), flat(120), {120, 120, 103, 104}}, BacktestBarsOptions{StopLoss: 0.05})
	if got, want := res.TradeLog[0].ExitPrice, 0.95/(0.5/100+0.5/120); math.Abs(got-want) > 1e-9 {
		t.Errorf("stop after an add: exit at %v, want %v", got, want)
	}
}
