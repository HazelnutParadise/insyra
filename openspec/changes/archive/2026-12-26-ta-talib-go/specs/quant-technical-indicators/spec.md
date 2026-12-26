## ADDED Requirements

### Requirement: A period above TA-Lib's limit is refused
The indicators computed by TA-Lib's Go module SHALL return an error for a period above 100,000, or above 10,000 for `ta.Bollinger`, when the series has enough rows for a value, and SHALL return only NaN when it has not.

#### Scenario: A short series
- **WHEN** the period is 200,000 and the series has 100 rows
- **THEN** every row is NaN and no error is returned
