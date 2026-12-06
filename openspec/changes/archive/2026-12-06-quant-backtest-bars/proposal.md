# Proposal: quant-backtest-bars

## Why

`quant.BacktestSignal` takes one return per row and changes the position only at a close, so a rule that leaves the market inside a bar cannot be tested with it: a stop-loss that fills at its level (or at the open after a gap), a take-profit, a bar that touches both, and a new position taken at the same close after a stop. Perpetual futures also charge a funding rate that changes every settlement and has opposite signs for longs and shorts, which the fixed `BorrowFee` cannot express. Issue [#762](https://github.com/HazelnutParadise/insyra/issues/762) came from a crypto rule (long on a green day, short on a red one, stop at the bar's low or high, take profit at 10%) that had to be simulated in Python for these two reasons.

## What Changes

- New `quant.BacktestBars(signal, open, high, low, close, opts ...BacktestBarsOptions)`: the same position model as `BacktestSignal`, computed from OHLC bars, with stops and targets that exit inside a bar.
  - Stops and targets as a fraction of the entry price (`StopLoss`, `TakeProfit`), as one price level per row (`StopPrices`, `TargetPrices`, re-read every row or fixed at entry with `FixLevelsAtEntry`), or both, the nearer one triggering first.
  - A gap through a level fills at the open; a touch inside the bar fills at the level.
  - `BothHit` (`BothHitStopFirst`, `BothHitTargetFirst`, `BothHitNearerFirst`) decides a bar that reaches both.
  - `WaitForNewSignal` keeps the position flat after a stop or target until the signal changes sign or goes to 0.
  - The result embeds `BacktestResult` and adds `TradeLog []Trade`, one entry per trade with its entry and exit rows and prices, size, `ExitReason` and return.
- New field `BacktestOptions.FundingRates`: one rate per row, positive meaning longs pay and shorts receive, charged as position times rate. `BacktestSignal` and `BacktestBars` both use it.
- `BothHitRule` and `ExitReason` print their names.

## Capabilities

### New Capabilities

- `quant-bar-backtest`: backtesting a position signal on OHLC bars with stops and targets inside the bar, and the trade log it returns.

### Modified Capabilities

- `quant-signal-backtest`: `BacktestSignal` charges a per-row funding rate.

## Impact

`quant/signal_backtest.go`, new `quant/bar_backtest.go`, `quant/enum_names.go`, their tests, `Docs/quant.md`, both CHANGELOGs. No change to an existing result: without `FundingRates`, `BacktestSignal` computes what it did before.

Out of scope: resolving a bar that reaches both levels with finer bars, a reversal inside a bar, entry at the next open, and CLI commands.

Blocked by: none.
