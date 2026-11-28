## Why

`OptimizePortfolio` could not plan a rebalance (#708). It had no notion of the holdings a strategy already owns, so it proposed trades whose expected gain was smaller than their cost; it could not cap turnover; and every solution summed to 1, so a dollar-neutral, leverage-capped or industry-neutral book could not be expressed. A monthly Taiwanese stock strategy, where the round trip costs about 0.685%, had to be optimised in ad-hoc scripts.

## What Changes

- New objective `MaximumUtility`: maximise `μ'w − RiskAversion·w'Σw − Σ TransactionCostRate_i·|w_i − w0_i|`.
- New `PortfolioConfig` fields: `RiskAversion`, `CurrentWeights`, `TransactionCostRate`, `MaxTurnover`, `NetExposure`, `MaxGrossExposure`, `MaxLongExposure`, `MaxShortExposure`, `Equalities []LinearConstraint`. Gross exposure is only capped, never fixed, because `Σ|w| = c` is not convex (cvxportfolio's `LeverageLimit`, skfolio's `max_long`/`max_short`).
- New `PortfolioResult` fields: `Turnover`, `TransactionCost`, `GrossExposure`, `LongExposure`, `ShortExposure`; `SharpeRatio` subtracts `NetExposure·RiskFreeRate`, which is unchanged for a fully invested portfolio.
- Problems that use the new fields are solved by a primal-dual interior-point method (Mehrotra's predictor-corrector, Nocedal and Wright 2006 §16.6) whose Newton system is reduced to one row per asset. Problems that do not keep the projected gradient and give the same weights as before.
- `MaximumSharpe` refuses the new constraints for now; a cost is accepted only by `MaximumUtility`.

## Impact

- `quant/portfolio.go`, new `quant/portfolio_interior.go` and `quant/portfolio_rebalance.go`, `quant/enum_names.go`, tests, `Docs/quant.md`, both changelogs.
- No existing result changes. The CLI's `quant portfolio` command does not expose the new fields yet.
