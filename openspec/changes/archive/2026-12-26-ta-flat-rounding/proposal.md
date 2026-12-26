## Why

Two `quant/ta` results depend on the last digit of a `float64` (#770). `ta.MFI` compares typical prices `(h + l + c) / 3` exactly, so two rows with the same total in a different order can count as a move. `ta.StochRSI` takes the high-low range of an RSI that is flat except for rounding, and stretches that residue to 0..100 while the price stands still.

## What Changes

- A difference of two values that is within `1e-14 × (|a| + |b|)` of zero counts as zero. This is TA-Lib's `TA_IS_ZERO_SCALED` (`src/ta_func/ta_utility.h`), which TA-Lib's MFI and stochastics use for the same purpose.
- `ta.MFI` puts the flow of an unchanged typical price on neither side.
- `ta.StochRSI` counts a window whose RSI range is such a residue as flat, which the documentation already defines as 50.

## Impact

- Affected specs: `ta-money-flow-and-volume-profile`, `ta-oscillators`
- Affected code: `quant/ta/indicators.go`, `quant/ta/money_flow.go`, `quant/ta/oscillators.go`
- Results change only on rows where the old code counted a rounding residue as a move.
