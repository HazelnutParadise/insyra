package quant

import (
	"bytes"
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/HazelnutParadise/insyra/internal/reftest"
)

// This file checks OptimizePortfolioMoments against cvxpy, an independent
// convex solver, on random long-only and box-bounded minimum-variance
// problems. It is opt-in because cvxpy is usually absent:
//
//	INSYRA_RUN_CVXPY=1 go test ./quant/ -run CVXPY
//
// It looks for Python in the crosslang virtual environment first and falls
// back to python3 on PATH. To install the dependency there:
//
//	~/.cache/insyra-crosslang-venv/bin/python3 -m pip install cvxpy
//
// Nothing is recorded into the repository, so `go test ./...` on a machine
// with no Python is unaffected.

const cvxpyPortfolioScript = `
import json, sys
import numpy as np
import cvxpy as cp

problems = json.load(sys.stdin)
out = []
for problem in problems:
    sigma = np.array(problem["cov"], dtype=float)
    lo = np.array(problem["lo"], dtype=float)
    hi = np.array(problem["hi"], dtype=float)
    n = sigma.shape[0]
    w = cp.Variable(n)
    objective = cp.Minimize(cp.quad_form(w, cp.psd_wrap(sigma)))
    constraints = [cp.sum(w) == 1, w >= lo, w <= hi]
    cp.Problem(objective, constraints).solve(solver=cp.CLARABEL)
    weights = np.array(w.value, dtype=float)
    out.append(float(weights @ sigma @ weights))
print(json.dumps(out))
`

type cvxpyPortfolioProblem struct {
	Cov [][]float64 `json:"cov"`
	Lo  []float64   `json:"lo"`
	Hi  []float64   `json:"hi"`
}

// randomPSDCovariance builds A'A/m plus a ridge, which is symmetric, positive
// definite, and conditioned well enough that both solvers agree to well under
// the compared tolerance.
func randomPSDCovariance(rng *rand.Rand, n int) [][]float64 {
	m := n + 4
	factors := make([][]float64, m)
	for i := range m {
		factors[i] = make([]float64, n)
		for j := range n {
			factors[i][j] = rng.NormFloat64() * 0.2
		}
	}
	cov := make([][]float64, n)
	for i := range n {
		cov[i] = make([]float64, n)
	}
	for i := range n {
		for j := i; j < n; j++ {
			sum := 0.0
			for k := range m {
				sum += factors[k][i] * factors[k][j]
			}
			value := sum / float64(m)
			if i == j {
				value += 0.01
			}
			cov[i][j] = value
			cov[j][i] = value
		}
	}
	return cov
}

func TestPortfolioAgreesWithCVXPY(t *testing.T) {
	const verification = "the portfolio-optimisation comparison against cvxpy"
	// Opt-in because cvxpy is usually absent. Strict mode says it is present,
	// so the reason to stay opt-in no longer holds.
	if os.Getenv("INSYRA_RUN_CVXPY") != "1" && !reftest.Strict() {
		t.Skipf("set INSYRA_RUN_CVXPY=1 or %s=1 to run %s", reftest.StrictEnv, verification)
	}

	python := filepath.Join(os.Getenv("HOME"), ".cache", "insyra-crosslang-venv", "bin", "python3")
	if _, err := os.Stat(python); err != nil {
		found, lookErr := exec.LookPath("python3")
		if lookErr != nil {
			reftest.Missing(t, "python3", verification, lookErr)
			return
		}
		python = found
	}
	probe := exec.Command(python, "-c", "import cvxpy, numpy")
	var probeErr bytes.Buffer
	probe.Stderr = &probeErr
	if err := probe.Run(); err != nil {
		reftest.MissingOutput(t, "python3 with cvxpy", verification, err, probeErr.Bytes())
		return
	}

	rng := rand.New(rand.NewSource(20260905))
	const cases = 20
	problems := make([]cvxpyPortfolioProblem, 0, 2*cases)
	kinds := make([]string, 0, 2*cases)
	for kind := range 2 {
		for range cases {
			n := 5 + rng.Intn(4)
			cov := randomPSDCovariance(rng, n)
			lo := make([]float64, n)
			hi := make([]float64, n)
			for i := range n {
				if kind == 0 {
					lo[i], hi[i] = 0, 1
				} else {
					lo[i] = 0.01 + rng.Float64()*0.02
					hi[i] = 1/float64(n) + 0.1 + rng.Float64()*0.3
				}
			}
			problems = append(problems, cvxpyPortfolioProblem{Cov: cov, Lo: lo, Hi: hi})
			if kind == 0 {
				kinds = append(kinds, "long-only")
			} else {
				kinds = append(kinds, "box-bounded")
			}
		}
	}

	payload, err := json.Marshal(problems)
	if err != nil {
		t.Fatalf("marshal problems: %v", err)
	}
	command := exec.Command(python, "-c", cvxpyPortfolioScript)
	command.Stdin = bytes.NewReader(payload)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("cvxpy run failed: %v: %s", err, stderr.String())
	}
	var reference []float64
	if err := json.Unmarshal(stdout.Bytes(), &reference); err != nil {
		t.Fatalf("decode cvxpy output %q: %v", stdout.String(), err)
	}
	if len(reference) != len(problems) {
		t.Fatalf("cvxpy returned %d objectives for %d problems", len(reference), len(problems))
	}

	worst := 0.0
	for i, problem := range problems {
		mean := make([]float64, len(problem.Lo))
		result, err := OptimizePortfolioMoments(mean, problem.Cov, nil, PortfolioConfig{
			Objective: MinimumVariance,
			MinWeight: problem.Lo,
			MaxWeight: problem.Hi,
		})
		if err != nil {
			t.Fatalf("problem %d (%s): %v", i, kinds[i], err)
		}
		if !result.Converged {
			t.Errorf("problem %d (%s): Converged = false after %d iterations", i, kinds[i], result.Iterations)
		}
		difference := math.Abs(result.Variance - reference[i])
		if difference > worst {
			worst = difference
		}
		if difference > 1e-6 {
			t.Errorf("problem %d (%s): objective %.17g vs cvxpy %.17g, difference %.3g", i, kinds[i], result.Variance, reference[i], difference)
		}
	}
	t.Logf("largest objective difference against cvxpy over %d problems: %.3g", len(problems), worst)
}

const cvxpyRebalanceScript = `
import json, sys
import numpy as np
import cvxpy as cp

problems = json.load(sys.stdin)
out = []
for p in problems:
    sigma = np.array(p["cov"], dtype=float)
    mu = np.array(p["mean"], dtype=float)
    w0 = np.array(p["w0"], dtype=float)
    cost = np.array(p["cost"], dtype=float)
    n = sigma.shape[0]
    w = cp.Variable(n)
    trade = cp.norm1(w - w0)
    objective = cp.Maximize(mu @ w - p["lambda"] * cp.quad_form(w, cp.psd_wrap(sigma)) - cost @ cp.abs(w - w0))
    constraints = [cp.sum(w) == p["net"], w >= np.array(p["lo"]), w <= np.array(p["hi"]),
                   trade <= p["turnover"], cp.norm1(w) <= p["gross"],
                   cp.sum(cp.pos(w)) <= p["long"], cp.sum(cp.neg(w)) <= p["short"],
                   np.array(p["eq"]) @ w == 0]
    cp.Problem(objective, constraints).solve(solver=cp.CLARABEL, tol_gap_abs=1e-12, tol_gap_rel=1e-12, tol_feas=1e-12)
    weights = np.array(w.value, dtype=float)
    out.append(float(mu @ weights - p["lambda"] * weights @ sigma @ weights - cost @ np.abs(weights - w0)))
print(json.dumps(out))
`

type cvxpyRebalanceProblem struct {
	Cov      [][]float64 `json:"cov"`
	Mean     []float64   `json:"mean"`
	W0       []float64   `json:"w0"`
	Cost     []float64   `json:"cost"`
	Lambda   float64     `json:"lambda"`
	Net      float64     `json:"net"`
	Lo       []float64   `json:"lo"`
	Hi       []float64   `json:"hi"`
	Turnover float64     `json:"turnover"`
	Gross    float64     `json:"gross"`
	Long     float64     `json:"long"`
	Short    float64     `json:"short"`
	Eq       []float64   `json:"eq"`
}

// TestRebalanceAgreesWithCVXPY solves random utility problems with every
// rebalancing constraint at once, in both a long-biased and a dollar-neutral
// form, and compares the utility with cvxpy's. Opt-in like the test above.
func TestRebalanceAgreesWithCVXPY(t *testing.T) {
	const verification = "the rebalancing comparison against cvxpy"
	if os.Getenv("INSYRA_RUN_CVXPY") != "1" && !reftest.Strict() {
		t.Skipf("set INSYRA_RUN_CVXPY=1 or %s=1 to run %s", reftest.StrictEnv, verification)
	}
	python := filepath.Join(os.Getenv("HOME"), ".cache", "insyra-crosslang-venv", "bin", "python3")
	if _, err := os.Stat(python); err != nil {
		found, lookErr := exec.LookPath("python3")
		if lookErr != nil {
			reftest.Missing(t, "python3", verification, lookErr)
			return
		}
		python = found
	}
	probe := exec.Command(python, "-c", "import cvxpy, numpy")
	var probeErr bytes.Buffer
	probe.Stderr = &probeErr
	if err := probe.Run(); err != nil {
		reftest.MissingOutput(t, "python3 with cvxpy", verification, err, probeErr.Bytes())
		return
	}

	rng := rand.New(rand.NewSource(20261128))
	var problems []cvxpyRebalanceProblem
	for c := range 30 {
		n := 6 + rng.Intn(6)
		p := cvxpyRebalanceProblem{Cov: randomPSDCovariance(rng, n), Lambda: 0.5 + 4*rng.Float64(),
			Mean: make([]float64, n), W0: make([]float64, n), Cost: make([]float64, n),
			Lo: make([]float64, n), Hi: make([]float64, n), Eq: make([]float64, n)}
		neutral := c%2 == 1
		for i := range n {
			p.Mean[i] = 0.02 * rng.NormFloat64()
			p.Cost[i] = 0.002 * rng.Float64()
			p.Lo[i], p.Hi[i] = -0.3, 0.4
			p.Eq[i] = rng.NormFloat64() // a factor the book is neutral to
			p.W0[i] = 1 / float64(n)
		}
		// Centre the factor so the equal-weight holdings are already neutral
		// to it and every problem is feasible.
		centre := 0.0
		for _, e := range p.Eq {
			centre += e / float64(n)
		}
		for i := range p.Eq {
			p.Eq[i] -= centre
		}
		if neutral {
			p.Net, p.Turnover, p.Gross, p.Long, p.Short = 0, 1.5, 1, 0.6, 0.6
			for i := range n {
				p.W0[i] = 0
			}
		} else {
			p.Net, p.Turnover, p.Gross, p.Long, p.Short = 1, 0.6, 1.5, 1.3, 0.3
		}
		problems = append(problems, p)
	}
	payload, err := json.Marshal(problems)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(python, "-c", cvxpyRebalanceScript)
	command.Stdin = bytes.NewReader(payload)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("cvxpy run failed: %v: %s", err, stderr.String())
	}
	var reference []float64
	if err := json.Unmarshal(stdout.Bytes(), &reference); err != nil || len(reference) != len(problems) {
		t.Fatalf("decode cvxpy output %q: %v", stdout.String(), err)
	}

	worst := 0.0
	for i, p := range problems {
		result, err := OptimizePortfolioMoments(p.Mean, p.Cov, nil, PortfolioConfig{
			Objective: MaximumUtility, RiskAversion: p.Lambda, CurrentWeights: p.W0, TransactionCostRate: p.Cost,
			MinWeight: p.Lo, MaxWeight: p.Hi, NetExposure: &p.Net, MaxTurnover: &p.Turnover,
			MaxGrossExposure: &p.Gross, MaxLongExposure: &p.Long, MaxShortExposure: &p.Short,
			Equalities: []LinearConstraint{{Coefficients: p.Eq}},
		})
		if err != nil {
			t.Fatalf("problem %d: %v", i, err)
		}
		if !result.Converged {
			t.Errorf("problem %d: Converged = false after %d iterations", i, result.Iterations)
		}
		value := dotFloat(p.Mean, result.Weights) - p.Lambda*result.Variance - result.TransactionCost
		difference := math.Abs(value - reference[i])
		worst = math.Max(worst, difference)
		if difference > 1e-8 {
			t.Errorf("problem %d: utility %.17g vs cvxpy %.17g, difference %.3g", i, value, reference[i], difference)
		}
	}
	t.Logf("largest utility difference against cvxpy over %d problems: %.3g", len(problems), worst)
}
