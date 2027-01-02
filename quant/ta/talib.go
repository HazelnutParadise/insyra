package ta

import (
	"fmt"
	"math"

	talib "ta-lib.github.io/go"
)

// core computes the indicators TA-Lib defines. Nothing changes its settings,
// so every goroutine can share it.
var core = talib.NewCore()

// TA-Lib refuses a longer period than these. Its series end at index
// talib.IndexMax.
const (
	talibMaxPeriod    = 100_000
	talibMaxBollinger = 10_000
)

// talibTakes reports whether TA-Lib accepts a series of rows rows with the
// period n. What it refuses is computed by the plain functions in plain.go.
func talibTakes(rows, n, maxPeriod int) bool {
	return n <= maxPeriod && rows <= talib.IndexMax+1
}

// fromTALib returns the line one TA-Lib function writes over rows rows, NaN
// where TA-Lib has no value. lookback is how many rows come before the first
// value; a series without more rows than that is all NaN, whatever the period.
func fromTALib(rows, lookback int, call func(last int, out []float64) (talib.OutRange, error)) ([]float64, error) {
	line := nanSeries(rows)
	if rows <= lookback {
		return line, nil
	}
	out := make([]float64, rows)
	r, err := call(rows-1, out)
	if err != nil {
		return nil, fmt.Errorf("TA-Lib: %w", err)
	}
	copy(line[r.BegIdx:], out[:r.NBElement])
	return line, nil
}

// unmoved reports whether two computed values are equal but for rounding, by
// the bound TA-Lib uses. The same high, low and close in another order can add
// up to another float64, which is not a price move.
func unmoved(a, b float64) bool {
	return math.Abs(a-b) <= 1e-14*(math.Abs(a)+math.Abs(b))
}
