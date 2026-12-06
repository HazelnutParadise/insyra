# quant-bar-backtest Specification

## Purpose
Backtests a position signal on OHLC bars so that stop-losses and take-profits can exit inside a bar, with each fill price and each both-hit assumption stated, and a trade log a user can check by hand.

## Requirements

### Requirement: Without stops a bar backtest is a signal backtest
`quant.BacktestBars` SHALL return the same NetReturns, Positions, Turnover and Trades as `BacktestSignal` given asset returns of close[0]/open[0]-1 on row 0 and close[t]/close[t-1]-1 on row t, bit for bit, whenever no stop or target is reached.

#### Scenario: No stop or target set
- **WHEN** BacktestBars runs with only BacktestOptions set
- **THEN** every row of NetReturns equals BacktestSignal's with `==`

### Requirement: A gap through a level fills at the open
`quant.BacktestBars` SHALL exit a held position at the open of a row when the open is at or beyond its stop or target, or when that level was already at or beyond the previous close when it was set.

#### Scenario: A long stop gapped through
- **WHEN** a long entered at a close of 100 has StopLoss 0.05 and the next bar opens at 90
- **THEN** it exits at 90 with ExitStopLoss and the row returns 90/100 - 1 before costs

### Requirement: A level reached inside a bar fills at the level
`quant.BacktestBars` SHALL exit a held long at its stop when the low reaches it and at its target when the high reaches it, and a held short at its stop when the high reaches it and at its target when the low reaches it.

#### Scenario: A long stop touched inside the bar
- **WHEN** a long entered at 100 has StopLoss 0.05 and the next bar opens at 99 with a low of 94
- **THEN** it exits at 95 with ExitStopLoss

### Requirement: BothHit decides a bar that reaches both levels
When a bar reaches both the stop and the target of a held position and neither was hit at the open, `quant.BacktestBars` SHALL exit at the stop for BothHitStopFirst, at the target for BothHitTargetFirst, and for BothHitNearerFirst at whichever level the price reaches first when it goes to the high first if the high is nearer the open than the low, and to the low first otherwise.

#### Scenario: Each rule on one bar
- **WHEN** a long entered at 100 with StopLoss 0.05 and TakeProfit 0.05 meets a bar of open 100, high 106, low 94
- **THEN** BothHitStopFirst exits at 95, BothHitTargetFirst at 105, and BothHitNearerFirst at 95 because the high and the low are equally far from the open

### Requirement: The nearer of a fraction and a price level triggers
When both a fraction and a price level are set, `quant.BacktestBars` SHALL use the stop nearer the price (the higher for a long, the lower for a short) and the target nearer the price.

#### Scenario: A price stop above the fraction stop
- **WHEN** a long entered at 100 has StopLoss 0.10 and a stop price of 97, and the next bar's low is 96
- **THEN** it exits at 97

### Requirement: Price levels are re-read each row unless fixed at entry
`quant.BacktestBars` SHALL use StopPrices[t-1] and TargetPrices[t-1] during row t, and with FixLevelsAtEntry SHALL keep the values read at the trade's entry row for the whole trade. A NaN level SHALL mean no level.

#### Scenario: A trailing stop
- **WHEN** a long is held for two rows and StopPrices rises from 95 to 98 at the close of the first
- **THEN** a low of 97 in the second row exits at 98, and with FixLevelsAtEntry it does not exit

### Requirement: An exit row earns the move to the exit price
On a row where a held position h exits at price x after a previous close p, `quant.BacktestBars` SHALL return h·(x/p−1) plus that row's cash return once, less the entry change cost, the exit cost (SellCost for a long, BuyCost for a short), the borrow fee and the funding on h. It SHALL count the exit in Turnover and Trades of that row and report Positions as h.

#### Scenario: A short stopped
- **WHEN** a short of 1 entered at 100 is stopped at 105 with BuyCost 0.001
- **THEN** the row returns -0.05 - 0.001, Turnover is 1 and the position is -1

### Requirement: The position after an exit follows the signal at that close
After an exit on row t, `quant.BacktestBars` SHALL take signal[t] as the position from close t, charged on row t+1, so a stop can reverse. With WaitForNewSignal it SHALL stay flat while the signal keeps the sign of the exited position.

#### Scenario: Waiting for a new signal
- **WHEN** a long is stopped and the signal goes 1, 0.5, 0, 1 from the exit row on
- **THEN** the position stays 0 until the close of the 0, and the long is taken again at the close of the next 1

### Requirement: Every trade is logged
`quant.BacktestBars` SHALL return one Trade per run of same-sign held rows, with its entry and exit rows and prices, its signed size, its ExitReason, and its return net of the costs, borrow fee and funding it paid, divided by its size.

#### Scenario: A stopped trade
- **WHEN** a long of 1 entered at the close of row 0 at 100 is stopped at 95 on row 1 with no costs
- **THEN** TradeLog holds one trade with EntryRow 0, ExitRow 1, EntryPrice 100, ExitPrice 95, Exit ExitStopLoss and Return -0.05

### Requirement: Unusable bars and options are refused
`quant.BacktestBars` SHALL return an error naming the row index for a price at or below 0, a high below the open or close, a low above the open or close, a NaN outside StopPrices and TargetPrices, and a level at or below 0. It SHALL return an error for lists of different lengths, StopLoss outside [0, 1), a TakeProfit that is negative or not finite, an unknown BothHit and more than one options value.

#### Scenario: A high below the close
- **WHEN** row 3 has close 101 and high 100
- **THEN** an error names row index 3
