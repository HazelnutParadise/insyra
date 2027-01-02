## REMOVED Requirements

### Requirement: A period above TA-Lib's limit is refused
**Reason**: `dev` returned values for these periods before TA-Lib computed the indicators.
**Migration**: none; the error is gone.

## ADDED Requirements

### Requirement: A period above TA-Lib's limit still gives values
The indicators computed by TA-Lib's Go module SHALL compute from the same definitions, and SHALL NOT return an error, for a period or a series length that module refuses: a period above 100,000, or above 10,000 for `ta.Bollinger`, and a series of more than 100,000,001 rows.

#### Scenario: A long period on a series that fills it
- **WHEN** `ta.SMA` has the period 100,001 and the series has 100,001 rows
- **THEN** the last row is the mean of all the rows and no error is returned

#### Scenario: A short series
- **WHEN** the period is 200,000 and the series has 100 rows
- **THEN** every row is NaN and no error is returned
