# Design: quant-backtest-bars

## Context

`BacktestSignal` holds `signal[t-1]` during row `t` and earns `position * assetReturn + (1 - position) * cashReturn`, less trading costs and the borrow fee. The owner approved the API of this change on 2026-12-06 (issue #762); this document records how its rows are computed.

## Decisions

### The no-stop case is `BacktestSignal`, bit for bit

The asset return of row 0 is `close[0]/open[0] - 1` (InitialPosition is held from the open of row 0) and of row `t` is `close[t]/close[t-1] - 1`. A row without an exit is computed by the same helper `BacktestSignal` uses, so with no stop or target set, or with levels never reached, the two return identical bits. The test asserts `==` on every row.

### Order of checks inside a held row

For a long position (a short mirrors it):

1. **The open.** The stop is hit at the open when `open <= stop` or the level was already at or above the previous close when it was set; the target likewise with `open >= target` or a level at or below the previous close. Either fills at the open. This is vectorbt's `get_stop_price_nb` and backtesting.py's `min(open, stop)`.
2. **Inside the bar.** `low <= stop` fills at the stop, `high >= target` at the target. When both hold, `BothHit` decides: the stop (vectorbt and backtesting.py check the stop-loss first), the target (the optimistic bound), or TradingView's broker emulator rule, which takes the price to the extreme nearer the open first (to the high first when `high - open < open - low`, otherwise to the low first; TradingView does not state the tie, and a tie goes to the low).
3. **The close.** No exit.

When a fraction and a price level are both set, the nearer stop (the higher one for a long) and the nearer target (the lower one for a long) are used.

### Levels

A fraction level is taken from the average cost of the units the trade holds, which is its entry price until it changes size. A price level decided at close `t` is active during row `t+1`: without `FixLevelsAtEntry` row `t` reads `StopPrices[t-1]`; with it the level read at the entry row is kept for the whole trade. A trade held from `InitialPosition` has no entry row (`EntryRow` is -1), so it has no price level when the levels are fixed, and no level on row 0 when they are not. `NaN` means no level; a level at or below 0 is an error, since prices must be above 0.

### An exit row

For a held position `h`, previous close `p` and exit price `x`, the row returns `h * (x/p - 1) + cash - entryCost - exitCost - borrow - funding`. The exit time inside the bar is unknown, so the cash leg is that of a flat portfolio, `cash[t]` once: a long is not charged for the cash its capital did not earn before the exit, and a covered short gets no double collateral. The exit costs `SellCost` per unit for a long and `BuyCost` for a short; it is charged on row `t` and counted in `Turnover[t]` and `Trades`. Borrow and funding are charged on the position held at the open, for the whole row. The new position is decided at close `t` from `signal[t]` and charged on row `t+1`, as in `BacktestSignal`; that is the stop-and-reverse.

### WaitForNewSignal

After a stop or target exit of a position with sign `s`, the next position is 0 while the signal keeps sign `s`. The first signal of a different sign (0 or the opposite side) ends the wait and is taken as usual, so 1, 0.5 does not re-enter and 1, 0, 1 does.

### Trades

A trade is a run of consecutive held rows with the same sign. It ends on a stop or target, when the signal changes sign or goes to 0 (exit at that close, `ExitSignal`), or at the end of the data (`ExitEndOfData`, valued at the last close with no exit cost). `Position` is the signed sum of the sizes added. Sizes are shares of the portfolio, so a lot added at price P buys size/P units: `EntryPrice` is the total size over the total units bought, and fraction stops and targets are taken from the average cost of the units held. A reduction sells the same share of the units and of their cost at that close. `Return` is the trade's profit, net of the trading costs, borrow fee and funding it paid (a flip's cost split between the two trades), divided by `|Position|`, which is vectorbt's `Trades.returns` (profit over entry size times entry price) in a model where a position is a share of the portfolio. Cash returns are not part of a trade.

## Risks

- OHLC cannot say which level a bar reached first. `BothHit` bounds the answer; the bias test measures it on a driftless walk and records how many rows it decides. Finer bars are the real fix and are out of scope.
- A level set at the previous close leaves the gap check to the open: a fill at a level the price jumped past is the source of the bias the issue measured with coarse paths.
