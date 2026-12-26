## ADDED Requirements

### Requirement: StochRSI counts a rounding-only RSI range as flat
`ta.StochRSI` SHALL give 50 as the raw stochastic value of a window whose RSI high and low differ by no more than `1e-14 × (|high| + |low|)`, the same as a window whose RSI does not change.

#### Scenario: The price stands still
- **WHEN** the price moves for 60 rows and then repeats its last value for 40 rows, with n and stochN 14 and no smoothing
- **THEN** every K from the first window that holds only flat rows is 50
