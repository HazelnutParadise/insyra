package quant

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/HazelnutParadise/insyra"
)

// The tests below cover the rebalancing fields of PortfolioConfig (#708):
// costs, turnover, net exposure, the gross, long and short exposure limits and
// linear equalities. Optimality is checked against a closed form, against the
// projected-gradient path on problems both can solve, and against an
// exhaustive grid over three assets; TestRebalanceAgreesWithCVXPY adds an
// independent solver when cvxpy is installed.

var (
	rebalanceMean = []float64{0.01, 0.02, 0.015}
	rebalanceCov  = [][]float64{{0.04, 0.006, 0.002}, {0.006, 0.09, 0.01}, {0.002, 0.01, 0.0625}}
)

func ptr(v float64) *float64 { return &v }

// gridOptimum evaluates objective at every three-asset portfolio on a grid of
// step 0.0025 with sum(w) = net and lo <= w <= hi that feasible accepts, and
// returns the smallest value.
func gridOptimum(net, lo, hi float64, feasible func(w []float64) bool, objective func(w []float64) float64) float64 {
	best := math.Inf(1)
	const step = 0.0025
	steps := int(math.Round((hi - lo) / step))
	for a := 0; a <= steps; a++ {
		for b := 0; b <= steps; b++ {
			w := []float64{lo + float64(a)*step, lo + float64(b)*step, 0}
			w[2] = net - w[0] - w[1]
			if w[2] < lo-1e-12 || w[2] > hi+1e-12 || !feasible(w) {
				continue
			}
			best = math.Min(best, objective(w))
		}
	}
	return best
}

func quadForm(cov [][]float64, w []float64) float64 {
	sum := 0.0
	for i := range w {
		for j := range w {
			sum += w[i] * cov[i][j] * w[j]
		}
	}
	return sum
}

func utility(mean []float64, cov [][]float64, lambda float64, cost, w0, w []float64) float64 {
	value := dotFloat(mean, w) - lambda*quadForm(cov, w)
	for i := range w {
		if cost != nil {
			value -= cost[i] * math.Abs(w[i]-w0[i])
		}
	}
	return value
}

func sumAbs(v []float64) float64 {
	s := 0.0
	for _, x := range v {
		s += math.Abs(x)
	}
	return s
}

func TestRebalanceFieldsThatChangeNothingKeepTheOldWeights(t *testing.T) {
	base, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, PortfolioConfig{Objective: TargetReturn, TargetReturn: 0.016})
	if err != nil {
		t.Fatal(err)
	}
	held := []float64{0.2, 0.3, 0.5}
	same, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, PortfolioConfig{
		Objective: TargetReturn, TargetReturn: 0.016, NetExposure: ptr(1), CurrentWeights: held,
		TransactionCostRate: []float64{0, 0, 0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(base.Weights, same.Weights) || base.Iterations != same.Iterations {
		t.Fatalf("weights moved: %v (%d iterations) vs %v (%d)", base.Weights, base.Iterations, same.Weights, same.Iterations)
	}
	want := 0.0
	for i, w := range same.Weights {
		want += math.Abs(w - held[i])
	}
	if math.Abs(same.Turnover-want) > 1e-15 || same.TransactionCost != 0 {
		t.Errorf("Turnover %v (want %v), TransactionCost %v", same.Turnover, want, same.TransactionCost)
	}
	if math.Abs(base.Turnover-1) > 1e-12 || math.Abs(base.GrossExposure-1) > 1e-12 || base.ShortExposure != 0 {
		t.Errorf("from cash: Turnover %v, GrossExposure %v, ShortExposure %v", base.Turnover, base.GrossExposure, base.ShortExposure)
	}
}

// A limit that does not bind sends the problem to the interior-point solver,
// which must agree with the projected gradient.
func TestInteriorPointAgreesWithProjectedGradient(t *testing.T) {
	cases := []PortfolioConfig{
		{Objective: MinimumVariance},
		{Objective: TargetReturn, TargetReturn: 0.0175},
		{Objective: MinimumVariance, MinWeight: []float64{-0.5, -0.5, -0.5}, MaxWeight: []float64{1, 1, 0.3}},
	}
	for _, cfg := range cases {
		old, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, cfg)
		if err != nil {
			t.Fatal(err)
		}
		cfg.MaxGrossExposure = ptr(10)
		general, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, cfg)
		if err != nil {
			t.Fatal(err)
		}
		if !general.Converged {
			t.Errorf("%v: not converged after %d iterations", cfg.Objective, general.Iterations)
		}
		for i := range old.Weights {
			if math.Abs(old.Weights[i]-general.Weights[i]) > 1e-8 {
				t.Errorf("%v: weights %v vs %v", cfg.Objective, general.Weights, old.Weights)
				break
			}
		}
	}
}

// Without bounds that bind, MaximumUtility under sum(w) = 1 has the closed
// form w = Σ⁻¹(μ − γ1) / (2λ) with γ chosen so the weights sum to 1.
func TestMaximumUtilityMatchesTheClosedForm(t *testing.T) {
	lambda := 2.0
	inv := invert3(rebalanceCov)
	ones := []float64{1, 1, 1}
	invMu, invOne := matVec3(inv, rebalanceMean), matVec3(inv, ones)
	gamma := (sum3(invMu) - 2*lambda) / sum3(invOne)
	want := make([]float64, 3)
	for i := range want {
		want[i] = (invMu[i] - gamma*invOne[i]) / (2 * lambda)
	}
	got, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, PortfolioConfig{
		Objective: MaximumUtility, RiskAversion: lambda,
		MinWeight: []float64{-5, -5, -5}, MaxWeight: []float64{5, 5, 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := range want {
		if math.Abs(got.Weights[i]-want[i]) > 1e-8 {
			t.Fatalf("weights %v, closed form %v", got.Weights, want)
		}
	}
	if !got.Converged {
		t.Errorf("not converged")
	}
}

func invert3(m [][]float64) [][]float64 {
	a, b, c := m[0][0], m[0][1], m[0][2]
	d, e, f := m[1][0], m[1][1], m[1][2]
	g, h, k := m[2][0], m[2][1], m[2][2]
	det := a*(e*k-f*h) - b*(d*k-f*g) + c*(d*h-e*g)
	return [][]float64{
		{(e*k - f*h) / det, (c*h - b*k) / det, (b*f - c*e) / det},
		{(f*g - d*k) / det, (a*k - c*g) / det, (c*d - a*f) / det},
		{(d*h - e*g) / det, (b*g - a*h) / det, (a*e - b*d) / det},
	}
}

func matVec3(m [][]float64, v []float64) []float64 {
	out := make([]float64, 3)
	matVec(m, v, out)
	return out
}

func sum3(v []float64) float64 { return v[0] + v[1] + v[2] }

func TestRebalanceAgreesWithAGridSearch(t *testing.T) {
	held := []float64{0.6, 0.1, 0.3}
	cost := []float64{0.004, 0.002, 0.003}
	cases := []struct {
		name   string
		cfg    PortfolioConfig
		net    float64
		lo, hi float64
	}{
		{"cost", PortfolioConfig{Objective: MaximumUtility, RiskAversion: 1, CurrentWeights: held, TransactionCostRate: cost}, 1, 0, 1},
		{"turnover", PortfolioConfig{Objective: MaximumUtility, RiskAversion: 1, CurrentWeights: held, MaxTurnover: ptr(0.2)}, 1, 0, 1},
		{"turnover and cost", PortfolioConfig{Objective: MaximumUtility, RiskAversion: 0.5, CurrentWeights: held, TransactionCostRate: cost, MaxTurnover: ptr(0.3)}, 1, 0, 1},
		{"minimum variance with turnover", PortfolioConfig{CurrentWeights: held, MaxTurnover: ptr(0.15)}, 1, 0, 1},
		{"dollar neutral", PortfolioConfig{Objective: MaximumUtility, RiskAversion: 1, NetExposure: ptr(0), MaxGrossExposure: ptr(0.8), MinWeight: []float64{-1, -1, -1}}, 0, -1, 1},
		{"130/30", PortfolioConfig{Objective: MaximumUtility, RiskAversion: 0.3, MinWeight: []float64{-1, -1, -1}, MaxWeight: []float64{2, 2, 2}, MaxLongExposure: ptr(1.3), MaxShortExposure: ptr(0.3)}, 1, -1, 2},
		{"short cap only", PortfolioConfig{Objective: MaximumUtility, RiskAversion: 0.3, MinWeight: []float64{-1, -1, -1}, MaxWeight: []float64{2, 2, 2}, MaxShortExposure: ptr(0.1)}, 1, -1, 2},
		{"gross cap", PortfolioConfig{Objective: MaximumUtility, RiskAversion: 0.3, MinWeight: []float64{-1, -1, -1}, MaxWeight: []float64{2, 2, 2}, MaxGrossExposure: ptr(1.2)}, 1, -1, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, tc.cfg)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Converged {
				t.Errorf("not converged after %d iterations", got.Iterations)
			}
			w0 := tc.cfg.CurrentWeights
			if w0 == nil {
				w0 = make([]float64, 3)
			}
			feasible := func(w []float64) bool {
				long, short, turnover := 0.0, 0.0, 0.0
				for i, x := range w {
					long += math.Max(x, 0)
					short += math.Max(-x, 0)
					turnover += math.Abs(x - w0[i])
				}
				ok := func(limit *float64, v float64) bool { return limit == nil || v <= *limit+1e-9 }
				return ok(tc.cfg.MaxTurnover, turnover) && ok(tc.cfg.MaxLongExposure, long) && ok(tc.cfg.MaxShortExposure, short) && ok(tc.cfg.MaxGrossExposure, long+short)
			}
			if !feasible(got.Weights) {
				t.Fatalf("weights %v break a limit", got.Weights)
			}
			objective := func(w []float64) float64 {
				if tc.cfg.Objective == MaximumUtility {
					return -utility(rebalanceMean, rebalanceCov, tc.cfg.RiskAversion, tc.cfg.TransactionCostRate, w0, w)
				}
				return quadForm(rebalanceCov, w)
			}
			if s := sum3(got.Weights); math.Abs(s-tc.net) > 1e-9 {
				t.Errorf("weights sum to %v, want %v", s, tc.net)
			}
			grid := gridOptimum(tc.net, tc.lo, tc.hi, feasible, objective)
			if value := objective(got.Weights); value > grid+1e-9 {
				t.Errorf("objective %.12g is worse than the grid's %.12g at %v", value, grid, got.Weights)
			}
			if got.Turnover != sumAbsDiff(got.Weights, w0) {
				t.Errorf("Turnover %v", got.Turnover)
			}
		})
	}
}

func sumAbsDiff(a, b []float64) float64 {
	s := 0.0
	for i := range a {
		s += math.Abs(a[i] - b[i])
	}
	return s
}

// A cost larger than any gain keeps the current holdings, and with no cost
// the same problem trades.
func TestALargeCostKeepsTheCurrentWeights(t *testing.T) {
	held := []float64{0.5, 0.2, 0.3}
	cfg := PortfolioConfig{Objective: MaximumUtility, RiskAversion: 1, CurrentWeights: held, TransactionCostRate: []float64{1, 1, 1}}
	got, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got.Turnover > 1e-8 || got.TransactionCost > 1e-8 {
		t.Errorf("traded %v at cost %v: %v", got.Turnover, got.TransactionCost, got.Weights)
	}
	cfg.TransactionCostRate = nil
	free, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if free.Turnover < 0.05 {
		t.Errorf("free trading moved only %v", free.Turnover)
	}
}

func TestMaxTurnoverZeroKeepsFeasibleCurrentWeights(t *testing.T) {
	held := []float64{0.5, 0.2, 0.3}
	got, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, PortfolioConfig{CurrentWeights: held, MaxTurnover: ptr(0)})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Weights, held) || got.Turnover != 0 || !got.Converged {
		t.Errorf("got %v, Turnover %v", got.Weights, got.Turnover)
	}
	_, err = OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, PortfolioConfig{CurrentWeights: held, MaxTurnover: ptr(0), MaxWeight: []float64{0.4, 1, 1}})
	if err == nil || !strings.Contains(err.Error(), "CurrentWeights[0]") {
		t.Errorf("w0 outside the bounds: got %v", err)
	}
}

// An industry-neutral set that covers every asset implies the dollar-neutral
// row; the duplicate is dropped, a contradiction is refused.
func TestEqualitiesDropImpliedRowsAndRefuseContradictions(t *testing.T) {
	mean := []float64{0.01, 0.02, 0.015, 0.012}
	cov := [][]float64{{0.04, 0.006, 0.002, 0.001}, {0.006, 0.09, 0.01, 0.003}, {0.002, 0.01, 0.0625, 0.004}, {0.001, 0.003, 0.004, 0.05}}
	bounds := []float64{-0.5, -0.5, -0.5, -0.5}
	industries := []LinearConstraint{
		{Coefficients: []float64{1, 1, 0, 0}, Value: 0},
		{Coefficients: []float64{0, 0, 1, 1}, Value: 0},
	}
	got, err := OptimizePortfolioMoments(mean, cov, nil, PortfolioConfig{
		Objective: MaximumUtility, RiskAversion: 2, NetExposure: ptr(0), MinWeight: bounds, MaxGrossExposure: ptr(1), Equalities: industries,
	})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got.Weights[0]+got.Weights[1]) > 1e-9 || math.Abs(got.Weights[2]+got.Weights[3]) > 1e-9 || !got.Converged {
		t.Errorf("not industry neutral: %v", got.Weights)
	}
	if got.GrossExposure > 1+1e-9 || got.GrossExposure < 0.01 {
		t.Errorf("GrossExposure %v", got.GrossExposure)
	}
	_, err = OptimizePortfolioMoments(mean, cov, nil, PortfolioConfig{
		Objective: MaximumUtility, RiskAversion: 2, NetExposure: ptr(0.2), MinWeight: bounds, Equalities: industries,
	})
	if err == nil || !strings.Contains(err.Error(), "contradict") {
		t.Errorf("contradicting equalities: got %v", err)
	}
}

func TestRebalanceRefusesWhatItCannotMeet(t *testing.T) {
	held := []float64{0.5, 0.2, 0.3}
	cases := []struct {
		name string
		cfg  PortfolioConfig
		want string
	}{
		{"risk aversion elsewhere", PortfolioConfig{RiskAversion: 1}, "RiskAversion is used only by MaximumUtility"},
		{"utility without risk aversion", PortfolioConfig{Objective: MaximumUtility}, "positive RiskAversion"},
		{"cost with minimum variance", PortfolioConfig{TransactionCostRate: []float64{0.01, 0, 0}}, "TransactionCostRate is used only by MaximumUtility"},
		{"negative cost", PortfolioConfig{Objective: MaximumUtility, RiskAversion: 1, TransactionCostRate: []float64{-0.01, 0, 0}}, "cannot be negative"},
		{"short cost vector", PortfolioConfig{Objective: MaximumUtility, RiskAversion: 1, TransactionCostRate: []float64{0.01}}, "TransactionCostRate has 1 entries"},
		{"Sharpe with turnover", PortfolioConfig{Objective: MaximumSharpe, CurrentWeights: held, MaxTurnover: ptr(0.1)}, "MaximumSharpe does not support"},
		{"dollar neutral long-only", PortfolioConfig{NetExposure: ptr(0)}, "MinWeight is nil"},
		{"turnover below the budget move", PortfolioConfig{MaxTurnover: ptr(0.5)}, "MaxTurnover 0.5 is below 1"},
		{"long cap below net", PortfolioConfig{MaxLongExposure: ptr(0.8)}, "MaxLongExposure 0.8 is below 1"},
		{"gross cap below net", PortfolioConfig{MaxGrossExposure: ptr(0.5)}, "MaxGrossExposure 0.5 is below 1"},
		{"negative limit", PortfolioConfig{MaxShortExposure: ptr(-1)}, "cannot be negative"},
		{"NaN net", PortfolioConfig{NetExposure: ptr(math.NaN())}, "NetExposure is not finite"},
		{"bounds against net", PortfolioConfig{NetExposure: ptr(4), MinWeight: []float64{-1, -1, -1}}, "below NetExposure 4"},
		{"equality against bounds", PortfolioConfig{Equalities: []LinearConstraint{{Coefficients: []float64{1, 0, 0}, Value: 0.9}}, MaxWeight: []float64{0.5, 1, 1}}, "no portfolio meets every constraint"},
		{"target outside the range", PortfolioConfig{Objective: TargetReturn, TargetReturn: 0.03, MaxGrossExposure: ptr(1)}, "outside the attainable range"},
		{"zero equality row", PortfolioConfig{Equalities: []LinearConstraint{{Coefficients: []float64{0, 0, 0}, Value: 1}}}, "all coefficients 0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, tc.cfg)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want an error containing %q", err, tc.want)
			}
		})
	}
	_, err := EfficientFrontier(threeAssetReturns(), 5, PortfolioConfig{RiskAversion: 1})
	if err == nil || !strings.Contains(err.Error(), "RiskAversion") {
		t.Errorf("frontier with RiskAversion: %v", err)
	}
}

// threeAssetReturns is a small return table for the frontier.
func threeAssetReturns() insyra.IDataTable {
	return returnsTable([][]float64{
		{0.01, 0.03, -0.01}, {0.02, -0.02, 0.01}, {-0.01, 0.04, 0.02}, {0.015, 0.01, 0.0},
		{0.0, 0.05, 0.03}, {0.02, -0.03, 0.01}, {0.01, 0.02, -0.02}, {0.005, 0.0, 0.015},
	}, []string{"A", "B", "C"})
}

func TestTargetReturnAtTheEndOfTheConstrainedRange(t *testing.T) {
	cfg := PortfolioConfig{Objective: TargetReturn, TargetReturn: 0.02, MaxGrossExposure: ptr(1)}
	got, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(got.Weights[1]-1) > 1e-8 || math.Abs(got.ExpectedReturn-0.02) > 1e-11 {
		t.Errorf("weights %v, ExpectedReturn %v", got.Weights, got.ExpectedReturn)
	}
}

func TestFrontierUnderATurnoverLimit(t *testing.T) {
	returns := threeAssetReturns()
	held := []float64{0.4, 0.3, 0.3}
	frontier, err := EfficientFrontier(returns, 8, PortfolioConfig{CurrentWeights: held, MaxTurnover: ptr(0.4)})
	if err != nil {
		t.Fatal(err)
	}
	for i, point := range frontier {
		if point.Turnover > 0.4+1e-8 || !point.Converged {
			t.Errorf("point %d: Turnover %v, Converged %v", i, point.Turnover, point.Converged)
		}
		if i > 0 && (point.ExpectedReturn <= frontier[i-1].ExpectedReturn || point.Variance < frontier[i-1].Variance-1e-12) {
			t.Errorf("point %d is not further along the frontier: %v after %v", i, point.ExpectedReturn, frontier[i-1].ExpectedReturn)
		}
	}
}

// SharpeRatio subtracts the risk-free return of the capital invested.
func TestSharpeRatioUsesTheNetExposure(t *testing.T) {
	rf := 0.002
	got, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, PortfolioConfig{
		Objective: MaximumUtility, RiskAversion: 1, NetExposure: ptr(0.5), MinWeight: []float64{-1, -1, -1}, RiskFreeRate: rf,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := (got.ExpectedReturn - 0.5*rf) / got.Volatility
	if math.Abs(got.SharpeRatio-want) > 1e-15 {
		t.Errorf("SharpeRatio %v, want %v", got.SharpeRatio, want)
	}
}

func TestInteriorPointIsRepeatable(t *testing.T) {
	cfg := PortfolioConfig{Objective: MaximumUtility, RiskAversion: 1, CurrentWeights: []float64{0.6, 0.1, 0.3},
		TransactionCostRate: []float64{0.004, 0.002, 0.003}, MaxTurnover: ptr(0.3), MinWeight: []float64{-0.2, -0.2, -0.2}, MaxGrossExposure: ptr(1.3)}
	first, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		again, _ := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, cfg)
		if !reflect.DeepEqual(first, again) {
			t.Fatalf("a second run differs: %v vs %v", again.Weights, first.Weights)
		}
	}
}

// Five hundred assets with every limit at once solve in well under a second
// on a laptop; the bound here only catches a step back to a solver that
// factorizes the full 2000-variable system.
func TestRebalanceScalesToHundredsOfAssets(t *testing.T) {
	if testing.Short() {
		t.Skip("solves a 500-asset problem")
	}
	n := 500
	mean := make([]float64, n)
	cov := make([][]float64, n)
	lo, hi, w0, cost := make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
	for i := range n {
		mean[i] = 0.005 + 0.01*math.Sin(float64(i)*1.7)
		cov[i] = make([]float64, n)
		lo[i], hi[i], w0[i], cost[i] = -0.05, 0.05, 1/float64(n), 0.0003
	}
	for i := range n {
		for j := range n {
			fi := []float64{math.Sin(float64(i)), math.Cos(float64(i) * 0.3)}
			fj := []float64{math.Sin(float64(j)), math.Cos(float64(j) * 0.3)}
			cov[i][j] = 0.002 * (fi[0]*fj[0] + fi[1]*fj[1])
			if i == j {
				cov[i][j] += 0.003
			}
		}
	}
	got, err := OptimizePortfolioMoments(mean, cov, nil, PortfolioConfig{
		Objective: MaximumUtility, RiskAversion: 5, MinWeight: lo, MaxWeight: hi, CurrentWeights: w0,
		TransactionCostRate: cost, MaxTurnover: ptr(0.5), MaxGrossExposure: ptr(1.6), MaxLongExposure: ptr(1.3), MaxShortExposure: ptr(0.3),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Converged || got.Iterations > 60 {
		t.Errorf("Converged %v after %d iterations", got.Converged, got.Iterations)
	}
	if got.Turnover > 0.5+1e-8 || got.LongExposure > 1.3+1e-8 || got.ShortExposure > 0.3+1e-8 || math.Abs(sumAbs(got.Weights)-got.GrossExposure) > 1e-12 {
		t.Errorf("limits: Turnover %v, long %v, short %v", got.Turnover, got.LongExposure, got.ShortExposure)
	}
}

// The review of #708 measured a feasible problem stopped by a small
// MaxIterations reported as infeasible, and a slightly infeasible one
// returned with a nil error.
func TestStoppingShortIsNotInfeasibility(t *testing.T) {
	cfg := PortfolioConfig{Objective: MaximumUtility, RiskAversion: 1, CurrentWeights: []float64{0.2, 0.3, 0.5},
		MaxTurnover: ptr(0.3), MinWeight: []float64{-1, -1, -1}, NetExposure: ptr(0.8), MaxIterations: 1}
	got, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, cfg)
	if err != nil || got.Converged {
		t.Fatalf("one iteration on a feasible problem: %v, Converged %v", err, got != nil && got.Converged)
	}
	for _, d := range []float64{1e-3, 1e-5, 1e-6} {
		// w0 = 0.25 needs a trade of 0.1 from CurrentWeights, and the
		// limit is d short of it.
		_, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, PortfolioConfig{
			CurrentWeights: []float64{0.15, 0.35, 0.5}, MaxTurnover: ptr(0.2 - d),
			Equalities: []LinearConstraint{{Coefficients: []float64{1, 0, 0}, Value: 0.25}},
		})
		if err == nil || !strings.Contains(err.Error(), "no portfolio meets every constraint") {
			t.Errorf("infeasible by %g: got %v", d, err)
		}
	}
}

func TestNonFiniteTargetAndRiskFreeRateAreRefused(t *testing.T) {
	for _, cfg := range []PortfolioConfig{
		{Objective: TargetReturn, TargetReturn: math.NaN()},
		{Objective: TargetReturn, TargetReturn: math.NaN(), MaxTurnover: ptr(1)},
		{Objective: MaximumSharpe, RiskFreeRate: math.Inf(1)},
	} {
		if _, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, cfg); err == nil || !strings.Contains(err.Error(), "is not finite") {
			t.Errorf("%v: got %v", cfg.Objective, err)
		}
	}
}

func TestEqualityErrorsNameTheirRow(t *testing.T) {
	_, err := OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, PortfolioConfig{Objective: TargetReturn, TargetReturn: 0.015,
		Equalities: []LinearConstraint{{Coefficients: []float64{0, 0, 0}, Value: 1}}})
	if err == nil || !strings.Contains(err.Error(), "Equalities[0] has all coefficients 0") {
		t.Errorf("zero row: %v", err)
	}
	_, err = OptimizePortfolioMoments(rebalanceMean, rebalanceCov, nil, PortfolioConfig{Equalities: []LinearConstraint{
		{Coefficients: []float64{1, 0, 0}, Value: 0.2}, {Coefficients: []float64{2, 0, 0}, Value: 0.5}}})
	if err == nil || !strings.Contains(err.Error(), "Equalities[1] contradicts") {
		t.Errorf("contradiction: %v", err)
	}
}
