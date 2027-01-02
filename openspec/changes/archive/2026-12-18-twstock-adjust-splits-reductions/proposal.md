## Why

`DailyPricesAdjusted` builds its factor only from the ex-rights/ex-dividend table (`TWT49U`). TWSE publishes ETF splits and reverse splits (`TWTCAU`), par value changes (`TWTB8U`) and capital reductions (`TWTAUU`) in other tables, so those events are never applied. 0050's one-for-four split on 2025-06-18 shows as a 75% drop in `AdjClose` (#765).

## What Changes

- `DailyPricesAdjusted` reads all four tables and applies every event's resume reference price / pre-halt close, the rule ex-rights already used.
- `TWTAUU` is asked from 2011-01-01 at the earliest, because the exchange refuses an earlier start. A reduction listed twice is applied once. A TWT49U row on the same day and code as a capital reduction is dropped, because the reduction's reference price already takes off that day's dividend.
- `ExRights` is unchanged and still returns only `TWT49U`.

## Impact

- Affected spec: `datafetch-twstock-adjusted`
- Affected code: `datafetch/twstock.go`, `datafetch/twstock_parse.go`, `Docs/datafetch.md`
- Behaviour change: `AdjFactor` and the adjusted prices change for any code with one of these events in range. One extra request per table per year of range.
