## 1. Implementation

- [x] 1.1 Interior-point QP solver with the reduced Newton system (`quant/portfolio_interior.go`)
- [x] 1.2 Validation, layout and dispatch of the rebalancing fields (`quant/portfolio_rebalance.go`, `quant/portfolio.go`)
- [x] 1.3 `MaximumUtility` and its `String()` name

## 2. Verification

- [x] 2.1 Fields that change nothing keep the old weights bit for bit
- [x] 2.2 Closed form for `MaximumUtility`, agreement with the projected gradient, grid search over three assets for every limit
- [x] 2.3 Opt-in cvxpy comparison with every constraint at once (largest utility difference 1.3e-11 over 30 problems)
- [x] 2.4 Error cases, repeatability, 500 assets with every limit

## 3. Documentation

- [x] 3.1 `Docs/quant.md`
- [x] 3.2 `CHANGELOG.md` and `CHANGELOG_TW.md`
