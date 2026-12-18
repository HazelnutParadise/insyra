## MODIFIED Requirements

### Requirement: Backward-adjusted daily prices

`twStock` SHALL 提供 `DailyPricesAdjusted(code string, from, to time.Time, market TWMarket) (*insyra.DataTable, error)`，輸出 SHALL 含 `DailyPrices` 的全部欄位，再加 `AdjFactor`、`AdjOpen`、`AdjHigh`、`AdjLow`、`AdjClose`（`float64`，原價為 nil 時對應調整價亦為 nil）。調整 SHALL 為向後調整：對區間內該檔股票的每個調整事件日 `d`（見 Adjustment events beyond ex-rights），所有 `Date < d` 的列 SHALL 乘上該事件的因子；多個事件的因子 SHALL 累乘；最後一個事件日當天及之後的列 `AdjFactor == 1`。區間內沒有事件時，調整價 SHALL 等於原價。`to` 之後的事件不納入。

#### Scenario: One ex-dividend day scales earlier bars

- **WHEN** fixture 提供 2330 在 2026-08-15 的日線與一筆 2026-08-15 除息（`PrevClose 100`、`RefPrice 98`）
- **THEN** 2026-08-15 之前的列 `AdjFactor == 0.98`、`AdjClose == Close × 0.98`，2026-08-15 起 `AdjFactor == 1`、`AdjClose == Close`

#### Scenario: Two ex-dates compound

- **WHEN** 區間內有兩個除權息日，因子分別為 0.98 與 0.95
- **THEN** 第一個除權息日之前的列 `AdjFactor == 0.98 × 0.95`，兩日之間為 0.95，第二日起為 1

#### Scenario: No ex-date leaves prices unchanged

- **WHEN** 區間內四張事件表都沒有該 `Code` 的列
- **THEN** 每列 `AdjFactor == 1` 且 `AdjClose == Close`

#### Scenario: Return series has no artificial drop

- **WHEN** 以 fixture 的除息日前後兩筆收盤價（前一日 100、除息日 98、除息 2 元）計算
- **THEN** `AdjClose` 的日報酬在除息日為 0（1e-12 內），而原始 `Close` 的日報酬為 −2%

#### Scenario: Nil prices stay nil

- **WHEN** 某列 `Open` 為 nil
- **THEN** 該列 `AdjOpen` 為 nil，其他調整欄照常

## ADDED Requirements

### Requirement: Adjustment events beyond ex-rights

`DailyPricesAdjusted` 的調整事件 SHALL 取自證交所四張表中 `Code` 相符的列：除權除息 `TWT49U`、ETF 分割與反分割 `TWTCAU`、變更面額 `TWTB8U`、減資 `TWTAUU`。每個事件的因子 SHALL 為恢復買賣（或除權息）參考價除以停止買賣前（或除權息前）收盤價，事件日為恢復買賣日期。`ExRights` SHALL 仍只回 `TWT49U`。

#### Scenario: An ETF split is applied

- **WHEN** fixture 的 `TWTCAU` 有 0050 於 2025-06-18 恢復買賣，停止買賣前收盤 188.65、參考價 47.16
- **THEN** 2025-06-18 之前的列 `AdjFactor == 47.16/188.65`，`AdjClose` 等於 47.16，2025-06-18 起 `AdjFactor == 1`

#### Scenario: A par value change compounds with a dividend

- **WHEN** 2327 於 2025-08-25 變更面額（546.00 → 136.50），2025-08-28 除息（143 → 138）
- **THEN** 2025-08-25 之前的列 `AdjFactor == 136.5/546 × 138/143`，兩日之間為 `138/143`

### Requirement: Capital reduction events are read once and from 2011

`TWTAUU` 的請求起始日 SHALL 不早於 2011-01-01（交易所拒絕更早的起始日），2011 年以前的減資 SHALL 不納入。同一事件在表中重複出現時 SHALL 只套用一次。減資原因為退還股款且同一 `Code` 同一天另有權/息為「息」的 `TWT49U` 列時，SHALL 只套用減資的因子，因為交易所的退還股款公式已扣除當日息值；「權」或「權息」列 SHALL 照常套用；彌補虧損的減資 SHALL 兩者都套用。

#### Scenario: A range reaching into 2010 asks TWTAUU from 2011

- **WHEN** 查 3536 從 2010-12-01 到 2011-01-31，`TWTAUU` 同一筆減資列了兩次
- **THEN** `TWTAUU` 以 2011-01-01 起查，減資前的列 `AdjFactor` 只乘一次 `13.33/6.58`

#### Scenario: A same-day dividend is not applied twice

- **WHEN** 2371 於 2025-06-23 減資恢復買賣（40.15 → 41.73），`TWT49U` 同日另有一筆除息
- **THEN** 減資前的列 `AdjFactor == 41.73/40.15`
