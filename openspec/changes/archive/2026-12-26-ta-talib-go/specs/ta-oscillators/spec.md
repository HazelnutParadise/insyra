## ADDED Requirements

### Requirement: A price that stands still leaves StochRSI at 50
`ta.StochRSI` SHALL count a window in which the RSI differs only by rounding as 50, the value of a window without range.

#### Scenario: A long halt
- **WHEN** the price moves and then stays the same for 200 rows, with both windows 14
- **THEN** the raw stochastic value is 50 on every row whose window holds only the unmoved RSI
