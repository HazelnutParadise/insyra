# Proposal: ta-periods-above-talib-limit

## Why

`ta-talib-go` computes nine indicators with TA-Lib's Go module, which refuses a period above 100,000 (10,000 for `Bollinger`) and a series longer than 100,000,001 rows. `dev` returned values for those, so the errors are a breaking change on this line.

## What Changes

- What TA-Lib refuses is computed from the definitions in `quant/ta/plain.go`, as before `ta-talib-go`, and no longer returns an error.
- Everything TA-Lib accepts is still computed by TA-Lib.

## Capabilities

### Modified Capabilities

- `quant-technical-indicators`: a period above TA-Lib's limit returns values instead of an error.

## Impact

`quant/ta`, `Docs/quant-ta.md`, both CHANGELOGs. Milestone: #770 on `dev`. Waits for nothing once #771 is merged.
