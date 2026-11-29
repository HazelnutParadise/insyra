# quant-portfolio Specification

## Purpose
`quant` 的均值變異數投組最適化：在權重和為 1 與逐資產上下界（預設 long-only）下求最小變異數、目標報酬或最大 Sharpe，另有效率前緣掃描與自備動差的入口；純 Go 加速投影梯度求解，正確性以閉式解、格點窮舉與 opt-in 的 cvxpy 對照釘住，未收斂以旗標回報。
## Requirements
### Requirement: Mean-variance optimisation under sum-to-one and box constraints

`OptimizePortfolio(returns insyra.IDataTable, cfg PortfolioConfig) (*PortfolioResult, error)` SHALL choose weights that satisfy `Σw = 1` and `MinWeight[i] ≤ w[i] ≤ MaxWeight[i]`（未給時為 `[0, 1]`）。`MinimumVariance` SHALL 最小化 `wᵀΣw`；`TargetReturn` SHALL 在 `μᵀw = TargetReturn` 下最小化 `wᵀΣw`；`MaximumSharpe` SHALL 最大化 `(μᵀw − RiskFreeRate) / sqrt(wᵀΣw)`。

#### Scenario: Interior minimum variance matches the closed form

- **WHEN** 三資產、Σ 正定、閉式解 `Σ⁻¹1 / 1ᵀΣ⁻¹1` 每個分量都在 (0, 1) 內，以 `MinimumVariance` 呼叫
- **THEN** `Weights` 與閉式解逐一相差不超過 1e-8，`Converged == true`

#### Scenario: Interior target return matches the closed form

- **WHEN** 同上資料、目標報酬使閉式解在內部，以 `TargetReturn` 呼叫
- **THEN** `Weights` 與拉格朗日閉式解相差不超過 1e-8，`ExpectedReturn` 等於目標（1e-10）

#### Scenario: Long-only case matches exhaustive grid search

- **WHEN** 三資產、閉式解含負權重，以預設 `[0, 1]` 界呼叫 `MinimumVariance`
- **THEN** `Variance` 不大於步長 1e-3 的 simplex 格點窮舉最小值，且 `Weights` 全在 `[0, 1]`、和為 1（1e-12）

#### Scenario: Box bounds are respected

- **WHEN** `MaxWeight = [0.5, 0.5, 0.5]`、`MinWeight = [0.1, 0, 0]`
- **THEN** 每個權重在界內（1e-12），和為 1

#### Scenario: Maximum Sharpe is no worse than any frontier point

- **WHEN** 以 `MaximumSharpe` 求解，並以 `EfficientFrontier` 取 50 點
- **THEN** 結果的 `SharpeRatio` 不小於 50 點中的最大值減 1e-6

### Requirement: The portfolio types

`quant` SHALL 提供 `PortfolioObjective`（`MinimumVariance`、`TargetReturn`、`MaximumSharpe`、`MaximumUtility`）、`PortfolioConfig`（前述欄位加上再平衡欄位）、`LinearConstraint{Coefficients []float64; Value float64}`、`PortfolioResult`（權重、資產名、報酬、變異數、波動、Sharpe、換手與曝險、`Iterations`、`Converged`）與方法 `Weight(name string) (float64, bool)`。`SharpeRatio` 欄位 SHALL 為每期值。

#### Scenario: Weight lookup by name

- **WHEN** 欄名為 `A, B, C`
- **THEN** `Weight("B")` 回傳第二個權重與 `true`；`Weight("Z")` 回傳 `0, false`

### Requirement: The moments and the convergence settings

`OptimizePortfolio` SHALL 以各欄平均為期望報酬、樣本共變異數（n−1）為 Σ；`OptimizePortfolioMoments(mean []float64, cov [][]float64, names []string, cfg PortfolioConfig) (*PortfolioResult, error)` SHALL 直接使用給定的均值與共變異數。`Tolerance` 預設 1e-10、`MaxIterations` 預設投影梯度 10000、內點法 200；未收斂 SHALL 回傳 `Converged: false` 與當時最佳解，不回錯，除非另一次只含限制的求解確認沒有任何組合滿足所有限制。

#### Scenario: Moments entry point agrees with the table entry point

- **WHEN** 以同一組報酬先算均值與共變異數再呼叫 `OptimizePortfolioMoments`
- **THEN** 權重與 `OptimizePortfolio` 相同（1e-12）

### Requirement: Efficient frontier sweep

`quant` SHALL 提供 `EfficientFrontier(returns insyra.IDataTable, points int, cfg PortfolioConfig) ([]PortfolioResult, error)`：在最小變異數組合的報酬與界內可達最大報酬之間等距取 `points` 個目標報酬，各以 `TargetReturn` 求解，依 `ExpectedReturn` 遞增回傳。`points < 2` SHALL 回錯。

#### Scenario: Frontier is monotone

- **WHEN** 取 20 點
- **THEN** `ExpectedReturn` 嚴格遞增，`Variance` 非遞減

#### Scenario: Endpoints

- **WHEN** 取 20 點
- **THEN** 第一點的 `Variance` 等於 `MinimumVariance` 解的 `Variance`（1e-8），最後一點的 `ExpectedReturn` 等於界內可達最大報酬（1e-8）

### Requirement: Input validation and refusal

`OptimizePortfolio` SHALL 在下列情況回錯：nil 或少於 2 欄；觀察數少於欄數加 1；任一格子不可讀、NaN、Inf（錯誤含欄名與列號）；`MinWeight`／`MaxWeight` 長度不符或 `lo > hi`；`Σlo > 1` 或 `Σhi < 1`（不可行）；`TargetReturn` 超出界內可達範圍；未知 `Objective`。`OptimizePortfolioMoments` SHALL 另外拒絕維度不一致、非對稱或非半正定的 `cov`。

#### Scenario: Infeasible bounds

- **WHEN** `MaxWeight = [0.3, 0.3, 0.3]`
- **THEN** 回傳提及 `Σhi < 1` 或 infeasible 的錯誤

#### Scenario: Unattainable target return

- **WHEN** `TargetReturn` 高於界內最大可達報酬
- **THEN** 回傳指出可達範圍的錯誤

#### Scenario: Unreadable cell names the column

- **WHEN** 欄 `B` 第 4 列為 `"n/a"`
- **THEN** 錯誤含 `B` 與 `row 4`

#### Scenario: Non-PSD covariance is refused

- **WHEN** `cov = [[1, 2], [2, 1]]`
- **THEN** `OptimizePortfolioMoments` 回傳指出 covariance 非半正定的錯誤

### Requirement: Cross-language agreement is available on demand

在 `INSYRA_RUN_CVXPY=1` 時，測試 SHALL 以 crosslang venv 的 Python 執行 `cvxpy`，對隨機的 long-only 與 box-bounded 問題比較目標值；未設定時 SHALL Skip。目標值差異 SHALL 在 1e-6 內。

#### Scenario: Gated by default

- **WHEN** 未設定環境變數
- **THEN** 該測試 Skip，`go test ./quant/...` 不需要 Python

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

### Requirement: MaximumSharpe and the frontier refuse what they cannot use
`MaximumSharpe` SHALL refuse `MaxTurnover`, a `NetExposure` other than 1, the exposure limits and `Equalities` with an error, and `EfficientFrontier` SHALL refuse a nonzero `RiskAversion` or cost. A non-finite `TargetReturn` or `RiskFreeRate` SHALL be an error on every path.

#### Scenario: Sharpe with a turnover limit
- **WHEN** `MaximumSharpe` is called with `MaxTurnover` set
- **THEN** the call returns an error saying MaximumSharpe does not support it

#### Scenario: A NaN target
- **WHEN** `TargetReturn` is NaN
- **THEN** the call returns an error, with or without rebalancing fields
