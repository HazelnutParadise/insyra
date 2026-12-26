## ADDED Requirements

### Requirement: MFI treats an unchanged typical price as no move
`ta.MFI` SHALL count a row whose typical price differs from the previous row's by no more than `1e-14 × (|tp| + |previous tp|)` as unchanged, and SHALL add its money flow to neither side, as TA-Lib's MFI does.

#### Scenario: The same total in another order
- **WHEN** high, low and close are 10.3, 10.1, 10.2 on one row and 10.4, 10.1, 10.1 on the next, and the only other move in the window is a fall
- **THEN** MFI is 0

#### Scenario: Prices in cents
- **WHEN** high, low and close are whole cents
- **THEN** MFI equals the value computed by comparing the integer sums high + low + close
