# [ quant ] Package

This document describes all public APIs in the `quant` package, designed for AI/automated applications to directly understand each function, type, parameter, and return value.

> The technical-analysis tools (moving averages, MACD, KD, RSI, volume and breadth indicators, the bias ratio, turning points, chart patterns, gaps and the shuffled-price control) are in the [`quant/ta`](./quant-ta.md) package, with what our own study found about them. The rest of this package is not technical analysis.

---

## Installation

```bash
go get github.com/HazelnutParadise/insyra/quant
```

---

## Overview

The `quant` package provides quantitative-finance tools for evaluating trading strategies and portfolios:

- **Performance metrics**: `SharpeRatio`, `MaxDrawdown`, `AnnualizedReturn` — headline risk/return numbers from a return series or equity curve
- **Risk metrics**: `ValueAtRisk`, `ConditionalValueAtRisk`, `SortinoRatio`, `CalmarRatio`, `InformationRatio`, `DrawdownSeries` — tail risk, downside performance, benchmark-relative performance, and per-period drawdowns
- **Market exposure**: `Beta`, `CAPM` — measure an asset's exposure and per-period alpha against a benchmark return series
- **Options**: `BlackScholes`, `ImpliedVolatility` — price European calls and puts, report five greeks, and recover volatility from a market price
- **Factor models**: `FactorModel` — attribute an asset's excess returns to named market, size, value, momentum, or other factor columns
- **Backtest-overfitting diagnostics**: `ProbabilisticSharpeRatio`, `ExpectedMaxSharpe`, `DeflatedSharpeRatio`, `PBO` — quantify how much of a backtest's edge is real versus selection bias from multiple testing (Bailey & López de Prado); `RealityCheck`, `SPATest` — bootstrap tests of whether the best of many strategies beats a benchmark (White, Hansen); `RomanoWolf` — which of them do, at a familywise level (Romano & Wolf)
- **Walk-forward validation**: `WalkForward` — slide train/test windows, pick parameters in-sample, evaluate out-of-sample, and stitch the out-of-sample track record together (Pardo)
- **Probabilistic forecasting**: `BlockBootstrap`, `PercentileBands` — resample a return series in blocks (moving block or stationary bootstrap) into thousands of simulated equity paths and take percentile bands for a fan chart, reproducible from a seed
- **Text tone**: `ToneCounts`, `DailyTone` — count positive and negative words from a lexicon (with negation, for English or Chinese) and add them up by trading day without looking ahead
- **Event studies and signal buckets**: `EventStudy`, `SignalBuckets`, `AbnormalReturns` — forward excess returns after events or by signal bucket, with a monthly Newey-West t-test; abnormal returns and CAR from before to after each event; and the bias indicators (`ta.Bias`, `ta.BiasZ`) that feed them
- **Signal backtest**: `BacktestSignal` — a position signal from -1 (short) to 1 (long) into a net return series with a one-row delay, cash returns, separate buy and sell costs, a borrow fee on shorts and per-row funding rates; `BacktestBars` — the same on OHLC bars, with stop-losses and take-profits that exit inside a bar and a log of every trade
- **Cross-sectional sorting**: `QuantileSort` — sort the stocks of every date into signal groups and report each group's mean return and the top-minus-bottom spread; `MomentumPortfolios` — Jegadeesh and Titman momentum portfolios with overlapping holding periods
- **Cross-sectional regression**: `FamaMacBeth` — regress every date's returns on several characteristics and test each coefficient's time average with a Newey-West t-test
- **Sharpe comparison**: `SharpeDifferenceTest` — Jobson-Korkie test with Memmel's correction for whether two return series have the same Sharpe ratio
- **Portfolio optimization**: `OptimizePortfolio`, `OptimizePortfolioMoments`, `EfficientFrontier` — mean-variance weights under per-asset bounds, for minimum variance, a target return, maximum Sharpe or mean-variance utility, plus the frontier between them; a rebalance can account for transaction costs and cap turnover, and the book can be dollar neutral, leverage capped or neutral to industries and factors

Unlike the [`finance`](./finance.md) package (which uses high-precision `decimal.Decimal` for TVM, NPV/IRR, and bond pricing), `quant` works with ordinary floating-point numbers — the industry convention for return/equity analytics, where statistical noise dwarfs floating-point error.

**Input convention.** Functions that take your *raw data series* accept `insyra.IDataList` (a return or equity column) or `insyra.IDataTable` (a strategy×period matrix), the same as the [`stats`](./stats.md) package. Values that are *not* raw data — scalar Sharpe/variance inputs, and the returns/equity that walk-forward and the bootstrap *compute* — stay as `float64`. Every exported function follows an **error-first** convention: invalid input returns an `error` rather than logging or panicking. Always handle `err` at the call site.

Every function that reads a `DataList` or `DataTable` refuses values it cannot read: a non-numeric cell, a `NaN`, or an `Inf` returns an error naming the series and the one-based row, and a `nil` series returns an error naming it. No cell is ever silently coerced to `0`. Clean a series with gaps before the call — `ClearNils` drops blanks (a `PctChange` column starts with one), or fill them explicitly.

> **Annualized vs per-period Sharpe.** `SharpeRatio` returns an *annualized* Sharpe (it multiplies by `√periodsPerYear`). The overfitting diagnostics (`ProbabilisticSharpeRatio`, `DeflatedSharpeRatio`, and the Sharpe ratios you feed to them) use the *per-period, non-annualized* Sharpe — i.e. `mean/stddev` with no annualization. Compute that with `SharpeRatio(returns, 0, 1)`. Mixing the two conventions silently corrupts DSR/PBO results.

---

## Performance Metrics

### SharpeRatio

```go
func SharpeRatio(returns insyra.IDataList, riskFreeRate, periodsPerYear float64) (float64, error)
```

Annualized Sharpe ratio of a periodic return series:

```text
Sharpe = mean(returns - riskFreeRate) / stddev(returns) · √periodsPerYear
```

**Parameters:**

- `returns`: per-period simple returns (e.g. daily returns as `0.012` for +1.2%)
- `riskFreeRate`: risk-free rate expressed in the **same period** as `returns` (pass `0` for an excess-return series or to ignore it)
- `periodsPerYear`: annualization factor — `252` for daily Taiwan-stock returns, `52` weekly, `12` monthly

The standard deviation is the **sample (n-1)** standard deviation, matching the common backtesting convention. Pass `periodsPerYear = 1` to obtain the per-period (non-annualized) Sharpe used by the overfitting diagnostics.

**Returns:** `(sharpe, err)` — `err` is non-nil for fewer than 2 returns, non-positive `periodsPerYear`, or a zero-volatility series (Sharpe undefined).

### MaxDrawdown

```go
func MaxDrawdown(equity insyra.IDataList) (float64, error)
```

Maximum drawdown of an equity (cumulative value / NAV) curve, returned as a **non-negative fraction**: `0.2` means the curve fell 20% below a prior running peak at its worst point. A monotonically non-decreasing curve returns `0`.

`equity` should be a positive value series; points where the running peak is non-positive are skipped (drawdown is undefined there).

**Returns:** `(drawdown, err)` — `err` is non-nil only for an empty `equity`.

### AnnualizedReturn

```go
func AnnualizedReturn(equity insyra.IDataList, days int) (float64, error)
```

Annualized (CAGR-style) return implied by an equity curve spanning `days` **calendar** days:

```text
(equity[last] / equity[0]) ^ (365 / days) - 1
```

Only the first and last points of `equity` matter; `days` is the calendar-day span the curve covers.

**Returns:** `(annualized, err)` — `err` is non-nil for fewer than 2 points, non-positive `days`, or a non-positive first/last value.

## Risk Metrics

### ValueAtRisk and ConditionalValueAtRisk

```go
type VaRMethod int

const (
    VaRHistorical VaRMethod = iota
    VaRParametric
)

func ValueAtRisk(returns insyra.IDataList, confidence float64, method VaRMethod) (float64, error)
func ConditionalValueAtRisk(returns insyra.IDataList, confidence float64, method VaRMethod) (float64, error)
```

Both functions report a loss fraction using a positive-loss convention. `confidence = 0.95` names the loss tail below the 5th percentile, and historical VaR is the negated 5th percentile:

```text
q = Q_(1-confidence)(returns)
VaR_historical = -q
CVaR_historical = -mean({r_i | r_i <= q})
```

`VaRHistorical` uses the empirical R type-7 quantile, matching `DataList.Percentile`. `VaRParametric` assumes normal returns and uses the sample mean and sample standard deviation:

```text
z = NormPPF(1-confidence)
VaR_parametric = -(mean + z·sd)
CVaR_parametric = -(mean - sd·φ(z)/(1-confidence))
```

`confidence` must be in `(0, 1)`. VaR and CVaR are not annualized; apply a caller-selected horizon model when appropriate because square-root-of-time scaling is not generally valid for tail risk.

### SortinoRatio

```go
func SortinoRatio(returns insyra.IDataList, minimumAcceptableReturn, periodsPerYear float64) (float64, error)
```

Returns the annualized downside-adjusted performance ratio. Downside deviation is the root mean square of `min(r - MAR, 0)` over **all** periods, including periods above the minimum acceptable return:

```text
Sortino = mean(r-MAR) / sqrt(mean(min(r-MAR, 0)^2)) · √periodsPerYear
```

### CalmarRatio

```go
func CalmarRatio(equity insyra.IDataList, days int) (float64, error)
```

Returns `AnnualizedReturn(equity, days) / MaxDrawdown(equity)`. A zero maximum drawdown is rejected because the ratio is undefined.

### InformationRatio

```go
func InformationRatio(returns, benchmark insyra.IDataList, periodsPerYear float64) (float64, error)
```

Returns the annualized mean active return divided by tracking error, where `active = returns - benchmark` and tracking error is the sample standard deviation of active returns. The series must be aligned and have equal length; zero tracking error is rejected.

### DrawdownSeries

```go
func DrawdownSeries(equity insyra.IDataList) (*insyra.DataList, error)
```

Returns one non-negative drawdown fraction per equity point, `1 - equity[t]/runningPeak[t]`. A non-positive running peak produces `nil` because drawdown is undefined there. The maximum non-nil value equals `MaxDrawdown(equity)`.

## Market Exposure (CAPM)

`Beta` and `CAPM` take two already aligned `insyra.IDataList` values of per-period returns. They do not align dates, convert prices to returns, or drop cells. Use `riskFreeRate = 0` for a raw-return regression.

### CAPMResult

```go
type CAPMResult struct {
    Beta        float64 // OLS slope, market exposure
    Alpha       float64 // Jensen's alpha per period, OLS intercept on excess returns
    RSquared    float64 // coefficient of determination; NaN for a constant asset
    BetaStdErr  float64 // standard error of Beta
    AlphaStdErr float64 // standard error of Alpha
    N           int     // number of aligned observations
}
```

### Beta

```go
func Beta(asset, market insyra.IDataList) (float64, error)
```

Returns `Cov(asset, market) / Var(market)`, using the same sample (`n-1`) denominator for covariance and variance. This is the same as the one-predictor OLS slope. `asset` and `market` must be aligned per-period returns.

### CAPM

```go
func CAPM(asset, market insyra.IDataList, riskFreeRate float64) (*CAPMResult, error)
```

Regresses `asset - riskFreeRate` on `market - riskFreeRate`. `riskFreeRate` is a **per-period** rate, matching `SharpeRatio`; for daily data, convert an annual rate to a daily rate before calling. `Alpha` is also per period, so multiply it by `periodsPerYear` only when a separate annualized headline is required.

The standard errors use residual degrees of freedom `N-2`. A constant asset excess-return series is valid: `Beta` is `0`, `Alpha` is the constant, `BetaStdErr` and `AlphaStdErr` are `0`, and `RSquared` is `NaN` because total asset variance is zero.

Both functions return an error for nil input, unequal lengths, fewer than 3 observations, a zero-variance benchmark, or a non-numeric, `NaN`, or `Inf` cell. Unreadable cells are named with their series (`asset` or `market`) and one-based row number.

## Options (Black–Scholes–Merton)

`BlackScholes` prices European calls and puts with continuous dividend yield:

```go
type OptionType int

const (
    OptionCall OptionType = iota
    OptionPut
)

type BSInput struct {
    Spot, Strike, Rate, DividendYield, Volatility, TimeToExpiry float64
    Type OptionType
}

type BSResult struct {
    Price, Delta, Gamma, Vega, Theta, Rho float64
}

func BlackScholes(in BSInput) (*BSResult, error)
func ImpliedVolatility(price float64, in BSInput) (float64, error)
```

`Rate` and `DividendYield` are continuously compounded annual rates as
decimals, `Volatility` is annualized, and `TimeToExpiry` is in years. The
model uses:

```text
d1 = [ln(S/K) + (r - q + σ²/2)T] / (σ√T)
d2 = d1 - σ√T

Call = S·e^(-qT)·N(d1) - K·e^(-rT)·N(d2)
Put  = K·e^(-rT)·N(-d2) - S·e^(-qT)·N(-d1)
```

The greeks returned in `BSResult` are:

| Greek | Meaning and unit |
|---|---|
| `Delta` | Change in option value for one unit of spot price |
| `Gamma` | Change in delta for one unit of spot price |
| `Vega` | Derivative per unit of volatility; divide by 100 for a one-percentage-point move |
| `Theta` | `-∂V/∂T`, value lost per year; divide by 365 for a one-day figure |
| `Rho` | Change in option value for a one-unit change in the annual rate |

At `TimeToExpiry == 0`, `Price` is intrinsic value. `Delta` is its limiting
value (1 or 0 for a call, -1 or 0 for a put), and the other greeks are zero.

`ImpliedVolatility` ignores `in.Volatility`. It checks the no-arbitrage bounds,
brackets the solution on volatility `[1e-6, 10]` with bisection, then polishes
it with Newton iterations using vega. The call bounds are:

```text
max(S·e^(-qT) - K·e^(-rT), 0) ≤ price ≤ S·e^(-qT)
```

The put bounds are:

```text
max(K·e^(-rT) - S·e^(-qT), 0) ≤ price ≤ K·e^(-rT)
```

Prices outside these bounds and `TimeToExpiry == 0` return errors. The solver
also has a 200-iteration cap, so it always terminates.

## Factor Models

`FactorModel` fits a multiple-factor ordinary least-squares model to aligned per-period returns. It subtracts `riskFreeRate` from the asset return only, then regresses the result on every column of `factors`. Factor columns are taken as given: Fama–French-style `Mkt-RF`, `SMB`, and `HML` columns are already excess or long–short factors. If the market column is a raw market return, subtract the same per-period risk-free rate before passing it to `FactorModel`.

### FactorModelResult

```go
type FactorModelResult struct {
    Alpha            float64
    AlphaStdErr      float64
    AlphaTValue      float64
    AlphaPValue      float64
    FactorNames      []string
    Exposures        []float64
    StdErrs          []float64
    TValues          []float64
    PValues          []float64
    RSquared         float64
    AdjustedRSquared float64
    N                int
    Residuals        []float64
    CovType          stats.CovType // covariance the standard errors come from
    Lag              int           // lag stats.CovHAC used; 0 for the others
}

func (r *FactorModelResult) Exposure(name string) (float64, bool)
```

`FactorNames` follows the factor table's column order. `Exposures`, `StdErrs`, `TValues`, and `PValues` use the same indexes. `Exposure` returns the named factor's exposure and `true`, or `0` and `false` when the name is not present.

### FactorModel

```go
func FactorModel(asset insyra.IDataList, factors insyra.IDataTable, riskFreeRate float64, opts ...FactorModelOptions) (*FactorModelResult, error)

type FactorModelOptions struct {
    CovType stats.CovType // stats.CovOLS (default), CovHC0–CovHC3, or CovHAC
    Lag     int           // CovHAC: 0 = stats.NeweyWestLag(n), > 0 used as given, < 0 is an error
}
```

`FactorModel` uses the same OLS coefficients, inference values, R², adjusted R², and residuals as `stats.LinearRegressionWithOptions` with the chosen covariance. With one factor, pass an already excess market column and the raw market return plus `riskFreeRate` to `CAPM`; the factor-model exposure, alpha, and standard errors agree with CAPM.

The model requires at least `k + 2` observations for `k` factors. It refuses nil inputs, an empty factor table, unequal asset/factor lengths, unreadable cells, and `NaN` or `Inf` values. Errors identify the factor column and zero-based row index where applicable. A collinear factor set returns the regression error instead of a near-singular numeric result.

Without options the standard errors are ordinary OLS ones and the result is what it always was. The residuals of daily strategy returns are usually heteroskedastic and autocorrelated, which makes the OLS standard error of alpha too small and its t value too large. `FactorModelOptions{CovType: stats.CovHAC}` reports Newey–West standard errors instead; `stats.CovHC0` to `stats.CovHC3` correct for heteroskedasticity only. The covariance and its small-sample conventions are those of [`stats.LinearRegressionWithOptions`](stats.md#linear-regression-with-robust-or-hac-standard-errors): no n/(n−k) factor for HAC, p-values from the t distribution with n−k degrees of freedom. `Lag` follows the same three rules as `ForwardOptions.NeweyWestLag`: 0 chooses `stats.NeweyWestLag(n)`, a positive value is used as given and must be smaller than n, and a negative value is an error (use `stats.CovHC0` for no autocorrelation terms). This differs from `stats`, where you pass `stats.AutoLag` for automatic and 0 is a literal lag of 0; `FactorModel` passes `stats.AutoLag` on for you.

```go
// quant: 0 is automatic.
quant.FactorModel(asset, factors, 0, quant.FactorModelOptions{CovType: stats.CovHAC})
// stats: pass stats.AutoLag.
stats.LinearRegressionWithOptions(stats.LinearRegressionOptions{CovType: stats.CovHAC, Lag: stats.AutoLag}, y, x)
```
 Other covariance types ignore `Lag`. At most one `FactorModelOptions` may be passed.

---

## Backtest-Overfitting Diagnostics

These implement the framework of Bailey, Borwein, López de Prado & Zhu. All Sharpe ratios here are **per-period, non-annualized**.

### ProbabilisticSharpeRatio

```go
func ProbabilisticSharpeRatio(observedSR, benchmarkSR float64, n int, skew, kurt float64) (float64, error)
```

The Probabilistic Sharpe Ratio (PSR): the probability that the true Sharpe exceeds a benchmark, given the estimate's standard error under non-normal returns.

```text
PSR = Φ[ (SR̂ - SR*)·√(n-1) / √(1 - γ₃·SR̂ + ((γ₄-1)/4)·SR̂²) ]
```

**Parameters:**

- `observedSR` (SR̂), `benchmarkSR` (SR*): per-period, non-annualized Sharpe ratios (scalars)
- `n`: number of return observations
- `skew` (γ₃): skewness of the returns
- `kurt` (γ₄): **non-excess** kurtosis of the returns (a normal distribution has `skew = 0`, `kurt = 3`)

**Returns:** `(psr, err)` — `err` is non-nil for `n < 2` or a non-positive variance term in the denominator (possible under extreme skew/kurtosis). `Φ` is the standard-normal CDF ([`stats.NormCDF`](./stats.md)).

### ExpectedMaxSharpe

```go
func ExpectedMaxSharpe(sharpeVariance float64, nTrials int) (float64, error)
```

SR₀, the expected **maximum** per-period Sharpe obtained by chance after `nTrials` independent backtests whose Sharpe ratios have variance `sharpeVariance`. This is the deflation benchmark used by `DeflatedSharpeRatio`:

```text
SR₀ = √V · [ (1-γ)·Z⁻¹(1 - 1/N) + γ·Z⁻¹(1 - 1/(N·e)) ]
```

where `V = sharpeVariance`, `N = nTrials`, `γ` is the Euler-Mascheroni constant, `e` is Euler's number, and `Z⁻¹` is the standard-normal quantile ([`stats.NormPPF`](./stats.md)).

With `nTrials ≤ 1` there is no selection bias, so `SR₀ = 0`.

**Returns:** `(sr0, err)` — `err` is non-nil for negative `sharpeVariance`.

### DeflatedSharpeRatio

```go
func DeflatedSharpeRatio(observedSR float64, n int, skew, kurt float64, trialSharpes insyra.IDataList) (float64, error)
```

The Deflated Sharpe Ratio (DSR): the PSR of the selected strategy measured against the deflation benchmark SR₀ derived from the whole set of trial Sharpe ratios. It corrects the observed Sharpe for **selection bias from multiple testing, non-normality, and sample length** in one number. **DSR ≈ 1** means the result survives deflation; **DSR near 0** means it is likely a false discovery.

**Parameters:**

- `observedSR`: the selected strategy's per-period (non-annualized) Sharpe, typically the maximum of `trialSharpes`
- `n`: its number of return observations
- `skew`, `kurt`: that strategy's skewness and non-excess kurtosis
- `trialSharpes`: an `IDataList` of the per-period Sharpe ratios of **all** trials considered during the search; their count and (population) variance feed SR₀

Equivalent to `ProbabilisticSharpeRatio(observedSR, ExpectedMaxSharpe(var(trialSharpes), trialSharpes.Len()), n, skew, kurt)`.

**Returns:** `(dsr, err)` — `err` is non-nil for an empty `trialSharpes` or any downstream failure.

### PBO

```go
func PBO(perf insyra.IDataTable, nSplits int) (float64, error)
```

Estimates the **Probability of Backtest Overfitting** via Combinatorially Symmetric Cross-Validation (CSCV).

**Parameters:**

- `perf`: a `T×N` performance `DataTable` — **column j is candidate strategy j, row i is period i**, so `perf[i][j]` is strategy j's period-i return (`T` time rows, `N` strategies, `N ≥ 2`). All columns must have equal length.
- `nSplits` (S): the number of equal, contiguous time blocks the rows are cut into; must be a positive **even** number and `≤ T`

CSCV enumerates every way to split the `S` blocks into an in-sample half (IS) and an out-of-sample half (OOS). For each split it picks the IS-best strategy by Sharpe ratio and records its OOS rank; PBO is the fraction of splits where that strategy's OOS performance lands in the bottom half (logit ω ≤ 0). **A high PBO means in-sample winners tend to be out-of-sample losers** — the signature of overfitting.

If `T` is not a multiple of `nSplits`, the trailing `T mod nSplits` rows are dropped. Per-block Sharpe uses the sample standard deviation; a zero-volatility series contributes a Sharpe of 0.

**Returns:** `(pbo, err)` — a probability in `[0, 1]`. `err` is non-nil for an empty matrix, columns of unequal length, fewer than 2 strategies, an odd or non-positive `nSplits`, or `nSplits > T`.

> Combination count is `C(S, S/2)`, which grows fast: `S=16 → 12,870`. Keep `nSplits` modest (typically 8–16).

### RealityCheck and SPATest

```go
type ResamplingScheme int // ResampleStationary (default), ResampleMovingBlock

type DataSnoopingOptions struct {
    Benchmark    insyra.IDataList // nil compares every column with 0
    Replications int              // bootstrap replications, at least 1
    BlockSize    int              // (mean) block length, 1 <= BlockSize <= T/2
    Seed         uint64           // always applies; same input and options → same result
    Scheme       ResamplingScheme
}

func RealityCheck(perf insyra.IDataTable, opts DataSnoopingOptions) (*RealityCheckResult, error)
func SPATest(perf insyra.IDataTable, opts DataSnoopingOptions) (*SPAResult, error)
```

After trying many strategies or parameter sets and keeping the best, these answer **"does the best one really beat the benchmark, or did it win by luck?"** Both take the same `T×N` table as `PBO` (column k is strategy k, row t is period t, higher is better: returns, or negated losses) and compare every column with `Benchmark`. The null hypothesis is that no strategy has a positive expected edge, so a **small p-value means the best strategy's edge survives the search**.

Both use a block bootstrap that keeps the correlation between strategies: every replication draws one sequence of time positions and applies it to all columns. The positions come from the same seeded stream as `BlockBootstrap`, so the results are bit-identical for the same input and options. Nothing is defaulted: `Replications` and `BlockSize` must be set. The p-values move in steps of `1/Replications`; 1,000–10,000 is typical. `BlockSize` should cover the serial dependence of the series; the stationary bootstrap White and Hansen use is the default. `BlockSize` may be at most half the rows (`2·BlockSize ≤ T`), because with blocks near `T` the moving block bootstrap resamples the original series almost unchanged, so the bootstrap has no spread, and as `q = 1/BlockSize` approaches 0 the weights `κ` approach 1 and `ω_k²` shrinks toward the sum of all autocovariances of the demeaned series, which is 0; both tests then call pure noise significant. Even at `T/2` the p-values are too small on noise more often than the nominal level, so keep `BlockSize` well below `T`.

With `d_k,t` = column k minus the benchmark in period t, `dbar_k` its mean, `T` the number of rows and `dbar*_k` the mean of a resample:

- **`RealityCheck`** (White 2000): statistic `V = max(max_k √T·dbar_k, 0)`; each replication computes `V* = max(0, max_k √T·(dbar*_k − dbar_k))`, and `PValue` is the share of replications with `V* ≥ V`. `Best` is the column with the largest `dbar_k`.
- **`SPATest`** (Hansen 2005): each mean is divided by its long-run standard deviation `ω_k`, so a strategy that is merely noisy cannot hide a good one. Statistic `T_SPA = max(max_k √T·dbar_k/ω_k, 0)`; each replication computes `T* = max(0, max_k √T·(dbar*_k − g(dbar_k))/ω_k)` with the **same** `ω_k`, and each p-value is the share with `T* ≥ T_SPA`. `PValueLower` uses `g(x) = max(0, x)`, `PValueUpper` uses `g(x) = x`, and `PValueConsistent` uses `g(x) = x` when `x ≥ −√(ω_k²/T·2·log log T)` and 0 otherwise, which sets aside strategies far below the benchmark. `PValueConsistent` is the test; the other two bound it (`Lower ≤ Consistent ≤ Upper`). `Best` is the column with the largest `√T·dbar_k/ω_k`.
- **Ties count as exceedances.** The papers write a strict inequality (`>`); this package uses `≥`. The two differ only on exact ties, which have probability zero for continuous data, but a strict comparison reports `p = 0` (maximal significance) when no column beats the benchmark, because then the statistic and every centered replication are all 0. With `≥` the p-value is 1 in that case.
- `ω_k² = γ_0 + 2·Σ_{i=1}^{T−1} κ(T,i)·γ_i`, where `γ_i` is the lag-i autocovariance of `d_k` divided by `T` and `κ(T,i) = ((T−i)/T)(1−q)^i + (i/T)(1−q)^(T−i)` with `q = 1/BlockSize` — Hansen's estimate implied by the stationary bootstrap. It is used for both schemes.

`RealityCheckResult` holds `PValue`, `Statistic`, `Best` (zero-based column number), `BestName` (its name, `""` if none) and `Replications`. `SPAResult` holds `PValueLower`, `PValueConsistent`, `PValueUpper`, `Statistic`, `Best`, `BestName` and `Replications`.

**Errors:** a nil table, no columns, fewer than 3 rows, an unreadable or non-finite cell (named with its column and row index), `Replications < 1`, `BlockSize` outside `[1, T/2]`, an unknown `Scheme`, a benchmark whose length is not `T` or that is a nil list, a column whose mean over the benchmark is not finite (values too large to sum), a bootstrap replication whose resampled mean is not finite (finite values that cancel in the original order can overflow when a draw repeats same-sign rows; it is an error, never counted as an exceedance), and, for `SPATest` only, a column with no variance relative to the benchmark: `d_k` constant (such as a column equal to the benchmark), or `ω_k²` not finite or at most `10⁻²⁴` times the mean of `d_k²`, which is rounding noise.

**Speed.** `ω_k²` is computed directly from the formula above, which costs `O(T²·N)` for `SPATest`; it is slow for very large `T` (about 10 seconds at `T = 8000`, `N = 50`).

**Compared with Python `arch`.** The definitions above are the paper's, checked against an independent implementation of its formulas (`quant/testdata/data_snooping_baseline.py`). `arch.bootstrap.SPA` does not reproduce them and its numbers will differ: in arch 8.0.0 the SPA statistic and its bootstrap values are the unstandardized maximum mean (`ω_k` is computed but used only to pick the consistent p-value's columns) without the `max(0, ·)`, and in later versions the standard error is re-estimated in every replication and the moving-block bootstrap uses the Bartlett kernel. arch also takes losses (lower is better), where these take performance. The bootstrap streams differ too, so even matching definitions give p-values that agree only within bootstrap error.

`RealityCheck` and `SPATest` say whether the best strategy beats the benchmark; they do not say which of the others also do. `RomanoWolf` does.

### RomanoWolf

```go
type RomanoWolfOptions struct {
    DataSnoopingOptions         // Benchmark, Replications, BlockSize, Seed, Scheme: as for RealityCheck
    Alpha float64               // familywise level in (0, 1); required, 0 is an error
}

func RomanoWolf(perf insyra.IDataTable, opts RomanoWolfOptions) (*RomanoWolfResult, error)
```

Given many strategies (the columns of a `T×N` table) and a benchmark, `RomanoWolf` **names which strategies truly beat the benchmark**, aiming to hold the chance of even one false claim (the familywise error rate) at `Alpha`. The control is asymptotic (Romano and Wolf 2005): the critical values are estimated from finitely many bootstrap draws on a finite sample, so the realised rate can exceed `Alpha` (200 simulated null tables of 250 rows gave 8.5% at `Alpha` 0.1, and a test allows up to 15%). A column with a non-zero `RejectedAt` is declared better than the benchmark. It is **one-sided**, as `RealityCheck` and `SPATest` are: only outperformance is rejected, and a column far below the benchmark is never a finding.

```go
res, err := quant.RomanoWolf(perf, quant.RomanoWolfOptions{
    DataSnoopingOptions: quant.DataSnoopingOptions{Replications: 5000, BlockSize: 10, Seed: 1},
    Alpha:               0.1,
})
if err != nil { /* ... */ }
for k, step := range res.RejectedAt {
    if step > 0 {
        fmt.Println(res.Names[k], "beats the benchmark, found at step", step, "statistic", res.Statistics[k])
    }
}
```

Procedure (Romano and Wolf 2005, studentized): with `d_k,t` the column minus the benchmark, `dbar_k` its mean and `σ_k` its long-run standard deviation, `w_k = √T·dbar_k/σ_k`. Every replication draws one sequence of time positions for all columns (as `RealityCheck` does, from the same seeded stream) and computes `w*_k = √T·(dbar*_k − dbar_k)/σ*_k`, where `σ*_k` is estimated again on that replication's resampled series (per-sample re-estimation, as Götze and Künsch 1996 do and Python `arch` does). At step `s` the critical value `c_s` is the `⌈Alpha·B⌉`-th largest (computed exactly on the shortest decimal form of `Alpha`, so `0.1` with `B = 120` is rank 12), over the `B` replications, of the maximum of `w*` over the columns not rejected so far; every such column with `w_k > c_s` is rejected at step `s`. The steps repeat until one rejects nothing or every column is rejected. Rejecting a column removes it from the maximum, so later steps have lower critical values and can find weaker strategies.

- **`σ_k` and `σ*_k`** are the same `ω_k` as `SPATest` (Hansen's exact kernel with `q = 1/BlockSize`), computed with the autocovariances of every lag from a fast Fourier transform (zero-padded to at least `2T`), which is algebraically the same sum in `O(T log T)` instead of `O(T²)` per column and replication.
- **Ties are not rejections.** A column equal to the critical value is not rejected, which agrees with `RealityCheck` counting a tie as an exceedance: when everything is tied nothing is rejected.
- **No adjusted p-values.** Neither Romano and Wolf (2005) nor Python `arch`'s `StepM` defines them; the result is the rejection decision at `Alpha`. To see the decision at another level, call `RomanoWolf` again: a smaller `Alpha` never rejects more columns.
- **N = 1 is accepted** (a single column is just a one-sided test); `RealityCheck` takes it as well.

`RomanoWolfResult` holds `Alpha`, `Names` (table order, `""` without a name), `RejectedAt` (1-based step, 0 if not rejected), `Statistics` (`w_k`), `CriticalValues` (`CriticalValues[s-1]` is the value used at step `s`; its length is the number of steps that ran) and `Replications`.

**Errors:** `Alpha` that is NaN, at most 0 or at least 1, plus everything `RealityCheck` refuses. As with `SPATest`, a column with no variance relative to the benchmark (constant `d_k`, or `σ_k²` not finite or at most `10⁻²⁴` times the mean of `d_k²`) is an error, and so is a replication in which a resampled series has no usable variance or a resampled mean is not finite. A statistic that is not finite is an error too, whether it is `w_k` or a replication's `w*_k`: the quotient can overflow when both parts are finite, for example when a draw misses a column's one huge value and its `σ*` is tiny. No infinite value is ever used as a critical value candidate.

**Speed.** Every replication re-estimates `N` variances, each two FFTs of length about `2T`; replications run on all cores and give the same result for any number of cores. With `Replications 5000`, `T = 2500` and `N = 100`, about 44 seconds on an 8-core Apple M3 (`BenchmarkRomanoWolfLarge`).

---

## Walk-Forward Validation

### Types

```go
type WalkForwardConfig struct {
    TrainSize int  // in-sample periods used to pick parameters per fold
    TestSize  int  // out-of-sample periods evaluated per fold; folds advance by TestSize
    Anchored  bool // false: fixed-size rolling train window; true: expanding window anchored at 0
}

type WalkForwardFold struct {
    TrainStart int // all ranges are half-open [Start, End)
    TrainEnd   int
    TestStart  int
    TestEnd    int
    OOSReturns []float64 // per-period out-of-sample returns for this fold
}

type WalkForwardResult struct {
    Folds      []WalkForwardFold
    OOSReturns []float64 // stitched out-of-sample returns, chronological
    Equity     []float64 // compounded OOS equity curve starting at 1.0 (len == len(OOSReturns)+1)
}
```

### WalkForward

```go
func WalkForward[P any](
    n int,
    cfg WalkForwardConfig,
    optimize func(trainStart, trainEnd int) P,
    evaluate func(p P, testStart, testEnd int) []float64,
) (*WalkForwardResult, error)
```

Runs a time-series walk-forward (out-of-sample) validation over `n` periods. For each fold it calls `optimize` on the in-sample window to pick parameters of type `P`, then `evaluate` on the out-of-sample window to obtain that fold's per-period returns; the out-of-sample returns are stitched together and compounded into a single equity curve. This is the standard guard against optimizing and evaluating on the same data.

This function is intentionally **index-driven** rather than `IDataList`-based: both callbacks receive half-open `[start, end)` index ranges into **your own** data (close over the actual series), so any data layout and any parameter type `P` work. `evaluate` should return one return per out-of-sample period (typically `testEnd - testStart` values).

With a `DataTable`, slice it in the callbacks. `DataTable.SliceRows(from, to)` takes the same half-open range, so each window is one call:

```go
n := dt.NumRows()
res, err := quant.WalkForward(n, quant.WalkForwardConfig{TrainSize: 252, TestSize: 63},
    func(trainStart, trainEnd int) Params {
        return fitParams(dt.SliceRows(trainStart, trainEnd)) // in-sample rows only
    },
    func(p Params, testStart, testEnd int) []float64 {
        return runStrategy(dt.SliceRows(testStart, testEnd), p) // one return per row
    },
)
```

Windows advance by `TestSize` starting at `TrainSize`. With a rolling window, fold k is train `[TestStart-TrainSize, TestStart)`, test `[TestStart, TestStart+TestSize)`; `Anchored` fixes the training start at 0 (expanding). If `n-TrainSize` is not a multiple of `TestSize`, the final out-of-sample window is shorter than `TestSize` rather than dropped, so all data is used.

**Returns:** `(*WalkForwardResult, err)` — `err` is non-nil for non-positive `n`/`TrainSize`/`TestSize`, `TrainSize >= n` (no room to test), or a nil callback.

### Result helpers

```go
func (r *WalkForwardResult) Sharpe(riskFreeRate, periodsPerYear float64) (float64, error)
func (r *WalkForwardResult) MaxDrawdown() (float64, error)
func (r *WalkForwardResult) AnnualizedReturn(days int) (float64, error)
```

Convenience aggregations over the stitched out-of-sample track record — they apply the same Sharpe/drawdown/CAGR formulas as the package functions to `r.OOSReturns` / `r.Equity` directly.

---

## Probabilistic Forecasting

Backtests answer "how would this rule have done"; the question that follows is "if I keep this configuration, where might I be in a year?". A single predicted return is unreliable and misleading. A **distribution** — median with a confidence band, probability of loss, drawdown spread — is defensible and states its uncertainty. `BlockBootstrap` builds that distribution by resampling the observed returns in blocks, which keeps their autocorrelation, volatility clustering, and fat tails without assuming normality, and `PercentileBands` turns the simulated paths into the bands of a fan chart.

### Types

```go
type BootstrapConfig struct {
    Horizon    int    // future periods per path (e.g. 252 trading days); > 0
    BlockSize  int    // block length in periods, 1 <= BlockSize <= len(returns);
                      // the MEAN block length when Stationary is true
    Paths      int    // number of simulated paths; > 0
    Seed       uint64 // always applies; same inputs + seed → bit-identical output
    Stationary bool   // false: moving block bootstrap; true: stationary bootstrap
}

type BootstrapResult struct {
    Returns [][]float64 // Paths × Horizon resampled per-period returns
    Equity  [][]float64 // Paths × (Horizon+1) compounded from 1.0 (Equity[p][0] == 1)
}
```

### BlockBootstrap

```go
func BlockBootstrap(returns insyra.IDataList, cfg BootstrapConfig) (*BootstrapResult, error)
```

Resamples `returns` (per-period simple returns, e.g. `0.012` for +1.2%) into `cfg.Paths` future series of `cfg.Horizon` periods and compounds each into an equity path starting at 1.0 — the same convention as `WalkForwardResult.Equity`. Use `Equity` for fan charts and `Returns` for per-path statistics (a bootstrapped Sharpe distribution, for example).

- **`Stationary: false`** (default) is the *moving block bootstrap* (Künsch 1989): every block has exactly `BlockSize` consecutive returns, its start drawn uniformly from `[0, n-BlockSize]`. Blocks are concatenated until `Horizon` values are collected, then truncated.
- **`Stationary: true`** is the *stationary bootstrap* (Politis & Romano 1994): block lengths are geometrically distributed with mean `BlockSize`, the start is drawn from the whole series, and indexing wraps past the end back to the beginning. This removes the edge effects of fixed blocks and makes the resampled series stationary.

**Seed.** `Seed` always applies and the zero value is simply seed 0 — there is no "unset means random" mode, because auditability is the point of the seed. Pass a clock-derived value yourself when you want a fresh draw. The stream is a PCG generator with the uniform reductions done inside `quant`, so a result does not depend on the Go release.

**Input.** Every element of `returns` must be a finite number. A value that cannot be read, or is NaN or Inf, is an error naming its row — it is never replaced by zero. The equity paths assume `returns >= -1` (a simple return cannot lose more than 100%).

**Choosing the parameters.** A block length around `n^(1/3)` for `n` observations is a common starting point; 20 trading days is a sensible default for daily data. Longer blocks keep more serial structure, shorter blocks give more distinct paths. A few hundred observations and a few thousand paths give stable 5%/95% bands. These are statistical recommendations, not enforced limits.

**Returns:** `(result, err)` — `err` is non-nil for an empty or unreadable series, `Horizon <= 0`, `Paths <= 0`, `BlockSize < 1`, or `BlockSize > len(returns)`. Memory is `Paths × Horizon × 16` bytes (both matrices), about 20 MB at 5000 × 252.

### PercentileBands

```go
func PercentileBands(paths [][]float64, percentiles []float64) ([][]float64, error)
```

For every time step, the requested percentiles across all paths — the vertical slices of a fan chart. `paths` is any matrix of equal-length rows (`BootstrapResult.Equity`, `BootstrapResult.Returns`, or your own). `percentiles` are on the `0..100` scale, and `bands[i]` is the series for `percentiles[i]` in the order you gave, each as long as one path.

The quantile is R's **type-7** (linear interpolation between order statistics), the same definition as `DataList.Quantile`, `Percentile`, `Quartile`, and `Describe`, so the bands agree with the rest of the library. The scale follows the name, as everywhere in Insyra: a `Percentile` takes 0 to 100 (`PercentileBands(paths, []float64{5, 50, 95})` matches `DataList.Percentile(5)` and so on), while `Quantile` and `DescribeOptions.Percentiles` take 0 to 1.

**Returns:** `(bands, err)` — `err` is non-nil if `paths` is empty or ragged, or `percentiles` is empty or contains a value outside `[0, 100]`.

---

## Text Tone

News and filing tone is a standard input (Tetlock 2007; Loughran and McDonald 2011). Two functions do the counting and the look-ahead-safe alignment to trading days; you supply the word lists.

### ToneCounts

```go
func ToneCounts(texts insyra.IDataList, lex Lexicon, opts ...ToneOptions) (*insyra.DataTable, error)

type Lexicon struct{ Positive, Negative, Negation []string }
```

Counts positive and negative words in each text and returns a table with `Positive`, `Negative` and `Words` (`int64`), one row per text; a nil or empty text counts zero. `Lexicon` is not shipped: the Loughran-McDonald finance lists are available from their authors under their own terms, and a Chinese list has to come from you. A term in more than one list is an error.

`ToneOptions`:

- `Mode`: `ToneWords` (default) splits text into words at spaces and punctuation and matches whole words. `ToneSubstring` matches terms as substrings, **longest first**, for text with no spaces such as Chinese. Each matched term is consumed, so with both 大漲 and 漲 in the lexicon, 大漲 is counted once and 漲 is not counted again inside it. `Words` is then the number of letters, digits and characters, spaces and punctuation left out.
- `NegationWindow`: a positive word is **not counted** when a word of `lex.Negation` comes within this many words before it (characters, with `ToneSubstring`, counted between the end of the negation and the start of the positive word). 0 turns it off. Only positive words are cancelled; a negated negative word still counts as negative.
- `CaseSensitive`: match the lexicon exactly; otherwise case is ignored.

### DailyTone

```go
func DailyTone(published insyra.IDataList, counts *insyra.DataTable, tradingDays insyra.IDataList, opts DailyToneOptions) (*insyra.DataTable, error)
```

Adds the counts up by trading day. `published` holds each article's time (`time.Time`), `counts` is the table from `ToneCounts` (one row per article, in the same order) and `tradingDays` the trading dates in ascending order. An article is assigned to the first trading day on or after its date, and to the **next** trading day when it was published at or after the close (`CloseHour`, `CloseMinute`, read in `Location`) or on a day with no trading, so weekend and after-close news is seen in the next session and never in one already over. Articles after the last trading day are dropped. With the default close of 0:00, every article published on a trading day counts for that day.

The result has one row per trading day: `Date`, `Positive`, `Negative`, `Words` for that day, `NetTone`, the rolling `(positive - negative) / words` over the last `Window` trading days including the day, and `Z`, the z-score of `NetTone` against the `ZWindow` days **before** the day, never including it (`ZWindow` 0 leaves it `NaN`). A window with no words is `NaN`.

```go
counts, err := quant.ToneCounts(headlines, lex, quant.ToneOptions{NegationWindow: 3})
daily, err := quant.DailyTone(publishedAt, counts, tradingDays,
    quant.DailyToneOptions{CloseHour: 16, Location: newYork, Window: 5, ZWindow: 60})
```

---

## Event Studies and Signal Buckets

Both tools answer "what happened to the price after the signal". They share one setup: `prices` has one column per stock and one row per date, in date order, and `dates` gives each row's date as a `time.Time` or a `"YYYY-MM-DD"` string. A stock whose signal fires on row `s` is bought at the close of row `s + Delay` (`Delay` is at least 1, default 1, so a signal is never traded at the close that produced it) and held for each horizon. Its return is measured against a benchmark over the same window:

- `BenchmarkCrossSection` (default): the equal-weighted mean return of every stock with a price at both ends of the window, and tradable when a mask is given.
- `BenchmarkLevels`: the change of an index over the window, from `BenchmarkLevels`.
- `BenchmarkOwnMean`: the mean of that series' own returns over the same horizon, for a single series such as a market index.

Observations are averaged within calendar months of the signal date, and the Newey-West test (`stats.NeweyWestMeanTest`) is run on the monthly means, so many events on one day are not treated as independent samples. `NeweyWestLag` 0 chooses `stats.NeweyWestLag(months)`, a positive value is used as it is, a negative one is an error, and a positive lag must be smaller than the number of months with an observation in every horizon and bucket, empty ones included (otherwise the study returns an error rather than shortening it; the automatic lag is capped at months-1). To switch the correction off set `NoNeweyWest: true`: the test then runs with lag 0, whose variance divides by the number of months T, the same as linearmodels `cov_type="unadjusted"` with `debiased=False`. That is not `stats.SingleSampleTTest`, which divides by T-1, so the t-test's t is smaller than the `NoNeweyWest` one by a factor of sqrt((T-1)/T). `NoNeweyWest` together with a non-zero `NeweyWestLag` is an error. An observation whose window has a missing price, runs past the last row or is not tradable at the entry is counted in `Missing` and left out. To study a sub-period, pass the matching slices of every table and of `dates`.

Each horizon gives a `ForwardSummary`: `Observations`, `Missing`, `MeanExcess`, `WinRate`, `Months`, `MonthlyMean`, `TStat`, `PValue` and `Lag`. The t statistic is `NaN` with fewer than two months.

### EventStudy

```go
func EventStudy(prices, events insyra.IDataTable, dates insyra.IDataList, opts EventStudyOptions) ([]ForwardSummary, error)
```

`events` has the shape of `prices` with `true` where an event happened at that row's close. `EventStudyOptions` embeds `ForwardOptions` (`Horizons`, `Delay`, `Benchmark`, `BenchmarkLevels`, `Tradable`, `NeweyWestLag`, `NoNeweyWest`) and adds `MinGap`, the fewest rows between two counted events of the same stock. It returns one summary per horizon.

### SignalBuckets

```go
func SignalBuckets(signal, prices insyra.IDataTable, dates insyra.IDataList, opts BucketOptions) ([]BucketSummary, error)
```

Every non-missing cell of `signal` is an observation, sorted into a bucket by `Edges` (n ascending edges make n+1 buckets; the bucket above an edge includes it) or, when `Edges` is empty, by `Quantiles` of all signal values pooled over all dates and stocks. Each `BucketSummary` has `Index`, `Lower`, `Upper` and one `ForwardSummary` per horizon. With one column and `BenchmarkOwnMean` this is the single-series version.

### AbnormalReturns

```go
func AbnormalReturns(prices, events insyra.IDataTable, dates insyra.IDataList, opts AbnormalReturnsOptions) (*AbnormalReturnsResult, error)
```

`EventStudy` starts counting after the entry. `AbnormalReturns` looks at the days around the event, before it too. For each event it works out how the stock normally moves with the market, then reports for every day from before to after the event how far the stock was above or below that normal (the abnormal return, AR) and the running total of those gaps (the cumulative abnormal return, CAR). Seeing the days before the event shows whether the news leaked early.

`prices` has one column per stock and one row per date; `events` has the same shape with `true` where the event happened at that row's close (an earnings release, an ex-dividend date, a monthly revenue release). `dates` gives each row's date; it is used only to check the number of rows and to fill the event-date column of `CARs`, so it may hold any values (strings, `time.Time`, numbers). Rows must be in date order. Returns are simple returns, `p[t]/p[t-1]-1`, for the stock and for the market.

`AbnormalReturnsOptions`:

| Field | Meaning |
| --- | --- |
| `Model` | `AbnormalMarketAdjusted` (default): expected return is the market's return that day, nothing is estimated. `AbnormalMarketModel`: expected return is `alpha + beta * market return`, fitted by ordinary least squares on the estimation window. |
| `EventWindow` | First and last row relative to the event row (row 0), for example `{-10, 20}`. The first must not be after the last. |
| `EstimationWindow` | Market model only, for example `{-250, -11}`: the rows the fit uses, relative to the event row. It must end before `EventWindow` starts. Must be the zero value for the market-adjusted model. |
| `MinEstimation` | Market model only, **required, at least 3, no default**: the fewest usable estimation rows an event needs. Must be 0 for the market-adjusted model. |
| `MarketLevels` | Market index levels, one per row, required for both models. A `NaN` level is a missing one. |
| `MinGap` | As in `EventStudy`: an event of the same stock closer than this to the last counted one is dropped. |

The result has `Days` (the relative day numbers), `MeanAR` and `MeanCAR` (CAR is cumulated from the first day of `EventWindow`), `ARTStat`/`ARPValue` and `CARTStat`/`CARPValue`, `Events`, `Missing`, and `CARs`, a table with one row per used event: `stock` (the column name in `prices`), `event date` (from `dates`, as given; a date that is a slice stays one cell) and one `CAR[day]` column per relative day.

```go
res, err := quant.AbnormalReturns(prices, events, dates, quant.AbnormalReturnsOptions{
    Model:            quant.AbnormalMarketModel,
    EstimationWindow: [2]int{-250, -11},
    EventWindow:      [2]int{-10, 20},
    MinEstimation:    100,
    MarketLevels:     marketIndex,
})
// res.MeanCAR[i] is the average CAR on res.Days[i]; a CAR that climbs before day 0 hints at a leak.
```

**Rules.**

- **Whole events are dropped.** If the stock's price or the market level is missing on any row the event window needs (including the row before the first one, which the first return is taken from), or the window runs outside the table, the whole event is counted in `Missing`. A return that is not a finite number, such as a price that jumps from `1e-300` to `1e300` so the ratio overflows, counts as missing data in the same way, and so does an event whose abnormal return or running CAR is not finite (a sum that overflows). Every day therefore averages the same events. For the market model an event is also dropped when fewer than `MinEstimation` usable estimation rows remain, or when the market did not move at all over them.
- **Contaminated estimation rows are left out.** A row of a stock's estimation window that lies inside the event window of another event of the same stock (including one `MinGap` dropped) is not used for the fit, so one event's reaction does not distort another's normal. This is common practice in event studies, not a specific published rule; `MinGap` does not do it.
- **The test is across events.** For each relative day the events are the sample: `t = mean(AR) / (sd(AR) / sqrt(N))`, with `N-1` degrees of freedom and a two-tailed p; the same for CAR. It is `NaN` when fewer than 2 events were used or the events agree exactly, and also when a sum in the mean or spread overflows (the value is then not representable). Each end of `EventWindow` and `EstimationWindow` must be within 2^29 rows of the event, and `EventWindow` must not span more rows than `dates` has, otherwise an error is returned. These checks run before anything sized by a window or an offset is allocated; copying your input tables is proportional to their own size; an estimation window longer than the table is fine, since only rows that exist are used. This is a plain cross-sectional t-test in the manner of Brown and Warner's event studies; nothing more specific is claimed.
- **Limits.** Events that fall on the same dates are not independent (the market moves them together), so this t-test can reject too often. `EventStudy`'s monthly-average Newey-West test remains the option that is robust to that clustering. Patell, BMP (Boehmer-Musumeci-Poulsen) and Kolari-Pynnonen tests are **not implemented**. The market-adjusted and market models are the only expected-return models; there is no factor model and no default estimation length, because the number of rows needed has no single accepted value.

---

## Signal Backtest

### BacktestSignal

```go
func BacktestSignal(signal, assetReturns insyra.IDataList, opts ...BacktestOptions) (*BacktestResult, error)
```

`signal[t]` is the position from -1 (fully short) to 1 (fully long) decided from the close of row `t`. It takes effect one row later, so the position during row `t` is `signal[t-1]` and the asset return of row `t` is never earned by a signal that saw it. Row 0 is held at `InitialPosition` (default 0).

The return of a row is `position * assetReturn + (1 - position) * cashReturn` less `BuyCost` times the position added and `SellCost` times the position removed at the start of that row. The portfolio is taken to be rebalanced to the target every row, so drift is ignored.

A negative position is a short of that share of the portfolio. At -1 the row return is `-assetReturn + 2 * cashReturn`: the capital and the proceeds of the sale, held as collateral, both earn the cash return, which is the usual simple model of a fully collateralised short. `BorrowFee`, a fraction of the short position charged on every row held below 0, is the cost of borrowing the asset (in practice the cash rate less the rebate the lender pays). Use total returns, so that a dividend the short owes is already in `assetReturn`. Going from 1 to -1 removes 2 of position, so it pays twice `SellCost` and `Turnover` is 2; `Trades` counts the rows on which the position changed. Margin requirements are not modelled.

`FundingRates` is a holding cost per row, such as the funding rate of a perpetual future: positive means longs pay and shorts receive, and a row is charged `position * rate`, so a short at -1 earns the rate. A row that spans several settlements takes their sum (a daily row of a contract that settles every 8 hours takes the three rates of that day). Nil means 0, and it can be combined with `BorrowFee`. For a perpetual, leave `CashReturns` nil: the cash leg models a spot short whose sale proceeds earn interest on top of the capital, which a perpetual does not have. See [Binance's funding rate FAQ](https://www.binance.com/en/support/faq/360033525031) for how the rate is set and settled.

`BacktestOptions` holds `CashReturns` (a list; nil means 0), `BuyCost`, `SellCost` and `BorrowFee` (fractions, from 0 up to 1), `InitialPosition` (from -1 to 1) and `FundingRates` (a list; nil means 0). The result has `NetReturns`, `Positions` (the share in the asset during each row), `Turnover` (how much was traded at the start of each row) and `Trades` (rows on which the position changed). Feed `NetReturns` to `SharpeRatio` or `MaxDrawdown`.

```go
swings, err := ta.ZigZag(close, 0.10)
res, err := quant.BacktestSignal(signal, returns, quant.BacktestOptions{BuyCost: 0.0015, SellCost: 0.0045})
```

### BacktestBars

```go
func BacktestBars(signal, open, high, low, close insyra.IDataList, opts ...BacktestBarsOptions) (*BacktestBarsResult, error)
```

The same position model as `BacktestSignal`, computed from OHLC bars so that a stop-loss or a take-profit can close a position inside a bar. `signal[t]` is decided at the close of row `t` and entered at that close; `InitialPosition` is held from the open of row 0. When no stop or target is reached, the result is exactly what `BacktestSignal` returns for the asset returns `close[0]/open[0] - 1` on row 0 and `close[t]/close[t-1] - 1` after, bit for bit.

**Stops and targets (`BacktestBarsOptions`)**

- `BacktestOptions` is embedded: `CashReturns`, `BuyCost`, `SellCost`, `BorrowFee`, `InitialPosition` and `FundingRates` mean what they mean in `BacktestSignal`.
- `StopLoss` and `TakeProfit`: fractions of the trade's entry price, 0 for none. After the trade changes size, the entry price here is the average cost of the units it holds. A long is stopped at `entry * (1 - StopLoss)` and takes profit at `entry * (1 + TakeProfit)`; a short is stopped at `entry * (1 + StopLoss)` and takes profit at `entry * (1 - TakeProfit)`. `StopLoss` is from 0 up to 1; `TakeProfit` is 0 or more and may exceed 1.
- `StopPrices` and `TargetPrices`: one price level per row. The level of row `t` is decided at its close and active during row `t + 1`, so "the low of the bar I entered on" is `StopPrices[t] = low[t]`. `NaN` means no level for that row. A level that is already at or beyond the close it was set at (a long's stop at or above it) fills at the next open. When a fraction and a price level are both set, the nearer one is used: the higher stop and the lower target for a long.
- `FixLevelsAtEntry`: read `StopPrices` and `TargetPrices` once, at the row whose close entered the trade, and keep them for the whole trade (a fixed stop). Left false they are read again every row, which is a moving or trailing stop. A trade held from `InitialPosition` has no entry row, so it has no price level when the levels are fixed.
- `BothHit`: what to assume when a bar reaches both the stop and the target. `BothHitStopFirst` (the default) takes the stop, as vectorbt does (its simulator checks the stop-loss with [`get_stop_price_nb`](https://vectorbt.dev/api/portfolio/nb/#vectorbt.portfolio.nb.get_stop_price_nb) and looks at the take-profit only when the stop was not hit) and as [backtesting.py](https://github.com/kernc/backtesting.py/blob/master/backtesting/backtesting.py) does (it puts stop-loss orders first in its order queue). `BothHitTargetFirst` takes the target, the optimistic bound. `BothHitNearerFirst` follows [TradingView's broker emulator](https://www.tradingview.com/pine-script-docs/concepts/strategies/#broker-emulator): the price goes from the open to the high first when the high is nearer the open than the low, and to the low first otherwise. TradingView does not say what happens when the two are equally far; insyra takes the low first.
- `WaitForNewSignal`: after a stop or target exit, stay flat until the signal changes sign or goes to 0. A signal moving from 1 to 0.5 is not a new signal; 1, 0, 1 is.

**How a held row is checked.** First the open: a stop or target the open is at or beyond fills at the open, as a gap through a stop order does (vectorbt's `get_stop_price_nb` returns the open in that case, and backtesting.py fills a stop at the worse of the open and the stop). Then the bar: a level the low or high reaches fills at that level. A row that exits returns `position * (exit / previousClose - 1)`, plus that row's cash return once (the exit time inside the bar is unknown, so the cash leg is that of a flat portfolio: a long is not charged for idle cash before the exit, and a covered short earns no double collateral), less the cost of the change at the start of the row, the exit cost (`SellCost` for a long, `BuyCost` for a short), the borrow fee and the funding. Borrow and funding are charged on the position held at the open for the whole row, including a row a stop closes. The exit counts in that row's `Turnover` and `Trades`. The position from that close is `signal[t]`, charged on the next row as in `BacktestSignal`, so a stop followed by a signal on the other side reverses the position. `Positions[t]` is still the position held from the previous close on a row where a stop closed it.

**Result (`BacktestBarsResult`)**

- The embedded `BacktestResult`: `NetReturns`, `Positions`, `Turnover` and `Trades`, with the meanings above.
- `TradeLog`: one `Trade` per run of consecutive rows held on the same side, in order. A size change on the same side stays in one trade. `EntryRow` is the row at whose close the trade was entered (-1 for a trade held from `InitialPosition`, which starts at the open of row 0); `ExitRow` is the row it ended on. `EntryPrice` is the average price of everything the trade bought, its total size over the units that size bought (half the portfolio at 100 and half at 120 average 109.09, not 110), `ExitPrice` the price the rest was closed at, and `Position` the size added, negative for a short. `Exit` is `ExitStopLoss`, `ExitTakeProfit`, `ExitSignal` (the signal changed side or went to 0, closed at that close) or `ExitEndOfData` (still open after the last row, valued at the last close with no exit cost). `Return` is the trade's profit net of the trading costs, borrow fee and funding it paid, divided by `|Position|`, what it paid for what it bought, which is how vectorbt's `Trades.returns` divides profit by entry size times entry price. A flip pays its two costs half to the trade it closes and half to the one it opens. Cash returns are not part of a trade.

Every price must be above 0, each high at or above its open and close, and each low at or below them; an error names the row index of one that is not. A `NaN` is allowed only in `StopPrices` and `TargetPrices`.

The issue's crypto rule, long after a green day and short after a red one, stopped at that day's low or high, with a 10% take profit and three funding settlements a day:

```go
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
	log.Fatal(err)
}
for _, tr := range res.TradeLog {
	fmt.Printf("rows %d-%d %+.0f %.2f -> %.2f %v %+.4f\n",
		tr.EntryRow, tr.ExitRow, tr.Position, tr.EntryPrice, tr.ExitPrice, tr.Exit, tr.Return)
}
// rows 0-1 +1 103.00 -> 101.00 ExitSignal -0.0207
// rows 1-3 -1 101.00 -> 102.00 ExitStopLoss -0.0103
// rows 3-4 +1 104.00 -> 114.40 ExitTakeProfit +0.0987
// rows 4-5 +1 112.00 -> 108.00 ExitSignal -0.0370
// rows 5-6 -1 108.00 -> 102.00 ExitEndOfData +0.0554
```

On row 3 the short's stop at 102, the high of row 2, is reached inside the bar; the close of row 3 is green, so the position turns long at 104. On row 4 the high of 115 reaches the 10% target at 114.40, and the bar is green again, so a new long is taken at its close.

**What OHLC bars cannot tell.**

- A bar records its open, high, low and close, not the order they came in. When one bar reaches both levels, `BothHit` is an assumption. Run `BothHitStopFirst` and `BothHitTargetFirst` to bound the answer; if the two differ by much, the result depends on rows the data cannot settle. On a driftless random walk with a 2% target and the stop at the previous low, 922 of 20,000 daily bars reached both, and `BothHitNearerFirst` ordered 663 of them as the path did.
- A stop fills at its level, but a price that moves in steps can pass it: the real fill is worse by the size of the step. On a driftless walk, the green/red rule above stopped at the previous low earned 0.10% a day from that alone when each daily bar came from 24 steps, against 0.014% from 1,440 steps. Bars built from coarse data overstate a stop's results; the fix is finer bars.
- Resolving such rows from finer bars, a reversal inside a bar, and entry at the next open are not implemented.

---

## Cross-Sectional Sorting

### QuantileSort

```go
func QuantileSort(table insyra.IDataTable, dateCol, signalCol any, returnCols []any, n int, opts ...QuantileSortOptions) (*QuantileSortResult, error)
```

Every day, sorts the stocks into `n` groups by a signal and reports each group's mean return and the spread between the top and the bottom group, the standard check of whether a signal ranks future returns. The table is in long form, one row per stock and date. Each day is sorted on its own, and 9.6 million stock-days take about 3 seconds.

`dateCol`, `signalCol`, every element of `returnCols` and `WeightCol` pick a column the way every column selector in the library does: a bare string is an Excel-style index (`"A"`, `"AA"`), `insyra.Name("ret_5d")` is a column name compared exactly, and an `int` is a 0-based position (negative counts from the end). A bare string is never read as a name, so a column that happens to be called `"A"` is not picked by `"A"`; a nil, unsupported, unknown or out-of-range selector is an error. The return columns appear in the output under their own column names. Dates are grouped by value and appear in the order they first appear in the table. A date is a string (compared exactly, whitespace included), `time.Time` (by instant, any zone), `bool`, an integer or a float (not `NaN`), or a defined type whose underlying type is one of these (`type TradingDay int32`); the key includes the concrete type, so `int` 1, `float64` 1 and `TradingDay(1)` are different dates, and any other type is an error. A stock with a missing (`nil` or `NaN`) signal is left out of its day, and a missing return is left out of that column's means. Text, an infinity, a missing date or a non-positive weight is an error.

**Options (`QuantileSortOptions`)**

- `MinStocks`: the fewest stocks with a signal a day needs; fewer skips the day. At least `n` are always needed.
- `Ties`: `QuantileTiesRank` (default) gives equal signals their average rank and puts the stock in group `ceil(rank * n / m)`, so equal signals share a group. `QuantileTiesQcut` cuts at the day's quantiles with linear interpolation like `pandas.qcut`, with the first group including the minimum; a day whose edges coincide is skipped, where pandas would raise.
- `WeightCol`: a column selector for positive weights; group means are weighted. Nil means equal weights.
- `Demean`: subtract the day's mean return over the sorted stocks, so the group means are excess returns.

**Result (`QuantileSortResult`)**

- `Groups`: one row per date and group, with columns `date`, `group` (1 is the lowest signal), `count`, then the mean of each return column under its own name. A return with no value in a group is `NaN`.
- `Spread`: one row per date, with `date` and `spread_<column>`, the highest group's mean minus the lowest group's.
- `Skipped`: the dates left out and why.

```go
res, err := quant.QuantileSort(panel, insyra.Name("date"), insyra.Name("signal"), []any{insyra.Name("ret_5d")}, 5)
spread := res.Spread.GetColByName("spread_ret_5d")
sharpe, err := quant.SharpeRatio(spread, 0, 252)
```

### MomentumPortfolios

```go
func MomentumPortfolios(table insyra.IDataTable, dateCol, stockCol, returnCol any, formation, groups int, opts ...MomentumOptions) (*MomentumResult, error)
```

Jegadeesh and Titman's (1993) momentum portfolios, the standard check of whether past winners keep winning. Each month the stocks are ranked by their return over the past `formation` months and cut into `groups` groups; a group is held for `Hold` months, and since a new portfolio is formed every month, `Hold` of them overlap and the month's return is their equal-weighted average. Winners minus losers is the momentum return.

The table is in long form, one row per stock and month, like `QuantileSort`. `dateCol`, `stockCol` and `returnCol` are column selectors (an Excel-style index such as `"A"`, `insyra.Name("price")` or an int position), and `returnCol` holds simple (not log) returns, `nil` or `NaN` where missing. Months are the dates in the order they first appear and must be consecutive; a stock must not appear twice in a month. A stock is ranked when every return of its formation period is present; its formation return is the compounded `(1 + r)` product less 1. Equal signals share a group, as in `QuantileSort`. Stocks are equally weighted inside a group, and one with no return in a holding month is left out of that month's average. A group with no return at all in one of the overlapping portfolios has no defined return that month and is `NaN`. A stock whose compounded formation return overflows is not ranked. A month is reported once `Hold` portfolios have been formed, and at least `groups` stocks must be ranked for a portfolio to be formed.

**Options (`MomentumOptions`)**

- `Skip`: months between the end of the formation period and the first month held. `0` (default) is Jegadeesh and Titman's baseline; `1` is the convention of Carhart (1997) and the Fama-French momentum factor, which ranks on months t-12 to t-2.
- `Hold`: months a portfolio is held; `0` means 1.

**Result (`MomentumResult`)**

- `Groups`: one row per reported month, with `date` and `group_1` (the losers) to `group_n` (the winners).
- `LongShort`: the winners' return minus the losers' for each row of `Groups`.
- `Turnover`: the rows and columns of `Groups`, each group's turnover in the month (below).
- `LongShortTurnover`: the winners' turnover plus the losers' for each row, the turnover of the spread.
- `Skipped`: months left out because a portfolio they average could not be formed, and why.

`Turnover` is the share of a group traded at the start of the month, `sum over stocks of |w_m - w_(m-1)+|` (DeMiguel, Garlappi and Uppal 2009). `w_m` is the stock's weight in the month, the one the return is computed with: the sum over the `Hold` overlapping portfolios of `1/Hold` divided by the number of that portfolio's group stocks with a return in the month, so a stock held by several portfolios counts once. `w_(m-1)+` is its weight at the end of the month before, after that month's return has moved it: `w_(m-1) * (1 + r_(m-1))`, divided by the sum of those values over the group. 2 means the whole group was sold and bought again. Multiply by a one-way cost to get the month's trading cost (Novy-Marx and Velikov 2016):

```go
cost := 0.0025 // 25 basis points each way
gross, turn := res.LongShort.Data(), res.LongShortTurnover.Data()
net := make([]float64, len(gross))
for i := range gross {
    net[i] = gross[i].(float64) - cost*turn[i].(float64) // NaN where the turnover is
}
```

A stock with no return in a month is taken as sold at its start and bought again when its return comes back, and a stock that stops trading is sold in full. `Turnover` is `NaN` in the first reported month, in a month after a skipped one, when the group's return is `NaN` in the month or the month before, and when the drifted weights sum to zero or less. It uses the same two-sided sum as `BacktestSignal`'s `Turnover`, but `BacktestSignal` compares positions as they were set, while this one lets each weight drift with its return first, so a group whose stocks stay the same still has turnover when their returns differ, from bringing them back to equal weights.

```go
res, err := quant.MomentumPortfolios(panel, insyra.Name("date"), insyra.Name("stock"), insyra.Name("ret"), 6, 10, quant.MomentumOptions{Skip: 1, Hold: 6})
sharpe, err := quant.SharpeRatio(res.LongShort, 0, 12)
fmt.Println(res.LongShortTurnover.Clone().ClearNaNs().Mean()) // the spread's average monthly turnover
```

### FamaMacBeth

```go
func FamaMacBeth(table insyra.IDataTable, dateCol, returnCol any, charCols []any, opts ...FamaMacBethOptions) (*FamaMacBethResult, error)
```

Fama-MacBeth regressions: on every date, the return is regressed on an intercept and the characteristics across stocks, and each coefficient's daily series is then tested for a zero mean with `stats.NeweyWestMeanTest`. Where `QuantileSort` looks at one signal, this asks whether a characteristic still explains the cross-section of returns once the others are controlled for. The table is the same long form `QuantileSort` takes, one row per stock and date.

`dateCol`, `returnCol` and every element of `charCols` pick a column the way every column selector in the library does: a bare string is an Excel-style index (`"A"`, `"AA"`), `insyra.Name("ret_next")` is a column name compared exactly, and an `int` is a 0-based position (negative counts from the end). A bare string is never read as a name, so a column that happens to be called `"A"` is not picked by `"A"`. `FamaMacBethResult.Names` and `Daily`'s columns carry the characteristics' column names (their Excel-style index for an unnamed column), and the reserved-name check applies to those names. Dates are grouped by value and appear in the order they first appear. A date is a string (compared exactly, whitespace included), `time.Time` (by instant), `bool`, an integer or a float (not `NaN`), or a defined type whose underlying type is one of these (`type TradingDay int32`); the key includes the concrete type, so `int` 1, `float64` 1 and `TradingDay(1)` are different dates, and any other type, `nil` included, is an error. A stock is left out of its day when its return or any characteristic is missing (`nil` or `NaN`). A date with too few usable stocks, or whose characteristics are collinear (including one that is constant that day), is listed in `Skipped` and does not fail the call. Fewer than two estimated dates, a text or infinite value, a missing date, the date and return columns being the same column, a repeated characteristic, the date or return column listed as a characteristic, or a characteristic named `date`, `intercept`, `r2` or `count` (the fixed names of `Daily`'s columns, compared exactly) is an error.

**Options (`FamaMacBethOptions`)**

- `NeweyWestLag`: the lag of the t-test. `0` (default) chooses `stats.NeweyWestLag(T)` for `T` estimated dates and a positive value is used as given. A negative value, or a lag not smaller than `T`, is an error.
- `NoNeweyWest`: `true` switches the Newey-West correction off, so the t-test runs with lag 0, whose variance divides by `T`. This equals `linearmodels` with `cov_type="unadjusted", debiased=False`; it is not the same as `stats.SingleSampleTTest`, which divides by `T-1`. Setting it together with a non-zero `NeweyWestLag` is an error, and the reported `Lag` is 0.
- `MinObservations`: the fewest usable stocks a date needs; fewer skips the date. At least k+2 are always needed for k characteristics, which is also the default.
- `Standardize`: replace each characteristic by its z-score over the date's usable stocks (sample standard deviation) before regressing, so the coefficients are per one standard deviation.

**Result (`FamaMacBethResult`)**

- `Intercept`, `InterceptStdErr`, `InterceptTValue`, `InterceptPValue`: the mean daily intercept and its test.
- `Names`, `Coefs`, `StdErrs`, `TValues`, `PValues`: per characteristic, in the order of `charCols`, the mean daily coefficient and its test.
- `Daily`: one row per estimated date, with columns `date`, `intercept`, one per characteristic under the name it was given, `r2` and `count` (stocks regressed). A date whose returns are all equal has `r2` `NaN`.
- `MeanR2`: the mean of the finite daily R².
- `Lag`: the lag used, after any automatic choice. `Days`: the number of estimated dates, `T`.
- `Skipped`: the dates left out and why.

The standard errors equal Python's `linearmodels.FamaMacBeth(...).fit(cov_type="kernel", kernel="bartlett", bandwidth=lag, debiased=False)`, and with `NoNeweyWest` `cov_type="unadjusted", debiased=False`: Bartlett weights `1 - j/(lag+1)` and no small-sample factor. `debiased=True` divides the variance by `T-1` instead of `T`. The p values are two-sided from the t distribution with `T-1` degrees of freedom, as `stats.NeweyWestMeanTest` reports them; linearmodels uses the normal distribution with `debiased=False`. Its automatic bandwidth is a data-driven choice, not `stats.NeweyWestLag`, so pass the lag explicitly to compare.

```go
res, err := quant.FamaMacBeth(panel, insyra.Name("date"), insyra.Name("ret_next"),
    []any{insyra.Name("momentum"), insyra.Name("size"), insyra.Name("bias")},
    quant.FamaMacBethOptions{Standardize: true})
for i, name := range res.Names {
    fmt.Printf("%s: %.4f (t = %.2f)\n", name, res.Coefs[i], res.TValues[i])
}
```

---

## Sharpe Ratio Comparison

### SharpeDifferenceTest

```go
func SharpeDifferenceTest(a, b insyra.IDataList, riskFree float64) (*SharpeDifferenceResult, error)
```

Tests whether two return series over the same periods have the same Sharpe ratio, with the Jobson-Korkie (1981) statistic as corrected by Memmel (2003). `riskFree` is the per-period risk-free rate subtracted from both. The result holds the per-period (not annualized) `SharpeA` and `SharpeB`, `Difference`, `Z`, and the p-values `PValue` (two-tailed), `PValueGreater` (H1: A is higher) and `PValueLess`, all from the standard normal distribution.

It is a closed formula, cheap enough for thousands of series. It assumes roughly normal, uncorrelated returns; with fat tails or serial correlation it rejects too often, and a HAC or bootstrap test (Ledoit and Wolf 2008) is more reliable, which this package does not have yet. A series with no variance, such as a strategy that never entered, returns `ErrSharpeUndefined`. At least 3 observations of the same length are needed. When several series are tested, correct the p-values with `stats.AdjustPValues`.

---

## Portfolio Optimization

The other tools here judge a strategy that already exists. This one decides the holding: given per-period returns for several assets, what fraction of capital belongs in each? `OptimizePortfolio` answers that in the mean-variance sense (Markowitz) — the portfolio with the least variance, the least variance at a chosen expected return, or the best per-period Sharpe ratio.

The solver is pure Go, so no Python or external optimizer is involved. By default the weights sum to 1 and each one sits in its own interval. A rebalance adds the holdings it starts from, a cost per unit traded and a turnover limit; a long-short book changes the budget and caps the gross, long and short exposure; and linear equalities make the book neutral to industries or factors. Cardinality constraints (at most k holdings) are not expressible.

### Types

```go
type PortfolioObjective int

const (
    MinimumVariance PortfolioObjective = iota // minimize w'Σw            (zero value)
    TargetReturn                              // minimize w'Σw s.t. μ'w = TargetReturn
    MaximumSharpe                             // maximize (μ'w − rf)/√(w'Σw)
    MaximumUtility                            // maximize μ'w − λ·w'Σw − Σ cᵢ|wᵢ − w0ᵢ|
)

type PortfolioConfig struct {
    Objective     PortfolioObjective
    TargetReturn  float64   // per-period; used only by TargetReturn
    RiskFreeRate  float64   // per period; used by MaximumSharpe and to report SharpeRatio
    MinWeight     []float64 // per asset, column order; nil means 0 for every asset
    MaxWeight     []float64 // per asset, column order; nil means 1 for every asset
    Tolerance     float64   // stopping threshold; default 1e-10
    MaxIterations int       // default 10000 (projected gradient) or 200 (interior point)

    // Rebalancing; the zero values change nothing.
    RiskAversion        float64            // λ; required by MaximumUtility, refused elsewhere
    CurrentWeights      []float64          // w0, holdings before the trade; nil means cash
    TransactionCostRate []float64          // cᵢ, cost per unit of weight traded; MaximumUtility only
    MaxTurnover         *float64           // Σ|w − w0| ≤ limit; nil means no limit
    NetExposure         *float64           // Σw; nil means 1
    MaxGrossExposure    *float64           // Σ|w| ≤ limit
    MaxLongExposure     *float64           // sum of the positive weights ≤ limit
    MaxShortExposure    *float64           // sum of |negative weights| ≤ limit
    Equalities          []LinearConstraint // Coefficients·w = Value, one row each
}

type LinearConstraint struct {
    Coefficients []float64 // one per asset, column order
    Value        float64
}

type PortfolioResult struct {
    Weights         []float64 // sums to NetExposure, meets every constraint, in column order
    AssetNames      []string  // same order as Weights
    ExpectedReturn  float64   // μ'w, per period, before transaction costs
    Variance        float64   // w'Σw, per period
    Volatility      float64   // √Variance, per period
    SharpeRatio     float64   // (ExpectedReturn − NetExposure·RiskFreeRate) / Volatility, per period
    Turnover        float64   // Σ|w − w0|
    TransactionCost float64   // Σ cᵢ|wᵢ − w0ᵢ|
    GrossExposure   float64   // Σ|w|
    LongExposure    float64   // sum of the positive weights
    ShortExposure   float64   // sum of |negative weights|
    Iterations      int
    Converged       bool
}

func (r *PortfolioResult) Weight(name string) (float64, bool)
```

### OptimizePortfolio

```go
func OptimizePortfolio(returns insyra.IDataTable, cfg PortfolioConfig) (*PortfolioResult, error)
```

`returns` is one column per asset and one row per period, already aligned — merge your price tables on the date and take `PctChangeCol(..., 1).ClearNils()` on each before calling. Expected returns are the column means and Σ is the sample covariance with the `n−1` denominator, the same convention as `DataList.Var`.

**Bounds.** The default box is `[0, 1]` per asset: long-only, no leverage. A short position requires an explicit negative `MinWeight` — the package will not infer it. Bounds must be feasible: `Σ MinWeight ≤ 1 ≤ Σ MaxWeight`, and `MinWeight[i] ≤ MaxWeight[i]`.

**Objectives.** `MinimumVariance` ignores the expected returns entirely, which is why it is the usual choice when you distrust your return forecasts. `TargetReturn` adds `μ'w = TargetReturn` and fails before iterating if that target is outside the range the constraints allow. `MaximumSharpe` searches along the efficient frontier for the best `(μ'w − RiskFreeRate) / √(w'Σw)`. `MaximumUtility` maximizes `μ'w − RiskAversion·w'Σw`, less the cost of the trade when `TransactionCostRate` is set; it is the objective a cost belongs in, because the cost is in return units like `μ'w`. This is the utility skfolio calls `MAXIMIZE_UTILITY`; PyPortfolioOpt writes it with `½·λ`, so its `risk_aversion` is twice this `RiskAversion`. λ does not change with the return frequency, but it does with the units: returns in percent need a λ a hundred times smaller than the same returns as fractions.

### OptimizePortfolioMoments

```go
func OptimizePortfolioMoments(mean []float64, cov [][]float64, names []string, cfg PortfolioConfig) (*PortfolioResult, error)
```

The same solver on moments you supply, which is the seam for shrinkage estimators, factor-model covariances, and return forecasts. `names` may be `nil`, in which case assets are named `"1"`, `"2"`, and so on. `cov` must be square, symmetric, and positive semidefinite — a matrix that is not is refused rather than sent into a non-convex problem. This is also the recommended entry point when assets are highly correlated: a shrunk covariance converges far better than a near-singular sample one.

### EfficientFrontier

```go
func EfficientFrontier(returns insyra.IDataTable, points int, cfg PortfolioConfig) ([]PortfolioResult, error)
```

`points` target-return solves spread evenly between the minimum-variance portfolio's expected return and the largest return attainable under the constraints, returned in increasing `ExpectedReturn`. `cfg.Objective` and `cfg.TargetReturn` are ignored; the bounds, the rebalancing limits, the tolerance and the risk-free rate are used. `RiskAversion` and `TransactionCostRate` belong to `MaximumUtility` and must be left unset. `points` below 2 is an error.

### Rebalancing, costs and exposure

A strategy that rebalances already holds a portfolio, and moving away from it costs money. Set `CurrentWeights` to what the portfolio holds just before the trade: last period's weights after that period's returns have moved them, which are not last period's targets. `nil` means starting from cash.

- **Costs.** `TransactionCostRate[i]` is the cost of trading one unit of weight in asset `i`, and `MaximumUtility` subtracts `Σ cᵢ|wᵢ − w0ᵢ|` from the utility, so a trade is made only when its expected gain pays for it (the linear cost model of PyPortfolioOpt's `transaction_cost` and skfolio's `transaction_costs`). The cost is in the same per-period units as the returns. A one-off cost is usually spread over the periods you expect to hold the position: with monthly returns, a 0.3% one-way cost on a position held about a year is roughly `0.003 / 12`. How far to spread it is a judgement about how much you dislike trading, and Boyd et al. (2017, §4.7) treat it as exactly that. A cost that differs between buying and selling, such as Taiwan's sell-side transaction tax, is approximated by its average one-way rate. `ExpectedReturn` does not subtract the cost; `TransactionCost` reports it separately.
- **Turnover.** `MaxTurnover` caps `Σ|wᵢ − w0ᵢ|`, counted on both sides: selling everything and buying a new portfolio is 2. It works with every objective except `MaximumSharpe`. `new(0.0)` keeps `CurrentWeights`, which then have to meet every other constraint. Starting from cash with `NetExposure` 1 needs a turnover of at least 1, and a smaller limit is refused before solving.
- **Budget and leverage.** `NetExposure` is `Σw`: 1 by default, 0 for a dollar-neutral book. A budget other than 1 needs shorts, and `MinWeight` left `nil` is refused, since it would allow none. `MaxGrossExposure` caps `Σ|w|`, `MaxLongExposure` the sum of the long weights and `MaxShortExposure` the sum of the short ones, written as a positive number. A 130/30 fund is `NetExposure` 1 with `MaxLongExposure` 1.3 and `MaxShortExposure` 0.3. Gross exposure can only be capped, not fixed: the set of portfolios with `Σ|w|` exactly 1 is not convex, so no solver could promise its best one. cvxportfolio and skfolio offer the same caps and no equality.
- **Neutrality.** Each `LinearConstraint` adds `Coefficients·w = Value`. An industry-neutral book has one row per industry, 1 for its stocks and 0 elsewhere, with `Value` 0; a market-neutral one adds the betas with `Value` 0. A row the others already imply, such as the last industry of a set that covers every stock in a dollar-neutral book, is dropped. Rows that contradict each other are an error.
- **Cash.** There is no cash asset. When `Σw` differs from `Σ w0`, the difference goes to or comes from cash at no cost.

`SharpeRatio` subtracts the risk-free return of the capital actually invested, `NetExposure · RiskFreeRate`, which is the usual formula for a fully invested portfolio and `μ'w / σ` for a dollar-neutral one.

A Taiwanese monthly rebalance with a cost and a turnover limit:

```go
cost := make([]float64, len(held))
for i := range cost {
    cost[i] = 0.003425 / 12 // a 0.685% round trip, half of it each way, spread over a year
}
res, err := quant.OptimizePortfolio(monthlyReturns, quant.PortfolioConfig{
    Objective:           quant.MaximumUtility,
    RiskAversion:        3,
    CurrentWeights:      held, // this month's holdings after last month's returns
    TransactionCostRate: cost,
    MaxTurnover:         new(0.4),
})
if err != nil {
    return err
}
fmt.Println(res.Turnover, res.TransactionCost)
```

A dollar-neutral, industry-neutral and beta-neutral long-short book:

```go
res, err := quant.OptimizePortfolioMoments(mu, sigma, names, quant.PortfolioConfig{
    Objective:        quant.MaximumUtility,
    RiskAversion:     5,
    NetExposure:      new(0.0),
    MaxGrossExposure: new(1.0),
    MinWeight:        lower, // -0.05 for every stock
    MaxWeight:        upper, // 0.05 for every stock
    Equalities: []quant.LinearConstraint{
        {Coefficients: semis, Value: 0}, // 1 for the semiconductor stocks, 0 elsewhere
        {Coefficients: banks, Value: 0},
        {Coefficients: betas, Value: 0},
    },
})
```

A cap based on average daily traded value, such as at most 1% of it, needs no field of its own: convert it to a weight per asset and pass it as `MaxWeight`.

### How it is solved, and what `Converged` means

Without the rebalancing fields: accelerated projected gradient on the convex quadratic, with an exact Euclidean projection onto `{w : Σw = 1, lo ≤ w ≤ hi}` found by bisecting a single scalar. The step size comes from the largest eigenvalue of Σ by power iteration, momentum restarts whenever the extrapolated step turns back on itself, and the target-return equality is carried by an augmented Lagrangian on top of the same projection. Maximum Sharpe is a golden-section search over target returns, which works because Sharpe is unimodal along the frontier.

`MaximumUtility`, a cost, a turnover or exposure limit, a budget other than 1 or an equality goes to a primal-dual interior-point method instead: Mehrotra's predictor-corrector (Nocedal and Wright, *Numerical Optimization*, 2006, §16.6). The absolute values become extra variables, one per asset for the trade and one each for the long and short part of a weight, and the Newton system is reduced back to one row per asset, so 500 assets with every limit at once solve in a fraction of a second. Fields that change nothing, such as `NetExposure` 1 or `CurrentWeights` with no cost or limit, keep the projected gradient and the same weights as before. A target return at the very end of the attainable range is moved inside it by 1e-10 of the range, because the solver needs some room on either side of the constraint. The rebalancing results agree with cvxpy (Clarabel) to about 1e-11 on the utility.

`Converged` reports whether the projected-gradient step, or the interior-point method's relative residuals and duality gap, fell below `Tolerance` before `MaxIterations`. **Reaching the iteration cap is not an error**: the best weights found are returned with `Converged: false`, so a nearly singular covariance degrades into a slower, flagged answer rather than a failure. When the interior-point method stops short, a second solve with only the constraints checks that some portfolio meets them all; when none does, the call returns an error instead. A non-finite `TargetReturn` or `RiskFreeRate` is an error too. Always check the flag before trusting weights from strongly correlated assets.

### Per-period Sharpe

`PortfolioResult.SharpeRatio` is per period, like `ExpectedReturn` and `Volatility` and like every input. Multiply by `√periodsPerYear` to annualize — `SharpeRatio * math.Sqrt(252)` for daily data. This is deliberately *not* the convention of the standalone `SharpeRatio` function, which annualizes for you.

### Not covered

Linear inequalities other than the limits above (a sector cap, for example), maximum Sharpe under the rebalancing constraints, cardinality limits, Black–Litterman and shrinkage estimators are out of scope. The moments entry point is the seam for estimator work: compute μ and Σ however you like and pass them in.

---

## Usage Examples

### Headline performance metrics

```go
package main

import (
    "fmt"

    "github.com/HazelnutParadise/insyra"
    "github.com/HazelnutParadise/insyra/quant"
)

func main() {
    returns := insyra.NewDataList(0.012, -0.004, 0.008, 0.0, 0.015, -0.009)
    equity  := insyra.NewDataList(100.0, 101.2, 100.8, 101.6, 101.6, 103.1, 102.2)

    sharpe, _ := quant.SharpeRatio(returns, 0, 252) // annualized, daily
    mdd, _    := quant.MaxDrawdown(equity)
    cagr, _   := quant.AnnualizedReturn(equity, 30) // 30 calendar days

    fmt.Printf("Sharpe=%.3f  MaxDD=%.2f%%  CAGR=%.2f%%\n", sharpe, mdd*100, cagr*100)
}
```

Already have a column in a `DataTable`? Pass it straight in: `quant.SharpeRatio(dt.GetColByName("returns"), 0, 252)`.

### Option pricing and implied volatility from a datafetch chain

`datafetch` returns calls and puts as `DataTable`s. Select a row from a chain,
read its `strike` and `lastPrice`, and pass the underlying spot and time to
expiry to `quant.ImpliedVolatility`:

```go
yf, err := datafetch.YFinance(datafetch.YFinanceConfig{})
if err != nil { log.Fatal(err) }
chain, err := yf.Ticker("AAPL").OptionChain("2026-12-18")
if err != nil { log.Fatal(err) }

// Choose a row from chain.Calls or chain.Puts after inspecting the table.
// These values are the selected row's strike and lastPrice columns.
strike := 200.0
lastPrice := 12.50
optionType := quant.OptionCall
iv, err := quant.ImpliedVolatility(lastPrice, quant.BSInput{
    Spot: 195.0, Strike: strike, Rate: 0.04, DividendYield: 0.00,
    TimeToExpiry: 0.5, Type: optionType,
})
if err != nil { log.Fatal(err) }
fmt.Printf("implied volatility = %.2f%%\n", iv*100)
_ = chain // use its Calls/Puts table to supply strike and lastPrice
```

### Risk report

```go
var95, _ := quant.ValueAtRisk(returns, 0.95, quant.VaRHistorical)
cvar95, _ := quant.ConditionalValueAtRisk(returns, 0.95, quant.VaRHistorical)
sortino, _ := quant.SortinoRatio(returns, 0, 252)
calmar, _ := quant.CalmarRatio(equity, 30)
drawdowns, _ := quant.DrawdownSeries(equity)

fmt.Printf("VaR95=%.2f%% CVaR95=%.2f%% Sortino=%.3f Calmar=%.3f\n",
    var95*100, cvar95*100, sortino, calmar)
_ = drawdowns // chart one value per equity period when needed
```

`ValueAtRisk` and `ConditionalValueAtRisk` are per-period tail measures. `SortinoRatio` and `CalmarRatio` annualize according to their explicit period or calendar-day arguments.

### Beta of a stock against its index

`Beta` expects returns, so align the two price tables on their date first. An inner merge avoids inventing returns for dates that appear in only one table:

```go
// Each table has a Date column and an adjusted price column. For Taiwan stocks
// that is datafetch's DailyPricesAdjusted "AdjClose"; for Yahoo Finance it is
// "Adj Close". When both tables use the same price column name, the merged table
// keeps the left table's column as "AdjClose" and renames the right one
// "AdjClose_other".
aligned, err := assetPrices.Merge(indexPrices,
    insyra.MergeDirectionHorizontal, insyra.MergeModeInner, "Date")
if err != nil {
    log.Fatal(err)
}

assetReturns := aligned.PctChangeCol(insyra.Name("AdjClose"), 1).ClearNils()       // asset
marketReturns := aligned.PctChangeCol(insyra.Name("AdjClose_other"), 1).ClearNils() // index
beta, err := quant.Beta(assetReturns, marketReturns)
if err != nil {
    log.Fatal(err)
}
fmt.Printf("market beta = %.3f\n", beta)
```

Use adjusted prices, not raw closes. On an ex-dividend or ex-rights day the quoted price drops by the distribution without any loss to the holder, so a raw `Close` series records a fake loss on every ex-date and biases beta, CAPM alpha, VaR, and factor exposures. The date window and return frequency also change beta, so compare assets with the same dates and sampling interval. See the `CAPM` section above for alpha and standard errors.

### Three-factor attribution

The factor columns below are already aligned with the asset returns. `Mkt-RF` is the market excess return, so it is passed unchanged; `riskFreeRate` is subtracted from the asset only:

```go
factors := insyra.NewDataTable(
    aligned.GetColByName("Mkt-RF"), aligned.GetColByName("SMB"), aligned.GetColByName("HML"),
).SetColNames([]string{"MKT", "SMB", "HML"})

model, err := quant.FactorModel(assetReturns, factors, dailyRiskFreeRate)
if err != nil {
    log.Fatal(err)
}
smbExposure, _ := model.Exposure("SMB")
fmt.Printf("alpha = %.4f, SMB exposure = %.3f\n", model.Alpha, smbExposure)

// The same model with Newey-West standard errors and an automatic lag.
hac, err := quant.FactorModel(assetReturns, factors, dailyRiskFreeRate,
    quant.FactorModelOptions{CovType: stats.CovHAC})
if err != nil {
    log.Fatal(err)
}
fmt.Printf("alpha t = %.2f (OLS) vs %.2f (HAC, lag %d)\n", model.AlphaTValue, hac.AlphaTValue, hac.Lag)
```

### Deflated Sharpe Ratio after a parameter search

```go
// Suppose you tried 40 configurations and recorded each one's per-period
// (non-annualized) Sharpe in an IDataList. The best config is `best`.
trialSharpes := collectPerPeriodSharpes() // insyra.IDataList, length 40
best := bestReturns                       // insyra.IDataList, the selected config's returns

observedSR, _ := quant.SharpeRatio(best, 0, 1)   // per-period (periodsPerYear=1)
skew, kurt := momentsOf(best)                    // skewness, non-excess kurtosis

dsr, err := quant.DeflatedSharpeRatio(observedSR, best.Len(), skew, kurt, trialSharpes)
if err != nil {
    log.Fatal(err)
}
fmt.Printf("DSR = %.3f (>0.95 ≈ survives deflation)\n", dsr)
```

### Probability of Backtest Overfitting

```go
// perf: a DataTable whose column j is strategy j and row i is period i.
pbo, err := quant.PBO(perf, 16)
if err != nil {
    log.Fatal(err)
}
fmt.Printf("PBO = %.1f%%\n", pbo*100) // high → in-sample winners fail out-of-sample
```

### Does the best strategy beat the index?

```go
// perf: one column of daily returns per strategy tried; index: the index's daily returns.
spa, err := quant.SPATest(perf, quant.DataSnoopingOptions{
    Benchmark:    index,
    Replications: 5000,
    BlockSize:    10,
    Seed:         1,
})
if err != nil {
    log.Fatal(err)
}
fmt.Printf("best %s, SPA p = %.3f (lower %.3f, upper %.3f)\n",
    spa.BestName, spa.PValueConsistent, spa.PValueLower, spa.PValueUpper)
```

### Walk-forward validation

```go
prices := loadDailyReturns() // []float64, length n
n := len(prices)

res, err := quant.WalkForward(n,
    quant.WalkForwardConfig{TrainSize: 252, TestSize: 63}, // ~1y train, ~1q test, rolling
    func(trainStart, trainEnd int) int {
        // Pick a parameter (e.g. a lookback) on the in-sample slice.
        return bestLookback(prices[trainStart:trainEnd])
    },
    func(lookback, testStart, testEnd int) []float64 {
        // Apply it out-of-sample; return one return per OOS period.
        return runStrategy(prices[testStart:testEnd], lookback)
    },
)
if err != nil {
    log.Fatal(err)
}

oosSharpe, _ := res.Sharpe(0, 252)
oosMDD, _    := res.MaxDrawdown()
fmt.Printf("OOS Sharpe=%.3f  OOS MaxDD=%.2f%%  folds=%d\n",
    oosSharpe, oosMDD*100, len(res.Folds))
```

### Probabilistic forecast (fan chart)

```go
// returns: an IDataList of historical daily returns, typically from a backtest.
res, err := quant.BlockBootstrap(returns, quant.BootstrapConfig{
    Horizon:   252,  // one trading year
    BlockSize: 20,   // keep ~a month of serial structure per block
    Paths:     5000,
    Seed:      42,   // reproducible, auditable
})
if err != nil {
    log.Fatal(err)
}

bands, err := quant.PercentileBands(res.Equity, []float64{5, 25, 50, 75, 95})
if err != nil {
    log.Fatal(err)
}
last := len(bands[0]) - 1
fmt.Printf("after 1y: p5=%.2f  median=%.2f  p95=%.2f (×start equity)\n",
    bands[0][last], bands[2][last], bands[4][last])

// Anything else is a few lines over the paths:
losses := 0
for _, eq := range res.Equity {
    if eq[len(eq)-1] < 1 {
        losses++
    }
}
fmt.Printf("P(loss) = %.1f%%\n", 100*float64(losses)/float64(len(res.Equity)))
```

### Long-only minimum variance and the frontier

```go
package main

import (
    "fmt"
    "math"

    "github.com/HazelnutParadise/insyra"
    "github.com/HazelnutParadise/insyra/quant"
)

func main() {
    // One column per asset, one row per period, already aligned.
    a := insyra.NewDataList(0.012, -0.004, 0.009, 0.001, -0.006, 0.014, 0.003, -0.002)
    b := insyra.NewDataList(0.002, 0.001, -0.001, 0.003, 0.002, -0.002, 0.004, 0.001)
    c := insyra.NewDataList(-0.008, 0.018, 0.004, -0.010, 0.024, 0.003, -0.004, 0.013)
    a.SetName("EQUITY")
    b.SetName("BOND")
    c.SetName("GOLD")
    returns := insyra.NewDataTable(a, b, c)

    best, err := quant.OptimizePortfolio(returns, quant.PortfolioConfig{
        Objective: quant.MinimumVariance,
    })
    if err != nil {
        panic(err)
    }
    if !best.Converged {
        fmt.Printf("warning: stopped after %d iterations\n", best.Iterations)
    }
    for i, name := range best.AssetNames {
        fmt.Printf("%-7s %6.2f%%\n", name, 100*best.Weights[i])
    }
    fmt.Printf("annualized volatility %.2f%%\n", 100*best.Volatility*math.Sqrt(252))

    // Cap any single holding at 40% and walk the frontier.
    frontier, err := quant.EfficientFrontier(returns, 20, quant.PortfolioConfig{
        MaxWeight: []float64{0.4, 0.4, 0.4},
    })
    if err != nil {
        panic(err)
    }
    lowest, highest := frontier[0], frontier[len(frontier)-1]
    fmt.Printf("frontier spans return %+.5f to %+.5f, volatility %.5f to %.5f\n",
        lowest.ExpectedReturn, highest.ExpectedReturn, lowest.Volatility, highest.Volatility)
}
```

`Weight` looks a holding up by column name, which survives a reordering of the table:

```go
gold, ok := best.Weight("GOLD")
```

---

## Error Handling

All exported functions return `(value, error)` and surface validation problems through the second return value. Common error sources:

- **`SharpeRatio`** — nil or unreadable `returns` (non-numeric, NaN, Inf — the error names the series and row), fewer than 2 returns, non-positive `periodsPerYear`, zero volatility
- **`MaxDrawdown`** — nil, empty, or unreadable `equity` (the error names the series and row)
- **`AnnualizedReturn`** — nil or unreadable `equity` (the error names the series and row), fewer than 2 points, non-positive `days`, non-positive first/last value
- **`ProbabilisticSharpeRatio`** — `n < 2`, non-positive variance term (extreme skew/kurtosis)
- **`ExpectedMaxSharpe`** — negative `sharpeVariance`
- **`DeflatedSharpeRatio`** — nil, empty, or unreadable `trialSharpes` (the error names the series and row), or any downstream error
- **`PBO`** — empty matrix, an unreadable cell (the error names the zero-based `column <j>` and the one-based row), columns of unequal length, fewer than 2 strategies, odd/non-positive `nSplits`, `nSplits > T`
- **`RealityCheck`**, **`SPATest`** — nil table, no columns, fewer than 3 rows, an unreadable cell (named with its column and row index), `Replications < 1`, `BlockSize` outside `[1, T/2]`, an unknown `Scheme`, a benchmark of the wrong length or a nil list, a column mean over the benchmark or a resampled mean that is not finite; `SPATest` also refuses a column with no variance relative to the benchmark (constant or rounding-noise `ω²`)
- **`WalkForward`** — non-positive `n`/`TrainSize`/`TestSize`, `TrainSize >= n`, nil callback
- **`BlockBootstrap`** — empty or unreadable `returns` (non-numeric, NaN, Inf — the error names the row), non-positive `Horizon`/`Paths`, `BlockSize < 1`, `BlockSize > len(returns)`
- **`PercentileBands`** — empty or ragged `paths`, empty `percentiles`, a percentile outside `[0, 100]`
- **`Beta`** — nil input, unequal lengths, fewer than 3 returns, zero benchmark variance, or an unreadable/non-finite cell named with its series and row
- **`CAPM`** — the same input and benchmark validation as `Beta`; `riskFreeRate` is per period
- **`FactorModel`** — nil input, no factor columns, unequal asset/factor lengths, fewer than `k+2` observations, unreadable/non-finite cells named with the factor and row, collinear factors, more than one `FactorModelOptions`, an unknown covariance type, or a HAC lag that is negative or not smaller than n
- **`BlackScholes`** — non-positive Spot, Strike, or Volatility; negative TimeToExpiry; non-finite inputs; or an unknown option Type
- **`ImpliedVolatility`** — non-finite price, zero TimeToExpiry, a price outside the option's named lower or upper bound, or failure to converge within 200 iterations
- **`ValueAtRisk`** — fewer than 2 returns, confidence outside `(0, 1)`, unknown method, or an unreadable/non-finite return named with its row
- **`ConditionalValueAtRisk`** — the same return, confidence, and method validation as `ValueAtRisk`
- **`SortinoRatio`** — fewer than 2 returns, non-positive periods per year, zero downside deviation, or an unreadable/non-finite return
- **`CalmarRatio`** — invalid annualized-return input, zero maximum drawdown, or an unreadable/non-finite equity point
- **`InformationRatio`** — unequal lengths, fewer than 2 observations, non-positive periods per year, zero tracking error, or an unreadable/non-finite cell
- **`DrawdownSeries`** — empty equity or an unreadable/non-finite equity point; non-positive running peaks are represented as `nil`
- **`OptimizePortfolio`** — `nil` table, fewer than 2 asset columns, columns of unequal length, fewer observations than assets plus one, an unreadable/non-finite cell named with its column and one-based row, `MinWeight`/`MaxWeight` of the wrong length or with `MinWeight[i] > MaxWeight[i]`, infeasible bounds (`Σ MinWeight > 1` or `Σ MaxWeight < 1`), a `TargetReturn` outside the attainable range (the error reports that range), or an unknown `Objective`. Hitting `MaxIterations` is **not** an error — it returns `Converged: false`
- **`OptimizePortfolioMoments`** — everything above, plus a `cov` that is not square, disagrees with `mean` in length, holds a non-finite value, is not symmetric, or is not positive semidefinite (the error reports the smallest eigenvalue), and a non-`nil` `names` of the wrong length
- **`EfficientFrontier`** — `points < 2`, plus every `OptimizePortfolio` error

The package never logs warnings on its own and never panics from valid input — it follows the same error-first contract as [`stats`](./stats.md) and [`finance`](./finance.md).

---

## Related Packages

- [`stats`](./stats.md): `NormCDF` / `NormPPF` (used internally by the overfitting diagnostics), plus skewness/kurtosis, hypothesis tests, and `LinearRegression` when you need p-values or confidence intervals for market exposure
- [`DataList.Percentile`](./DataList.md): the same R type-7 quantile `PercentileBands` uses, for one-off percentiles of a single series
- [`finance`](./finance.md): high-precision TVM, NPV/IRR, bonds — use it for exact cashflow/loan math rather than return-series analytics
- [`insyra`](../README.md): `DataList` / `DataTable` core types — the input types for the performance and overfitting functions. Build a `DataList` from raw numbers with `insyra.NewDataList(vals...)`.
