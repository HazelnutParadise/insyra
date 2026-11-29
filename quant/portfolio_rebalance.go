package quant

import (
	"fmt"
	"math"
)

// LinearConstraint is one row of the linear equalities A w = b that
// PortfolioConfig.Equalities adds: Coefficients·w = Value. Industry
// neutrality is one row per industry, 1 for the industry's assets and 0
// elsewhere, with Value 0; market-beta neutrality is the betas with Value 0.
type LinearConstraint struct {
	// Coefficients holds one coefficient per asset in table-column order.
	Coefficients []float64
	// Value is the right-hand side.
	Value float64
}

// rebalanceSpec is the validated form of the fields #708 added.
type rebalanceSpec struct {
	w0           []float64 // never nil; zeros when CurrentWeights is nil
	cost         []float64 // nil when no asset has a cost
	turnover     *float64
	net          float64
	gross        *float64
	long         *float64
	short        *float64
	equalities   []LinearConstraint
	riskAversion float64
}

// general reports whether the problem needs the interior-point solver. It is
// decided by meaning, not by which fields are set: NetExposure 1, or
// CurrentWeights with no cap or cost, is the problem the projected gradient
// already solves, and those weights stay bit-identical to before.
func (r rebalanceSpec) general(objective PortfolioObjective) bool {
	return objective == MaximumUtility || r.cost != nil || r.turnover != nil || r.net != 1 ||
		r.gross != nil || r.long != nil || r.short != nil || len(r.equalities) > 0
}

// tradeVariables reports whether the layout needs |w - w0| as variables.
func (r rebalanceSpec) tradeVariables() bool { return r.cost != nil || r.turnover != nil }

func checkFinite(label, field string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("%s: %s is not finite", label, field)
	}
	return nil
}

func checkVector(label, field string, v []float64, n int) error {
	if len(v) != n {
		return fmt.Errorf("%s: %s has %d entries for %d assets", label, field, len(v), n)
	}
	for i, x := range v {
		if err := checkFinite(label, fmt.Sprintf("%s[%d]", field, i), x); err != nil {
			return err
		}
	}
	return nil
}

// resolveRebalance validates the rebalancing fields of cfg against n assets
// and against what objective accepts. frontier is true for EfficientFrontier,
// which solves only minimum-variance and target-return problems.
func resolveRebalance(label string, n int, cfg PortfolioConfig, frontier bool) (rebalanceSpec, error) {
	spec := rebalanceSpec{w0: make([]float64, n), net: 1, turnover: cfg.MaxTurnover,
		gross: cfg.MaxGrossExposure, long: cfg.MaxLongExposure, short: cfg.MaxShortExposure,
		equalities: cfg.Equalities, riskAversion: cfg.RiskAversion}

	if cfg.CurrentWeights != nil {
		if err := checkVector(label, "CurrentWeights", cfg.CurrentWeights, n); err != nil {
			return spec, err
		}
		copy(spec.w0, cfg.CurrentWeights)
	}
	if cfg.TransactionCostRate != nil {
		if err := checkVector(label, "TransactionCostRate", cfg.TransactionCostRate, n); err != nil {
			return spec, err
		}
		any := false
		for i, c := range cfg.TransactionCostRate {
			if c < 0 {
				return spec, fmt.Errorf("%s: TransactionCostRate[%d] is %g, a cost cannot be negative", label, i, c)
			}
			any = any || c > 0
		}
		if any {
			spec.cost = append([]float64(nil), cfg.TransactionCostRate...)
		}
	}
	if cfg.NetExposure != nil {
		if err := checkFinite(label, "NetExposure", *cfg.NetExposure); err != nil {
			return spec, err
		}
		spec.net = *cfg.NetExposure
	}
	for _, field := range []struct {
		name string
		v    *float64
	}{{"MaxTurnover", cfg.MaxTurnover}, {"MaxGrossExposure", cfg.MaxGrossExposure}, {"MaxLongExposure", cfg.MaxLongExposure}, {"MaxShortExposure", cfg.MaxShortExposure}} {
		if field.v == nil {
			continue
		}
		if err := checkFinite(label, field.name, *field.v); err != nil {
			return spec, err
		}
		if *field.v < 0 {
			return spec, fmt.Errorf("%s: %s is %g, a limit cannot be negative", label, field.name, *field.v)
		}
	}
	for r, row := range cfg.Equalities {
		if err := checkVector(label, fmt.Sprintf("Equalities[%d].Coefficients", r), row.Coefficients, n); err != nil {
			return spec, err
		}
		if err := checkFinite(label, fmt.Sprintf("Equalities[%d].Value", r), row.Value); err != nil {
			return spec, err
		}
	}
	if err := checkFinite(label, "RiskAversion", cfg.RiskAversion); err != nil {
		return spec, err
	}
	if err := checkFinite(label, "RiskFreeRate", cfg.RiskFreeRate); err != nil {
		return spec, err
	}
	if !frontier && cfg.Objective == TargetReturn {
		if err := checkFinite(label, "TargetReturn", cfg.TargetReturn); err != nil {
			return spec, err
		}
	}

	utility := cfg.Objective == MaximumUtility && !frontier
	switch {
	case utility && cfg.RiskAversion <= 0:
		return spec, fmt.Errorf("%s: MaximumUtility needs a positive RiskAversion, got %g", label, cfg.RiskAversion)
	case !utility && cfg.RiskAversion != 0:
		return spec, fmt.Errorf("%s: RiskAversion is used only by MaximumUtility; leave it 0", label)
	case !utility && spec.cost != nil:
		return spec, fmt.Errorf("%s: TransactionCostRate is used only by MaximumUtility, whose objective is in return units; leave it nil", label)
	}
	if !frontier && cfg.Objective == MaximumSharpe && spec.general(cfg.Objective) {
		return spec, fmt.Errorf("%s: MaximumSharpe does not support MaxTurnover, NetExposure other than 1, the exposure limits or Equalities yet", label)
	}
	return spec, nil
}

// checkRebalanceBounds refuses limits no portfolio within the bounds can meet,
// with a message that names them; the remaining infeasible combinations are
// found by the solver.
func checkRebalanceBounds(label string, spec rebalanceSpec, lo, hi []float64, defaultMin bool) error {
	if defaultMin && spec.net <= 0 {
		return fmt.Errorf("%s: NetExposure %g needs short positions, but MinWeight is nil, which keeps every weight at 0 or above; give MinWeight a negative bound", label, spec.net)
	}
	const slack = 1e-12
	forcedLong, forcedShort, held := 0.0, 0.0, 0.0
	for i := range lo {
		forcedLong += math.Max(lo[i], 0)
		forcedShort += math.Max(-hi[i], 0)
		held += spec.w0[i]
	}
	if spec.turnover != nil && *spec.turnover < math.Abs(spec.net-held)-slack {
		return fmt.Errorf("%s: MaxTurnover %g is below %g, the trade needed to take CurrentWeights (sum %g) to NetExposure %g", label, *spec.turnover, math.Abs(spec.net-held), held, spec.net)
	}
	if spec.long != nil {
		if need := math.Max(forcedLong, spec.net); *spec.long < need-slack {
			return fmt.Errorf("%s: MaxLongExposure %g is below %g, the long exposure the bounds and NetExposure require", label, *spec.long, need)
		}
	}
	if spec.short != nil {
		if need := math.Max(forcedShort, -spec.net); *spec.short < need-slack {
			return fmt.Errorf("%s: MaxShortExposure %g is below %g, the short exposure the bounds and NetExposure require", label, *spec.short, need)
		}
	}
	if spec.gross != nil {
		if need := math.Max(forcedLong+forcedShort, math.Abs(spec.net)); *spec.gross < need-slack {
			return fmt.Errorf("%s: MaxGrossExposure %g is below %g, the gross exposure the bounds and NetExposure require", label, *spec.gross, need)
		}
	}
	return nil
}

// addRebalanceStats fills the trade and exposure fields of a result and
// measures SharpeRatio against the risk-free return of the capital actually
// invested, NetExposure times RiskFreeRate.
func addRebalanceStats(result *PortfolioResult, spec rebalanceSpec, riskFreeRate float64) {
	for i, w := range result.Weights {
		trade := math.Abs(w - spec.w0[i])
		result.Turnover += trade
		if spec.cost != nil {
			result.TransactionCost += spec.cost[i] * trade
		}
		if w > 0 {
			result.LongExposure += w
		} else {
			result.ShortExposure -= w
		}
	}
	result.GrossExposure = result.LongExposure + result.ShortExposure
	if spec.net != 1 && result.Volatility > 0 {
		result.SharpeRatio = (result.ExpectedReturn - spec.net*riskFreeRate) / result.Volatility
	}
}

// keepCurrentWeights handles MaxTurnover 0, whose only candidate is w0: an
// interior-point method has no interior to work in there, so w0 is checked
// against every constraint instead.
func keepCurrentWeights(label string, spec rebalanceSpec, mean, lo, hi []float64, target *float64) error {
	const tol = 1e-9
	sum := 0.0
	long, short := 0.0, 0.0
	for i, w := range spec.w0 {
		if w < lo[i]-tol || w > hi[i]+tol {
			return fmt.Errorf("%s: MaxTurnover 0 keeps CurrentWeights, but CurrentWeights[%d] = %g is outside [%g, %g]", label, i, w, lo[i], hi[i])
		}
		sum += w
		long += math.Max(w, 0)
		short += math.Max(-w, 0)
	}
	if math.Abs(sum-spec.net) > tol {
		return fmt.Errorf("%s: MaxTurnover 0 keeps CurrentWeights, which sum to %g, not NetExposure %g", label, sum, spec.net)
	}
	for _, cap := range []struct {
		kind  string
		limit *float64
		value float64
	}{{"long", spec.long, long}, {"short", spec.short, short}, {"gross", spec.gross, long + short}} {
		if cap.limit != nil && cap.value > *cap.limit+tol {
			return fmt.Errorf("%s: MaxTurnover 0 keeps CurrentWeights, whose %s exposure %g is above the limit %g", label, cap.kind, cap.value, *cap.limit)
		}
	}
	for r, row := range spec.equalities {
		if v := dotFloat(row.Coefficients, spec.w0); math.Abs(v-row.Value) > tol*math.Max(1, maxAbs(row.Coefficients)) {
			return fmt.Errorf("%s: MaxTurnover 0 keeps CurrentWeights, which give %g in Equalities[%d], not %g", label, v, r, row.Value)
		}
	}
	if target != nil {
		if v := dotFloat(mean, spec.w0); math.Abs(v-*target) > tol*math.Max(1, maxAbs(mean)) {
			return fmt.Errorf("%s: MaxTurnover 0 keeps CurrentWeights, whose expected return %g is not TargetReturn %g", label, v, *target)
		}
	}
	return nil
}

// generalProblem builds and solves the interior-point problems for one
// validated configuration.
type generalProblem struct {
	label         string
	base          *portfolioProblem // scaled covariance, bounds, tolerances
	spec          rebalanceSpec
	tolerance     float64
	maxIterations int
	iterations    int
	converged     bool
	target        *float64 // the target-return equality of the solve in progress
}

// generalObjective selects what one solve minimises.
type generalObjective int

const (
	minimiseVariance generalObjective = iota
	maximiseUtility
	minimiseReturn
	maximiseReturn
	findFeasible // no objective: only the constraints
)

func newGeneralProblem(label string, base *portfolioProblem, spec rebalanceSpec, cfg PortfolioConfig) *generalProblem {
	tolerance := cfg.Tolerance
	if tolerance <= 0 {
		tolerance = 1e-10
	}
	maxIterations := cfg.MaxIterations
	if maxIterations <= 0 {
		maxIterations = 200
	}
	return &generalProblem{label: label, base: base, spec: spec, tolerance: tolerance, maxIterations: maxIterations, converged: true}
}

// build lays the problem out for the interior-point solver. target, when not
// nil, adds the equality mu'w = *target.
func (g *generalProblem) build(objective generalObjective, target *float64) (*interiorQP, error) {
	p := g.base
	spec := g.spec
	n := len(p.mean)
	qp := &interiorQP{n: n}

	auxStart := func() int { return n + len(qp.partner) }
	newGroup := func() int {
		start := auxStart()
		for i := range n {
			qp.partner = append(qp.partner, i)
		}
		return start
	}
	trade, long, short := -1, -1, -1
	if spec.tradeVariables() {
		trade = newGroup()
	}
	if spec.gross != nil || spec.long != nil {
		long = newGroup()
	}
	if spec.gross != nil || spec.short != nil {
		short = newGroup()
	}
	nx := auxStart()

	addRow := func(index []int, value []float64, h float64) {
		qp.G = append(qp.G, qpRow{index: index, value: value})
		qp.h = append(qp.h, h)
	}
	for i := range n {
		addRow([]int{i}, []float64{1}, p.hi[i])
		addRow([]int{i}, []float64{-1}, -p.lo[i])
	}
	capRow := func(groups []int, limit float64) {
		var index []int
		var value []float64
		for _, start := range groups {
			for i := range n {
				index = append(index, start+i)
				value = append(value, 1)
			}
		}
		addRow(index, value, limit)
	}
	if trade >= 0 {
		for i := range n {
			addRow([]int{i, trade + i}, []float64{1, -1}, spec.w0[i])
			addRow([]int{i, trade + i}, []float64{-1, -1}, -spec.w0[i])
		}
		if spec.turnover != nil {
			capRow([]int{trade}, *spec.turnover)
		}
	}
	if long >= 0 {
		for i := range n {
			addRow([]int{i, long + i}, []float64{1, -1}, 0)
			addRow([]int{long + i}, []float64{-1}, 0)
		}
	}
	if short >= 0 {
		for i := range n {
			addRow([]int{i, short + i}, []float64{-1, -1}, 0)
			addRow([]int{short + i}, []float64{-1}, 0)
		}
	}
	if spec.long != nil {
		capRow([]int{long}, *spec.long)
	}
	if spec.short != nil {
		capRow([]int{short}, *spec.short)
	}
	if spec.gross != nil {
		capRow([]int{long, short}, *spec.gross)
	}

	qp.q = make([]float64, nx)
	switch objective {
	case minimiseVariance:
		qp.P = scaledMatrix(p.cov, 2)
	case maximiseUtility:
		// λ w'Σw − μ'w + Σ c t, divided by its largest coefficient so the
		// solver's tolerances are relative to the problem.
		quadratic := 2 * spec.riskAversion * p.covScale
		scale := math.Max(quadratic, math.Max(maxAbs(p.mean), maxAbs(spec.cost)))
		if scale == 0 {
			scale = 1
		}
		qp.P = scaledMatrix(p.cov, quadratic/scale)
		for i := range n {
			qp.q[i] = -p.mean[i] / scale
			if spec.cost != nil {
				qp.q[trade+i] = spec.cost[i] / scale
			}
		}
	case minimiseReturn, maximiseReturn:
		sign := 1.0
		if objective == maximiseReturn {
			sign = -1
		}
		scale := maxAbs(p.mean)
		for i := range n {
			qp.q[i] = sign * p.mean[i] / scale
		}
	}

	rows := []LinearConstraint{{Coefficients: ones(n), Value: spec.net}}
	names := []string{"NetExposure"}
	if target != nil {
		rows = append(rows, LinearConstraint{Coefficients: p.mean, Value: *target})
		names = append(names, "TargetReturn")
	}
	for k, row := range spec.equalities {
		rows = append(rows, row)
		names = append(names, fmt.Sprintf("Equalities[%d]", k))
	}
	A, b, err := independentRows(g.label, rows, names)
	if err != nil {
		return nil, err
	}
	qp.A, qp.b = A, b
	return qp, nil
}

func ones(n int) []float64 {
	v := make([]float64, n)
	for i := range v {
		v[i] = 1
	}
	return v
}

func scaledMatrix(m [][]float64, factor float64) [][]float64 {
	out := make([][]float64, len(m))
	for i := range m {
		out[i] = make([]float64, len(m[i]))
		for j := range m[i] {
			out[i][j] = factor * m[i][j]
		}
	}
	return out
}

// independentRows scales each equality to unit largest coefficient and drops
// the ones the earlier rows already imply, such as an industry-neutral set
// that covers every asset together with NetExposure 0. A row the earlier ones
// contradict is an error.
// names[r] says where row r came from, for the error messages.
func independentRows(label string, rows []LinearConstraint, names []string) ([]qpRow, []float64, error) {
	var kept [][]float64 // orthonormal basis of the kept rows
	var basisB []float64 // the right-hand side carried along with the basis
	var A []qpRow
	var b []float64
	for r, row := range rows {
		scale := maxAbs(row.Coefficients)
		if scale == 0 {
			if row.Value != 0 {
				return nil, nil, fmt.Errorf("%s: %s has all coefficients 0 but Value %g", label, names[r], row.Value)
			}
			continue
		}
		v := make([]float64, len(row.Coefficients))
		for i := range v {
			v[i] = row.Coefficients[i] / scale
		}
		value := row.Value / scale
		residual := append([]float64(nil), v...)
		residualB := value
		for k, basis := range kept {
			c := dotFloat(basis, residual)
			for i := range residual {
				residual[i] -= c * basis[i]
			}
			residualB -= c * basisB[k]
		}
		norm := math.Sqrt(dotFloat(residual, residual))
		if norm <= 1e-10 {
			if math.Abs(residualB) > 1e-9*math.Max(1, math.Abs(value)) {
				return nil, nil, fmt.Errorf("%s: %s contradicts the equality constraints before it", label, names[r])
			}
			continue
		}
		for i := range residual {
			residual[i] /= norm
		}
		kept = append(kept, residual)
		basisB = append(basisB, residualB/norm)
		index := make([]int, 0, len(v))
		values := make([]float64, 0, len(v))
		for i, x := range v {
			if x != 0 {
				index = append(index, i)
				values = append(values, x)
			}
		}
		A = append(A, qpRow{index: index, value: values})
		b = append(b, value)
	}
	return A, b, nil
}

// run solves one problem and folds its iteration count and convergence into g.
func (g *generalProblem) run(objective generalObjective, target *float64) ([]float64, error) {
	return g.runWith(objective, target, g.maxIterations)
}

func (g *generalProblem) runWith(objective generalObjective, target *float64, maxIterations int) ([]float64, error) {
	g.target = target
	qp, err := g.build(objective, target)
	if err != nil {
		return nil, err
	}
	result, err := qp.solve(g.tolerance, maxIterations)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", g.label, err)
	}
	g.iterations += result.iterations
	if !result.converged {
		// Stopping short is not evidence that no portfolio exists, and a
		// small violation is not evidence that one does. A dedicated
		// feasibility solve with its own budget decides.
		feasible, err := g.feasible()
		if err != nil {
			return nil, err
		}
		if !feasible {
			return nil, fmt.Errorf("%s: no portfolio meets every constraint together", g.label)
		}
		g.converged = false
	}
	return result.x[:len(g.base.mean)], nil
}

// internalIterations is the budget of the solves the caller did not ask for
// (the feasibility check and the attainable-range linear programs), so a
// small MaxIterations limits only the answer, not the checks around it.
const internalIterations = 200

// feasible reports whether some portfolio meets every constraint: the same
// constraints with nothing to minimise, solved to the default tolerance. An
// infeasible-start interior-point method converges on a feasible problem and
// cannot on an infeasible one, whose residual stays at the size of the
// infeasibility.
func (g *generalProblem) feasible() (bool, error) {
	qp, err := g.build(findFeasible, g.target)
	if err != nil {
		return false, err
	}
	result, err := qp.solve(1e-10, internalIterations)
	if err != nil {
		return false, fmt.Errorf("%s: %w", g.label, err)
	}
	return result.converged, nil
}

// returnRange is the lowest and highest mu'w under every constraint, each a
// linear program.
func (g *generalProblem) returnRange() (float64, float64, error) {
	if maxAbs(g.base.mean) == 0 {
		return 0, 0, nil
	}
	budget := max(g.maxIterations, internalIterations)
	low, err := g.runWith(minimiseReturn, nil, budget)
	if err != nil {
		return 0, 0, err
	}
	high, err := g.runWith(maximiseReturn, nil, budget)
	if err != nil {
		return 0, 0, err
	}
	return dotFloat(g.base.mean, low), dotFloat(g.base.mean, high), nil
}

// targetInside moves a target at either end of the attainable range a little
// inside it. At the very end the feasible set is one face of the polytope,
// with no interior for the solver to stand in; the expected return returned
// there differs from the endpoint by 1e-10 of the range.
func targetInside(target, low, high float64) float64 {
	margin := 1e-10 * (high - low)
	if high-low <= 0 {
		return target
	}
	return math.Min(math.Max(target, low+margin), high-margin)
}

// solveTarget checks target against the attainable range and solves it.
func (g *generalProblem) solveTarget(target float64) ([]float64, error) {
	low, high, err := g.returnRange()
	if err != nil {
		return nil, err
	}
	margin := 1e-9 * math.Max(math.Abs(high), math.Abs(low))
	if target < low-margin || target > high+margin {
		return nil, fmt.Errorf("%s: TargetReturn %g is outside the attainable range [%g, %g] under the given constraints", g.label, target, low, high)
	}
	inside := targetInside(target, low, high)
	return g.run(minimiseVariance, &inside)
}

// generalOptimize solves one objective with the interior-point method.
func generalOptimize(label string, problem *portfolioProblem, spec rebalanceSpec, names []string, cfg PortfolioConfig) (*PortfolioResult, error) {
	g := newGeneralProblem(label, problem, spec, cfg)
	var (
		weights []float64
		err     error
	)
	if spec.turnover != nil && *spec.turnover == 0 {
		var target *float64
		if cfg.Objective == TargetReturn {
			target = &cfg.TargetReturn
		}
		if err := keepCurrentWeights(label, spec, problem.mean, problem.lo, problem.hi, target); err != nil {
			return nil, err
		}
		weights = append([]float64(nil), spec.w0...)
	} else {
		switch cfg.Objective {
		case MinimumVariance:
			weights, err = g.run(minimiseVariance, nil)
		case TargetReturn:
			weights, err = g.solveTarget(cfg.TargetReturn)
		case MaximumUtility:
			weights, err = g.run(maximiseUtility, nil)
		default:
			return nil, fmt.Errorf("%s: unknown Objective %v", label, cfg.Objective)
		}
		if err != nil {
			return nil, err
		}
	}
	result := problem.result(weights, names, cfg.RiskFreeRate, g.iterations, g.converged)
	addRebalanceStats(&result, spec, cfg.RiskFreeRate)
	return &result, nil
}

// generalFrontier is EfficientFrontier under the rebalancing constraints.
func generalFrontier(label string, problem *portfolioProblem, spec rebalanceSpec, names []string, points int, cfg PortfolioConfig) ([]PortfolioResult, error) {
	results := make([]PortfolioResult, points)
	if spec.turnover != nil && *spec.turnover == 0 {
		if err := keepCurrentWeights(label, spec, problem.mean, problem.lo, problem.hi, nil); err != nil {
			return nil, err
		}
		for i := range results {
			results[i] = problem.result(spec.w0, names, cfg.RiskFreeRate, 0, true)
			addRebalanceStats(&results[i], spec, cfg.RiskFreeRate)
		}
		return results, nil
	}

	g := newGeneralProblem(label, problem, spec, cfg)
	base, err := g.run(minimiseVariance, nil)
	if err != nil {
		return nil, err
	}
	results[0] = problem.result(base, names, cfg.RiskFreeRate, g.iterations, g.converged)
	addRebalanceStats(&results[0], spec, cfg.RiskFreeRate)
	low := dotFloat(problem.mean, base)
	_, high, err := g.returnRange()
	if err != nil {
		return nil, err
	}
	if high < low {
		high = low
	}
	for i := 1; i < points; i++ {
		g.iterations, g.converged = 0, true
		target := low + (high-low)*float64(i)/float64(points-1)
		target = targetInside(target, low, high)
		weights, err := g.run(minimiseVariance, &target)
		if err != nil {
			return nil, err
		}
		results[i] = problem.result(weights, names, cfg.RiskFreeRate, g.iterations, g.converged)
		addRebalanceStats(&results[i], spec, cfg.RiskFreeRate)
	}
	return results, nil
}
