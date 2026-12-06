package quant_test

import (
	"fmt"
	"math"

	"github.com/HazelnutParadise/insyra"
	"github.com/HazelnutParadise/insyra/quant"
)

// A daily crypto rule: long after a green bar and short after a red one, with
// the stop at that bar's low (for a long) or high (for a short), a 10% take
// profit, and a perpetual's funding of three settlements a day.
func ExampleBacktestBars() {
	open := []float64{100, 103, 101, 99, 104, 112, 108}
	high := []float64{104, 105, 102, 105, 115, 113, 110}
	low := []float64{99, 100, 97, 98, 103, 107, 101}
	close := []float64{103, 101, 99, 104, 112, 108, 102}

	signal := make([]any, len(open))
	stops := make([]any, len(open))
	funding := make([]any, len(open))
	for t := range open {
		switch {
		case close[t] > open[t]:
			signal[t], stops[t] = 1.0, low[t]
		case close[t] < open[t]:
			signal[t], stops[t] = -1.0, high[t]
		default:
			signal[t], stops[t] = 0.0, math.NaN()
		}
		funding[t] = 3 * 0.0001
	}
	list := func(v []float64) *insyra.DataList {
		cells := make([]any, len(v))
		for i, x := range v {
			cells[i] = x
		}
		return insyra.NewDataList(cells...)
	}

	res, err := quant.BacktestBars(insyra.NewDataList(signal...),
		list(open), list(high), list(low), list(close),
		quant.BacktestBarsOptions{
			BacktestOptions: quant.BacktestOptions{
				BuyCost: 0.0005, SellCost: 0.0005,
				FundingRates: insyra.NewDataList(funding...),
			},
			StopPrices: insyra.NewDataList(stops...),
			TakeProfit: 0.10,
		})
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, tr := range res.TradeLog {
		fmt.Printf("rows %d-%d %+.0f %.2f -> %.2f %v %+.4f\n",
			tr.EntryRow, tr.ExitRow, tr.Position, tr.EntryPrice, tr.ExitPrice, tr.Exit, tr.Return)
	}
	// Output:
	// rows 0-1 +1 103.00 -> 101.00 ExitSignal -0.0207
	// rows 1-3 -1 101.00 -> 102.00 ExitStopLoss -0.0103
	// rows 3-4 +1 104.00 -> 114.40 ExitTakeProfit +0.0987
	// rows 4-5 +1 112.00 -> 108.00 ExitSignal -0.0370
	// rows 5-6 -1 108.00 -> 102.00 ExitEndOfData +0.0554
}
