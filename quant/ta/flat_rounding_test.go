package ta

import (
	"math"
	"math/rand"
	"testing"

	"github.com/HazelnutParadise/insyra"
)

// Issue #770: (10.4 + 10.1 + 10.1) / 3 and (10.3 + 10.1 + 10.2) / 3 are the
// same typical price on paper and differ in their last digit as float64. The
// only real move in the window is a fall, so MFI is 0.
func TestMFIUnchangedTypicalPriceIsNoMove(t *testing.T) {
	mfi, err := MFI(
		insyra.NewDataList(10.6, 10.3, 10.4),
		insyra.NewDataList(10.4, 10.1, 10.1),
		insyra.NewDataList(10.5, 10.2, 10.1),
		insyra.NewDataList(1000, 1000, 5000),
		2)
	if err != nil {
		t.Fatal(err)
	}
	if got := mfi.Data()[2].(float64); got != 0 {
		t.Fatalf("MFI = %v, want 0", got)
	}
}

// TestMFIMatchesExactIntegerArithmetic computes MFI on prices in cents with
// the typical price compared as the integer high + low + close, which has no
// rounding, and requires ta.MFI to give the same value. Before #770 about 0.6%
// of the values of such series were wrong.
func TestMFIMatchesExactIntegerArithmetic(t *testing.T) {
	rng := rand.New(rand.NewSource(770))
	const n, rows, series = 14, 400, 60
	for s := 0; s < series; s++ {
		hc, lc, cc, vol := make([]int64, rows), make([]int64, rows), make([]int64, rows), make([]float64, rows)
		price := int64(2000 + rng.Intn(3000))
		for i := range rows {
			price += int64(rng.Intn(21) - 10)
			if price < 100 {
				price = 100
			}
			lo, hi := price-int64(rng.Intn(8)), price+int64(rng.Intn(8))
			hc[i], lc[i] = hi, lo
			cc[i] = lo + int64(rng.Intn(int(hi-lo)+1))
			vol[i] = float64(1000 + rng.Intn(9000))
		}
		h, l, c := make([]any, rows), make([]any, rows), make([]any, rows)
		for i := range rows {
			h[i], l[i], c[i] = float64(hc[i])/100, float64(lc[i])/100, float64(cc[i])/100
		}
		got, err := MFI(insyra.NewDataList(h...), insyra.NewDataList(l...), insyra.NewDataList(c...), insyra.NewDataList(toAny(vol)...), n)
		if err != nil {
			t.Fatal(err)
		}
		for i := n; i < rows; i++ {
			var pos, neg float64
			for j := i - n + 1; j <= i; j++ {
				cur, prev := hc[j]+lc[j]+cc[j], hc[j-1]+lc[j-1]+cc[j-1]
				flow := float64(cur) / 300 * vol[j]
				switch {
				case cur > prev:
					pos += flow
				case cur < prev:
					neg += flow
				}
			}
			want := math.NaN()
			if pos+neg != 0 {
				want = 100 * pos / (pos + neg)
			}
			g := got.Data()[i].(float64)
			if math.IsNaN(want) != math.IsNaN(g) || (!math.IsNaN(want) && math.Abs(g-want) > 1e-9) {
				t.Fatalf("series %d row %d: MFI = %v, exact %v", s, i, g, want)
			}
		}
	}
}

// Issue #770: while the price stands still the RSI is constant except for its
// last digit, and StochRSI must count the window as flat (50), not stretch that
// digit to 0..100.
func TestStochRSIFlatPriceIsFifty(t *testing.T) {
	price := insyra.NewDataList()
	for i := range 60 {
		price.Append(50 + float64(i*i%17)/10)
	}
	for range 40 {
		price.Append(price.Get(59))
	}
	r, err := StochRSI(price, 14, 14, KDOptions{Method: KDMovingAverage, SlowK: 1, SlowD: 1})
	if err != nil {
		t.Fatal(err)
	}
	// Row 60 is the first copy of row 59, so the RSI is flat from row 60 and
	// the stochastic window of row 73 is the first that holds only flat rows.
	for i := 73; i < 100; i++ {
		if got := r.K.Data()[i].(float64); got != 50 {
			t.Fatalf("K[%d] = %v, want 50; K[73:100] = %v", i, got, r.K.Data()[73:100])
		}
	}
}

func TestIsZeroScaled(t *testing.T) {
	// Sums of variables, so the compiler cannot fold them exactly.
	x, y, z := 10.4, 10.1, 10.3
	a, b := (x+y+y)/3, (z+y+10.2)/3
	if a == b {
		t.Skip("the two sums happen to round alike on this platform")
	}
	if !isZeroScaled(a-b, math.Abs(a)+math.Abs(b)) {
		t.Errorf("isZeroScaled(%v, ...) = false for a rounding residue", a-b)
	}
	if isZeroScaled(0.01, 20.4) {
		t.Error("isZeroScaled(0.01, 20.4) = true for a one-cent move")
	}
}
