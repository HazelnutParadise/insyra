## 1. Implementation

- [x] 1.1 Read `TWTCAU`, `TWTB8U` and `TWTAUU` through one reader shared with `TWT49U`
- [x] 1.2 Ask `TWTAUU` from 2011-01-01 at the earliest, de-duplicate repeated events, drop a TWT49U row covered by a same-day capital reduction
- [x] 1.3 Fixture tests for a split, a par value change with a dividend, a repeated reduction with the 2011 floor, and a reduction with a same-day dividend
- [x] 1.4 `Docs/datafetch.md` and both changelogs
