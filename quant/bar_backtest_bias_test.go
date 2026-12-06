package quant

import (
	"math"
	"testing"
)

// walk is a driftless random walk sampled steps times per bar, with the OHLC
// bars it produces and the path inside each bar.
type walk struct {
	bars  []bar
	paths [][]float64 // paths[t] holds the prices after each step of bar t
}

// driftlessWalk returns n bars of a multiplicative random walk whose expected
// next price is the current one, so no rule that decides from past prices can
// expect to earn anything. The daily volatility is dailyVol, spread over steps
// steps. Each bar opens at the previous close.
func driftlessWalk(seed int64, n, steps int, dailyVol float64) walk {
	rng := newTestRand(seed)
	sd := dailyVol / math.Sqrt(float64(steps))
	p := 100.0
	w := walk{bars: make([]bar, n), paths: make([][]float64, n)}
	for t := 0; t < n; t++ {
		b := bar{p, p, p, p}
		path := make([]float64, steps)
		for k := 0; k < steps; k++ {
			p *= math.Exp(sd*rng.NormFloat64() - sd*sd/2)
			path[k] = p
			b.h, b.l = math.Max(b.h, p), math.Min(b.l, p)
		}
		b.c = p
		w.bars[t], w.paths[t] = b, path
	}
	return w
}

// The issue's rule: long after a green bar, short after a red one, with the
// stop at that bar's low or high, moved every bar.
func greenRedRule(bs []bar) (signal, stops []float64) {
	signal, stops = make([]float64, len(bs)), make([]float64, len(bs))
	for t, b := range bs {
		switch {
		case b.c > b.o:
			signal[t], stops[t] = 1, b.l
		case b.c < b.o:
			signal[t], stops[t] = -1, b.h
		default:
			stops[t] = math.NaN()
		}
	}
	return signal, stops
}

func meanAndStandardError(v []float64) (mean, se float64) {
	for _, x := range v {
		mean += x
	}
	mean /= float64(len(v))
	var ss float64
	for _, x := range v {
		ss += (x - mean) * (x - mean)
	}
	return mean, math.Sqrt(ss / float64(len(v)-1) / float64(len(v)))
}

const (
	biasBars     = 20000
	biasDailyVol = 0.03
	biasSeed     = 762
)

// stopRun backtests greenRedRule on a driftless walk of steps steps per bar.
// fillBias is what filling each stop at its level instead of at the first
// price of the path at or past it added, averaged over all rows: the part of
// the mean that OHLC bars put there.
type stopRun struct {
	mean, se, fillBias float64
	stopped, trades    int
}

func runStopRule(t *testing.T, steps int) stopRun {
	t.Helper()
	w := driftlessWalk(biasSeed, biasBars, steps, biasDailyVol)
	signal, stops := greenRedRule(w.bars)
	res := runBars(t, signal, w.bars, BacktestBarsOptions{StopPrices: prices(stops...)})
	var r stopRun
	r.mean, r.se = meanAndStandardError(floats(t, res.NetReturns))
	r.trades = len(res.TradeLog)
	for _, tr := range res.TradeLog {
		if tr.Exit != ExitStopLoss {
			continue
		}
		r.stopped++
		side := math.Copysign(1, tr.Position)
		for _, p := range w.paths[tr.ExitRow] {
			if (p-tr.ExitPrice)*side <= 0 {
				r.fillBias += math.Abs(tr.Position) * side * (tr.ExitPrice - p) / w.bars[tr.ExitRow-1].c
				break
			}
		}
	}
	r.fillBias /= biasBars
	t.Logf("%d steps: mean row return %.5f%%, standard error %.5f%%, fill bias %.5f%%, %d of %d trades stopped",
		steps, 100*r.mean, 100*r.se, 100*r.fillBias, r.stopped, r.trades)
	if r.stopped < r.trades/10 {
		t.Errorf("only %d of %d trades were stopped; the test does not exercise the stop", r.stopped, r.trades)
	}
	// Whatever the bars, the rest of the mean is a fair game on a driftless
	// walk: it is within three standard errors of 0.
	if math.Abs(r.mean-r.fillBias) > 3*r.se {
		t.Errorf("mean %v less fill bias %v is more than three standard errors (%v) from 0", r.mean, r.fillBias, r.se)
	}
	return r
}

// On a driftless walk a stop that fills at its level earns nothing on
// average, as long as the bars come from a path fine enough that the level is
// where the price really crossed. With 1,440 steps per bar (one a minute on a
// daily bar) the mean row return is within three standard errors of 0, and
// filling at the level adds under 0.02% a row.
func TestBacktestBarsStopOnDriftlessWalkHasNoBias(t *testing.T) {
	r := runStopRule(t, 1440)
	if math.Abs(r.mean) > 3*r.se {
		t.Errorf("mean row return %v is more than three standard errors (%v) from 0", r.mean, r.se)
	}
	if r.fillBias > 0.0002 {
		t.Errorf("fill bias %v a row with 1,440 steps", r.fillBias)
	}
}

// With a target as well, a bar can reach both levels. The path says which
// came first: that answer lies between BothHitStopFirst and
// BothHitTargetFirst, and it earns nothing on average.
func TestBacktestBarsStopAndTargetBoundTheTrueOrder(t *testing.T) {
	w := driftlessWalk(biasSeed, biasBars, 1440, biasDailyVol)
	signal, stops := greenRedRule(w.bars)
	opts := BacktestBarsOptions{StopPrices: prices(stops...), TakeProfit: 0.02}
	opts.BothHit = BothHitStopFirst
	stopFirst := runBars(t, signal, w.bars, opts)
	opts.BothHit = BothHitTargetFirst
	targetFirst := runBars(t, signal, w.bars, opts)
	opts.BothHit = BothHitNearerFirst
	nearerFirst := runBars(t, signal, w.bars, opts)

	worst, best := floats(t, stopFirst.NetReturns), floats(t, targetFirst.NetReturns)
	truth := append([]float64(nil), worst...)
	if len(stopFirst.TradeLog) != len(targetFirst.TradeLog) {
		t.Fatalf("the rules gave %d and %d trades", len(stopFirst.TradeLog), len(targetFirst.TradeLog))
	}
	bothHit, nearerRight := 0, 0
	for i, s := range stopFirst.TradeLog {
		g := targetFirst.TradeLog[i]
		if s.Exit == g.Exit {
			continue
		}
		bothHit++
		row := s.ExitRow
		if targetFirstOnPath(w.paths[row], math.Copysign(1, s.Position), s.ExitPrice, g.ExitPrice) {
			truth[row] = best[row]
			if nearerFirst.TradeLog[i].Exit == ExitTakeProfit {
				nearerRight++
			}
		} else if nearerFirst.TradeLog[i].Exit == ExitStopLoss {
			nearerRight++
		}
	}
	sum := func(v []float64) (s float64) {
		for _, x := range v {
			s += x
		}
		return s
	}
	mean, se := meanAndStandardError(truth)
	t.Logf("%d of %d rows reached both levels; BothHitNearerFirst ordered %d of them as the path did", bothHit, biasBars, nearerRight)
	t.Logf("mean row return: stop first %.5f%%, path order %.5f%% (standard error %.5f%%), target first %.5f%%",
		100*sum(worst)/biasBars, 100*mean, 100*se, 100*sum(best)/biasBars)
	if bothHit == 0 {
		t.Fatal("no bar reached both levels; the test does not exercise BothHit")
	}
	if !(sum(worst) <= sum(truth) && sum(truth) <= sum(best)) {
		t.Errorf("the path order %v is not between stop first %v and target first %v", sum(truth), sum(worst), sum(best))
	}
	if math.Abs(mean) > 3*se {
		t.Errorf("mean row return in path order %v is more than three standard errors (%v) from 0", mean, se)
	}
}

// targetFirstOnPath says whether the path reaches target before stop, for a
// position of side 1 (long) or -1 (short).
func targetFirstOnPath(path []float64, side, stop, target float64) bool {
	for _, p := range path {
		if (p-stop)*side <= 0 {
			return false
		}
		if (p-target)*side >= 0 {
			return true
		}
	}
	panic("the path reaches neither level")
}

// With only 24 steps per bar the low of a bar is well above the lowest price
// a continuous path would reach, so a stop placed at the previous low fills at
// a price the path jumped past. The issue measured about +0.17% a day from
// this; the same rule here earns clearly more than 0, all of it from the
// fills. It is the reason to backtest stops on bars built from fine data.
func TestBacktestBarsCoarsePathShowsStopFillBias(t *testing.T) {
	r := runStopRule(t, 24)
	if r.mean < 3*r.se {
		t.Errorf("mean row return %v is not three standard errors (%v) above 0; the coarse-path bias did not show", r.mean, r.se)
	}
	if r.fillBias < 0.0008 {
		t.Errorf("fill bias %v a row with 24 steps", r.fillBias)
	}
}
