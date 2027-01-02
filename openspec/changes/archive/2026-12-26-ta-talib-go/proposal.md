# Proposal: ta-talib-go

## Why

`ta.MFI` compares typical prices as float64 sums. The same high, low and close in another order can add up to another float64, so a row that did not move puts its whole money flow on one side. `ta.StochRSI` divides by the range of the RSI, which on a price that stands still is only rounding, so it jumps between 0 and 100 where the documentation says 50.

## What Changes

- The indicators whose definition is TA-Lib's are computed by TA-Lib's Go module, `ta-lib.github.io/go`: `SMA`, `EMA`, `Bollinger`, `TrueRange`, `ATR`, Wilder's `RSI`, `CCI`, `MFI` and `AccumulationDistribution`, and through them the indicators built on them.
- A typical price or an RSI that differs only by rounding counts as unchanged.
- What this package defines differently from TA-Lib stays: NaN for an undefined window, 50 for a flat stochastic, MACD and K shown before their signal line.
- `UltimateOscillator` keeps its own code: its value for a window without range is specified here.
- With negative prices, `MFI` is 0 for a window whose total flow is not positive.
- A period above TA-Lib's limit is an error once the series is long enough to fill it.

## Capabilities

### Modified Capabilities

- `ta-money-flow-and-volume-profile`: an unchanged typical price adds no money flow.
- `ta-oscillators`: StochRSI is 50 while the price stands still.
- `quant-technical-indicators`: a period above TA-Lib's limit is refused.

## Impact

`quant/ta`, `go.mod`, `go.sum`, `Docs/quant-ta.md`, both CHANGELOGs. The other results stay the same up to rounding.
