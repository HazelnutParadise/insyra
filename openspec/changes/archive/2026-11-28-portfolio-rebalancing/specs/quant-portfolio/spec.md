## ADDED Requirements

### Requirement: Maximum utility with transaction costs
`MaximumUtility` SHALL maximise `μ'w − RiskAversion·w'Σw − Σ TransactionCostRate_i·|w_i − CurrentWeights_i|`, with `CurrentWeights` nil meaning 0. It SHALL require a positive `RiskAversion`; every other objective SHALL refuse a nonzero `RiskAversion` or cost.

#### Scenario: Closed form without binding bounds
- **WHEN** three assets with wide bounds and no cost are solved with `RiskAversion` 2
- **THEN** the weights equal `Σ⁻¹(μ − γ1)/(2λ)` with γ making them sum to 1, within 1e-8

#### Scenario: A cost larger than any gain
- **WHEN** every `TransactionCostRate` is 1
- **THEN** `Turnover` and `TransactionCost` are at most 1e-8

### Requirement: Turnover and exposure limits
`MaxTurnover` SHALL cap `Σ|w − w0|`, `NetExposure` SHALL set `Σw` (1 when nil), and `MaxGrossExposure`, `MaxLongExposure` and `MaxShortExposure` SHALL cap `Σ|w|`, the long weights and the magnitude of the short weights. A limit the bounds and budget already rule out SHALL be an error before solving.

#### Scenario: Agreement with a grid search
- **WHEN** a three-asset problem with any of these limits is solved
- **THEN** every limit holds and the objective is no worse than the best point of a 0.0025 grid

#### Scenario: A dollar-neutral budget without shorts
- **WHEN** `NetExposure` is 0 and `MinWeight` is nil
- **THEN** the call returns an error naming `MinWeight`

#### Scenario: A turnover of zero
- **WHEN** `MaxTurnover` is 0 and `CurrentWeights` meet every constraint
- **THEN** the weights are `CurrentWeights`

### Requirement: Linear equalities
`Equalities` SHALL add `Coefficients·w = Value` for each row. A row the others imply SHALL be dropped and rows that contradict each other SHALL be an error.

#### Scenario: Industries that cover every asset in a dollar-neutral book
- **WHEN** two industry rows cover all four assets and `NetExposure` is 0
- **THEN** each industry's weights sum to 0 within 1e-9

#### Scenario: Contradicting equalities
- **WHEN** the industry rows sum to 0 but `NetExposure` is 0.2
- **THEN** the call returns an error that the equalities contradict each other

### Requirement: The rebalancing result fields
`PortfolioResult` SHALL report `Turnover`, `TransactionCost`, `GrossExposure`, `LongExposure` and `ShortExposure`, and `SharpeRatio` SHALL be `(ExpectedReturn − NetExposure·RiskFreeRate)/Volatility`.

#### Scenario: Sharpe at half the capital
- **WHEN** `NetExposure` is 0.5
- **THEN** `SharpeRatio` subtracts `0.5·RiskFreeRate`

### Requirement: Fields that change nothing keep the old weights
A configuration whose rebalancing fields do not change the problem (`NetExposure` 1, `CurrentWeights` with no cost or limit, an all-zero cost) SHALL give the same weights and iterations as without them.

#### Scenario: CurrentWeights alone
- **WHEN** a target-return problem is solved with and without `CurrentWeights`, `NetExposure` 1 and a zero cost
- **THEN** the weights are equal bit for bit and `Turnover` is `Σ|w − w0|`

### Requirement: The interior-point solver agrees with an independent solver
Problems that use the rebalancing fields SHALL be solved by an interior-point method whose utility agrees with cvxpy's Clarabel within 1e-8, and two runs on the same input SHALL give identical results.

#### Scenario: Every constraint at once
- **WHEN** 30 random problems with a cost, turnover, budget, every exposure cap and a factor equality are compared with cvxpy (opt-in)
- **THEN** every utility agrees within 1e-8
