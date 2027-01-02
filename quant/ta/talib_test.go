package ta

import (
	"math"
	"testing"
)

// TA-Lib refuses the period, but a series too short for it has no value either way.
func TestPeriodAboveTALibsLimit(t *testing.T) {
	short, err := SMA(prices(1, 2, 3), 200_000)
	if err != nil {
		t.Fatalf("short series: %v", err)
	}
	for i, v := range short.Data() {
		if !math.IsNaN(v.(float64)) {
			t.Errorf("short series, row %d = %v, want NaN", i, v)
		}
	}
	if _, err := SMA(prices(make([]float64, 100_001)...), 100_001); err == nil {
		t.Error("period 100,001 on a series that fills it: want an error")
	}
	if _, err := Bollinger(prices(make([]float64, 10_001)...), 10_001, 2); err == nil {
		t.Error("Bollinger period 10,001 on a series that fills it: want an error")
	}
	flat := prices(1, 1, 1)
	if _, err := ATR(flat, flat, flat, math.MaxInt); err != nil {
		t.Errorf("the largest period on a short series: %v", err)
	}
}
