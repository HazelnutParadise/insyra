package ta

import (
	"math"
	"math/rand"
	"testing"

	"github.com/HazelnutParadise/insyra"
	talib "ta-lib.github.io/go"
)

func TestTALibTakes(t *testing.T) {
	for _, c := range []struct {
		rows, n, max int
		want         bool
	}{
		{10, talibMaxPeriod, talibMaxPeriod, true},
		{10, talibMaxPeriod + 1, talibMaxPeriod, false},
		{talib.IndexMax + 1, 14, talibMaxPeriod, true},
		{talib.IndexMax + 2, 14, talibMaxPeriod, false},
	} {
		if got := talibTakes(c.rows, c.n, c.max); got != c.want {
			t.Errorf("talibTakes(%d, %d, %d) = %v, want %v", c.rows, c.n, c.max, got, c.want)
		}
	}
}

func sameAsPlain(t *testing.T, name string, got, want []float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d rows, want %d", name, len(got), len(want))
	}
	for i := range got {
		if math.IsNaN(got[i]) != math.IsNaN(want[i]) || math.Abs(got[i]-want[i]) > 1e-8*math.Max(1, math.Abs(want[i])) {
			t.Fatalf("%s: row %d = %v, want %v", name, i, got[i], want[i])
		}
	}
}

// The plain functions stand in where TA-Lib refuses, so on what it accepts they
// must give the values the exported functions give. The bars are in cents and
// hold stretches where the price stands still.
func TestPlainFunctionsMatchTALib(t *testing.T) {
	const rows = 300
	rng := rand.New(rand.NewSource(771))
	h, l, c, v := make([]float64, rows), make([]float64, rows), make([]float64, rows), make([]float64, rows)
	price := 2000
	for i := range rows {
		if i%100 < 70 {
			price += rng.Intn(21) - 10
			lo, hi := price-rng.Intn(8), price+rng.Intn(8)
			h[i], l[i], c[i] = float64(hi)/100, float64(lo)/100, float64(lo+rng.Intn(hi-lo+1))/100
		} else {
			h[i], l[i], c[i] = c[i-1], c[i-1], c[i-1]
		}
		v[i] = float64(1000 + rng.Intn(9000))
	}
	hi, lo, cl, vo := prices(h...), prices(l...), prices(c...), prices(v...)
	check := func(name string, list *insyra.DataList, err error, plain []float64) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		sameAsPlain(t, name, plain, floats(t, list))
	}
	for _, n := range []int{2, 5, 14, 40} {
		got, err := SMA(cl, n)
		check("SMA", got, err, plainSMA(c, n))
		got, err = EMA(cl, n)
		check("EMA", got, err, plainEMA(c, n))
		got, err = ATR(hi, lo, cl, n)
		check("ATR", got, err, plainATR(h, l, c, n))
		got, err = RSI(cl, n)
		check("RSI", got, err, plainRSI(c, n))
		got, err = CCI(hi, lo, cl, n)
		check("CCI", got, err, plainCCI(h, l, c, n))
		got, err = MFI(hi, lo, cl, vo, n)
		check("MFI", got, err, plainMFI(h, l, c, v, n))
		b, err := Bollinger(cl, n, 2)
		if err != nil {
			t.Fatal(err)
		}
		up, mid, low := plainBollinger(c, n, 2)
		check("Bollinger upper", b.Upper, nil, up)
		check("Bollinger middle", b.Middle, nil, mid)
		check("Bollinger lower", b.Lower, nil, low)
	}
	got, err := TrueRange(hi, lo, cl)
	check("TrueRange", got, err, plainTrueRange(h, l, c))
	got, err = AccumulationDistribution(hi, lo, cl, vo)
	check("AccumulationDistribution", got, err, plainAD(h, l, c, v))
}

// A period TA-Lib refuses still gives a value as soon as the window is full.
func TestPeriodAboveTALibsLimit(t *testing.T) {
	const n = talibMaxPeriod + 1
	p := make([]float64, n+1) // 1, 2, 1, 2, ...
	for i := range p {
		p[i] = float64(1 + i%2)
	}
	series := prices(p...)
	last := func(name string, list *insyra.DataList, err error) float64 {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return floats(t, list)[n]
	}
	near := func(name string, got, want float64) {
		t.Helper()
		if !(math.Abs(got-want) < 1e-3) {
			t.Errorf("%s = %v, want about %v", name, got, want)
		}
	}
	got, err := SMA(series, n)
	near("SMA", last("SMA", got, err), 1.5)
	got, err = EMA(series, n)
	near("EMA", last("EMA", got, err), 1.5)
	got, err = ATR(series, series, series, n)
	near("ATR", last("ATR", got, err), 1)
	got, err = RSI(series, n)
	near("RSI", last("RSI", got, err), 100*50001.0/100001)
	got, err = CCI(series, series, series, n)
	near("CCI", last("CCI", got, err), 1/0.015)
	got, err = MFI(series, series, series, series, n)
	near("MFI", last("MFI", got, err), 80) // rises carry 2*2, falls 1*1
	b, err := Bollinger(prices(p[:talibMaxBollinger+2]...), talibMaxBollinger+1, 2)
	if err != nil {
		t.Fatal(err)
	}
	near("Bollinger upper", floats(t, b.Upper)[talibMaxBollinger+1], 2.5)

	flat := prices(1, 1, 1)
	got, err = ATR(flat, flat, flat, math.MaxInt)
	if err != nil {
		t.Fatalf("the largest period on a short series: %v", err)
	}
	for i, x := range floats(t, got) {
		if !math.IsNaN(x) {
			t.Errorf("the largest period, row %d = %v, want NaN", i, x)
		}
	}
}
