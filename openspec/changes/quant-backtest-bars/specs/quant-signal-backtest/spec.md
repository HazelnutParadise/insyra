## MODIFIED Requirements

### Requirement: Returns are net of cash and asymmetric costs
`quant.BacktestSignal` SHALL return, for each row, the position times the asset return plus the rest times the cash return, less BuyCost times the position added and SellCost times the position removed at the start of the row, less the position times that row's funding rate when FundingRates is set, and SHALL count the rows on which the position changed.

#### Scenario: Buying and selling
- **WHEN** the position goes from 0 to 1 with BuyCost 0.002 and from 1 to 0 with SellCost 0.001
- **THEN** the rows pay 0.002 and 0.001 respectively and Trades is 2

#### Scenario: Funding paid by a long and received by a short
- **WHEN** FundingRates is 0.0001 on every row and the position is 1 on one row and -1 on another
- **THEN** the long row's return is lowered by 0.0001 and the short row's is raised by 0.0001

#### Scenario: No funding rates
- **WHEN** FundingRates is nil
- **THEN** every row returns the same bits as before FundingRates existed

### Requirement: Unusable input is refused
`quant.BacktestSignal` SHALL return an error for a signal outside [-1, 1], lists of different lengths, a nil or non-finite series, a cost or borrow fee outside [0, 1), an initial position outside [-1, 1], and a FundingRates list that is not finite or does not have one value per row.

#### Scenario: A position of 1.5
- **WHEN** a signal value is 1.5
- **THEN** an error names its row index

#### Scenario: A position of -1.5
- **WHEN** a signal value is -1.5
- **THEN** an error names its row index

#### Scenario: Funding rates of the wrong length
- **WHEN** FundingRates has a different number of rows from the returns
- **THEN** an error gives both lengths
