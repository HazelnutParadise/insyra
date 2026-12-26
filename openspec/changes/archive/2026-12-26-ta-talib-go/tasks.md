# Tasks

- [x] Tests first: an unchanged typical price adds no flow (`TestMFICountsNoFlowWhenTheTypicalPriceStays`, `TestCCIUnmovedTypicalPriceIsNaN`), a window without flow is NaN (`TestMFIWithoutFlowIsNaN`), StochRSI is 50 on a price that stands still (`TestStochRSIIsFiftyWhileThePriceStandsStill`), a period above the limit (`TestPeriodAboveTALibsLimit`).
- [x] Compute the indicators TA-Lib defines through `quant/ta/talib.go`.
- [x] `Docs/quant-ta.md` and entries in both CHANGELOGs.
- [x] `gofmt`, `golangci-lint run ./quant/...`, `go test ./quant/... -race`, `openspec validate --specs --strict` pass.
