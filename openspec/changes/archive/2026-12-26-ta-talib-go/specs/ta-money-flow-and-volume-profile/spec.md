## ADDED Requirements

### Requirement: An unchanged typical price adds no money flow
`ta.MFI` SHALL count a row whose typical price equals the previous row's as neither a rise nor a fall, also when the same prices in another order add up to another float64, and SHALL return NaN for a window without any money flow.

#### Scenario: The same prices in another order
- **WHEN** the high, low and close go from 10.3, 10.1, 10.2 to 10.4, 10.1, 10.1
- **THEN** the row's money flow goes to neither side
