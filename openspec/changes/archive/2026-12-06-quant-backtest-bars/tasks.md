# Tasks

- [x] `BacktestOptions.FundingRates`, charged by `BacktestSignal` as position times rate; nil keeps the old bits.
- [x] `quant.BacktestBars`, `BacktestBarsOptions`, `BacktestBarsResult`, `Trade`, `BothHitRule`, `ExitReason` in `quant/bar_backtest.go`; `String()` for both enums in `quant/enum_names.go`.
- [x] Tests: bit equality with `BacktestSignal`; hand-computed gap, intrabar, each `BothHit` rule, `WaitForNewSignal`, fixed and moving levels, short directions, funding signs, exit-row return and turnover; validation errors.
- [x] Bias test on a driftless random walk with 1,440 steps per bar (stop only; stop and target bounded by the true order), and a 24-step version that shows the bias.
- [x] `Docs/quant.md`: a `BacktestBars` section with a runnable example and the limits of OHLC backtests, and `FundingRates` under `BacktestSignal`.
- [x] Entries under `## Unreleased` in both CHANGELOGs.
- [x] `openspec validate quant-backtest-bars --strict` passes.
