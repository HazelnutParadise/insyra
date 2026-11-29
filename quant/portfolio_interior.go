package quant

import (
	"errors"
	"fmt"
	"math"

	"gonum.org/v1/gonum/mat"
)

// This file holds the general solver behind the constraints OptimizePortfolio
// gained for rebalancing (#708): a dense primal-dual interior-point method for
// the convex quadratic program
//
//	minimise  ½ x'Px + q'x   subject to   A x = b,  G x <= h,
//
// using Mehrotra's predictor-corrector (Nocedal and Wright, Numerical
// Optimization, 2nd ed., 2006, §16.6, Algorithm 16.4) with the starting point
// CVXOPT's coneqp uses. Every quantity it depends on is computed in a fixed
// order with no timing or randomness, so a run is repeatable.
//
// The variables are x = (w, a): the n weights first, then auxiliary variables
// that each belong to one weight (its partner) — the trade size |w - w0| or
// the long and short parts of a weight. A constraint row touches either one
// weight and at most its own auxiliary variable, or only auxiliary variables
// (the turnover and exposure caps, few in number); equality rows touch only
// weights. That structure lets the Newton system be reduced to an n-by-n
// matrix however many auxiliary variables there are, so a step costs about
// n³/3 operations rather than (4n)³/3.

// qpRow is one row of a constraint matrix, stored sparse.
type qpRow struct {
	index []int
	value []float64
}

func (r qpRow) dot(x []float64) float64 {
	sum := 0.0
	for k, i := range r.index {
		sum += r.value[k] * x[i]
	}
	return sum
}

// addTo adds scale times the row to out.
func (r qpRow) addTo(out []float64, scale float64) {
	for k, i := range r.index {
		out[i] += scale * r.value[k]
	}
}

// interiorQP is a problem in the layout described above.
type interiorQP struct {
	n       int
	partner []int       // partner[k] is the weight auxiliary variable k belongs to
	P       [][]float64 // n×n, acting on the weights only; nil means 0
	q       []float64   // n + len(partner)
	A       []qpRow     // equality rows, linearly independent, weights only
	b       []float64
	G       []qpRow // inequality rows
	h       []float64
}

type qpResult struct {
	x          []float64
	iterations int
	converged  bool
	// primalResidual is the largest equality or inequality violation of x,
	// relative to the size of the right-hand side.
	primalResidual float64
}

// rowShape classifies an inequality row: simple rows touch at most one
// weight and at most its partner, cap rows touch auxiliary variables only.
type rowShape struct {
	cap       bool
	weight    int // -1 when the row has no weight entry
	weightVal float64
	aux       int // -1 when the row has no auxiliary entry
	auxVal    float64
}

func (qp *interiorQP) shapes() ([]rowShape, error) {
	shapes := make([]rowShape, len(qp.G))
	for j, row := range qp.G {
		s := rowShape{weight: -1, aux: -1}
		weights, aux := 0, 0
		for k, i := range row.index {
			if i < qp.n {
				weights++
				s.weight, s.weightVal = i, row.value[k]
			} else {
				aux++
				s.aux, s.auxVal = i-qp.n, row.value[k]
			}
		}
		switch {
		case weights == 0 && aux > 1:
			s.cap = true
		case weights <= 1 && aux <= 1:
			if weights == 1 && aux == 1 && qp.partner[s.aux] != s.weight {
				return nil, fmt.Errorf("internal: inequality row %d ties weight %d to the auxiliary variable of weight %d", j, s.weight, qp.partner[s.aux])
			}
		default:
			return nil, fmt.Errorf("internal: inequality row %d has %d weight and %d auxiliary entries", j, weights, aux)
		}
		shapes[j] = s
	}
	for j, row := range qp.A {
		for _, i := range row.index {
			if i >= qp.n {
				return nil, fmt.Errorf("internal: equality row %d touches an auxiliary variable", j)
			}
		}
	}
	return shapes, nil
}

// kktFactor solves the reduced Newton system
//
//	[H  A'] [dx]   [r1]
//	[A  0 ] [dy] = [r2],   H = P + G' diag(d) G,
//
// for one set of weights d. H is split into the weight block, the coupling of
// each auxiliary variable to its partner (hwa), a diagonal auxiliary block
// (daa) and the cap rows, a low-rank term U diag(c) U'. The auxiliary block is
// removed by the Woodbury identity, leaving the n×n Schur complement S.
type kktFactor struct {
	qp      *interiorQP
	daa     []float64
	hwa     []float64
	u       [][]float64 // cap columns over the auxiliary variables
	kChol   mat.Cholesky
	schur   mat.Cholesky
	sinvAt  [][]float64 // S⁻¹ a_i' for every equality row
	yChol   mat.Cholesky
	numAux  int
	numCaps int
}

var errSingularSystem = errors.New("the Newton system is singular")

// usable reports whether a gonum solve produced a solution: a mat.Condition
// error is only a warning that the matrix is ill conditioned, which the
// Newton systems of an interior-point method always become near the end.
func usable(err error) bool {
	var condition mat.Condition
	return err == nil || errors.As(err, &condition)
}

func (qp *interiorQP) factor(shapes []rowShape, d []float64) (*kktFactor, error) {
	n, na := qp.n, len(qp.partner)
	f := &kktFactor{qp: qp, daa: make([]float64, na), hwa: make([]float64, na), numAux: na}

	schur := mat.NewSymDense(n, nil)
	if qp.P != nil {
		for i := range n {
			for j := i; j < n; j++ {
				schur.SetSym(i, j, qp.P[i][j])
			}
		}
	}

	// Rows on one auxiliary variable, kept to apply the Lagrange identity
	// below; caps go to the low-rank term.
	type pair struct{ d, vw, va float64 }
	perAux := make([][]pair, na)
	var capWeights []float64
	for j, s := range shapes {
		if s.cap {
			col := make([]float64, na)
			for k, i := range qp.G[j].index {
				col[i-n] = qp.G[j].value[k]
			}
			f.u = append(f.u, col)
			capWeights = append(capWeights, d[j])
			continue
		}
		if s.aux < 0 {
			if s.weight >= 0 {
				schur.SetSym(s.weight, s.weight, schur.At(s.weight, s.weight)+d[j]*s.weightVal*s.weightVal)
			}
			continue
		}
		vw := 0.0
		if s.weight >= 0 {
			vw = s.weightVal
		}
		perAux[s.aux] = append(perAux[s.aux], pair{d[j], vw, s.auxVal})
		f.daa[s.aux] += d[j] * s.auxVal * s.auxVal
		f.hwa[s.aux] += d[j] * vw * s.auxVal
	}
	f.numCaps = len(f.u)

	// Eliminating auxiliary variable k adds Σ d vw² − hwa²/daa to its partner's
	// diagonal. Written by the Lagrange identity as
	// Σ_{j<l} d_j d_l (vw_j va_l − vw_l va_j)² / daa, it has no cancellation
	// even when one row's weight is many orders larger than another's.
	for k, rows := range perAux {
		if f.daa[k] <= 0 {
			return nil, errSingularSystem
		}
		sum := 0.0
		for a := range rows {
			for b := a + 1; b < len(rows); b++ {
				cross := rows[a].vw*rows[b].va - rows[b].vw*rows[a].va
				sum += rows[a].d * rows[b].d * cross * cross
			}
		}
		i := qp.partner[k]
		schur.SetSym(i, i, schur.At(i, i)+sum/f.daa[k])
	}

	// The cap rows: S gains V K⁻¹ V' with K = diag(1/c) + U' Daa⁻¹ U and
	// V = B Daa⁻¹ U.
	if r := f.numCaps; r > 0 {
		k := mat.NewSymDense(r, nil)
		for a := range r {
			for b := a; b < r; b++ {
				sum := 0.0
				for m := range na {
					sum += f.u[a][m] * f.u[b][m] / f.daa[m]
				}
				if a == b {
					sum += 1 / capWeights[a]
				}
				k.SetSym(a, b, sum)
			}
		}
		if !f.kChol.Factorize(k) {
			return nil, errSingularSystem
		}
		v := mat.NewDense(n, r, nil)
		for m := range na {
			i := qp.partner[m]
			for c := range r {
				v.Set(i, c, v.At(i, c)+f.hwa[m]*f.u[c][m]/f.daa[m])
			}
		}
		var kinvVt mat.Dense
		if err := f.kChol.SolveTo(&kinvVt, v.T()); !usable(err) {
			return nil, errSingularSystem
		}
		var add mat.Dense
		add.Mul(v, &kinvVt)
		for i := range n {
			for j := i; j < n; j++ {
				schur.SetSym(i, j, schur.At(i, j)+0.5*(add.At(i, j)+add.At(j, i)))
			}
		}
	}

	if !factorizeRegularised(&f.schur, schur) {
		return nil, errSingularSystem
	}

	p := len(qp.A)
	f.sinvAt = make([][]float64, p)
	for r, row := range qp.A {
		col := make([]float64, n)
		row.addTo(col, 1)
		f.sinvAt[r] = f.schurSolve(col)
	}
	y := mat.NewSymDense(p, nil)
	for a := range p {
		for b := a; b < p; b++ {
			y.SetSym(a, b, qp.A[a].dot(f.sinvAt[b]))
		}
	}
	if !factorizeRegularised(&f.yChol, y) {
		return nil, errSingularSystem
	}
	return f, nil
}

// tryFactor is factor for the iterations, where a system that cannot be
// factorized ends the solve with the current iterate instead of an error.
func (qp *interiorQP) tryFactor(shapes []rowShape, d []float64) *kktFactor {
	f, err := qp.factor(shapes, d)
	if err != nil {
		return nil
	}
	return f
}

// factorizeRegularised factorizes m, adding a small multiple of the identity
// when rounding has left it numerically indefinite.
func factorizeRegularised(chol *mat.Cholesky, m *mat.SymDense) bool {
	if chol.Factorize(m) {
		return true
	}
	n := m.SymmetricDim()
	largest := 0.0
	for i := range n {
		largest = math.Max(largest, math.Abs(m.At(i, i)))
	}
	if largest == 0 {
		largest = 1
	}
	for _, shift := range []float64{1e-14, 1e-12, 1e-10} {
		shifted := mat.NewSymDense(n, nil)
		shifted.CopySym(m)
		for i := range n {
			shifted.SetSym(i, i, m.At(i, i)+shift*largest)
		}
		if chol.Factorize(shifted) {
			return true
		}
	}
	return false
}

func (f *kktFactor) schurSolve(rhs []float64) []float64 {
	var out mat.VecDense
	// A factorization that succeeded fails to solve only on a dimension
	// mismatch, which the callers rule out; a condition warning still
	// carries the solution.
	_ = f.schur.SolveVecTo(&out, mat.NewVecDense(len(rhs), rhs))
	return out.RawVector().Data
}

// auxSolve applies M⁻¹ = (Daa + U diag(c) U')⁻¹ by the Woodbury identity.
func (f *kktFactor) auxSolve(v []float64) []float64 {
	out := make([]float64, len(v))
	for m := range v {
		out[m] = v[m] / f.daa[m]
	}
	if f.numCaps == 0 {
		return out
	}
	proj := make([]float64, f.numCaps)
	for c := range f.numCaps {
		proj[c] = dotFloat(f.u[c], out)
	}
	var coef mat.VecDense
	_ = f.kChol.SolveVecTo(&coef, mat.NewVecDense(f.numCaps, proj))
	for c := range f.numCaps {
		w := coef.AtVec(c)
		for m := range out {
			out[m] -= f.u[c][m] * w / f.daa[m]
		}
	}
	return out
}

// solve returns dx and dy for right-hand sides r1 (n + auxiliary) and r2
// (one per equality row).
func (f *kktFactor) solve(r1, r2 []float64) ([]float64, []float64) {
	n := f.qp.n
	t := f.auxSolve(r1[n:])
	rr := append([]float64(nil), r1[:n]...)
	for k, value := range t {
		rr[f.qp.partner[k]] -= f.hwa[k] * value
	}
	sinvRR := f.schurSolve(rr)
	p := len(f.qp.A)
	rhs := make([]float64, p)
	for r := range p {
		rhs[r] = f.qp.A[r].dot(sinvRR) - r2[r]
	}
	var y mat.VecDense
	_ = f.yChol.SolveVecTo(&y, mat.NewVecDense(p, rhs))
	dx := make([]float64, n+f.numAux)
	copy(dx, sinvRR)
	for r := range p {
		yr := y.AtVec(r)
		for i := range n {
			dx[i] -= f.sinvAt[r][i] * yr
		}
	}
	back := append([]float64(nil), r1[n:]...)
	for k := range back {
		back[k] -= f.hwa[k] * dx[f.qp.partner[k]]
	}
	copy(dx[n:], f.auxSolve(back))
	return dx, y.RawVector().Data
}

// hessian applies H = P + G' diag(d) G to x.
func (qp *interiorQP) hessian(d, x []float64) []float64 {
	out := qp.pTimes(x)
	for j, row := range qp.G {
		row.addTo(out, d[j]*row.dot(x))
	}
	return out
}

func (qp *interiorQP) pTimes(x []float64) []float64 {
	out := make([]float64, len(x))
	if qp.P != nil {
		for i := range qp.n {
			out[i] = dotFloat(qp.P[i], x[:qp.n])
		}
	}
	return out
}

// refinedSolve solves the Newton system and improves the answer with one step
// of iterative refinement against the unreduced matrix, which recovers the
// digits the Schur complements lose when d spans many orders of magnitude.
func (qp *interiorQP) refinedSolve(f *kktFactor, d, r1, r2 []float64) ([]float64, []float64) {
	dx, dy := f.solve(r1, r2)
	e1 := qp.hessian(d, dx)
	for r, row := range qp.A {
		row.addTo(e1, dy[r])
	}
	for i := range e1 {
		e1[i] = r1[i] - e1[i]
	}
	e2 := make([]float64, len(qp.A))
	for r, row := range qp.A {
		e2[r] = r2[r] - row.dot(dx)
	}
	cx, cy := f.solve(e1, e2)
	for i := range dx {
		dx[i] += cx[i]
	}
	for r := range dy {
		dy[r] += cy[r]
	}
	return dx, dy
}

func maxAbs(v []float64) float64 {
	m := 0.0
	for _, x := range v {
		m = math.Max(m, math.Abs(x))
	}
	return m
}

// stepTo returns the largest step in (0, 1] that keeps v + step*dv
// nonnegative.
func stepTo(v, dv []float64) float64 {
	step := 1.0
	for i := range v {
		if dv[i] < 0 {
			step = math.Min(step, -v[i]/dv[i])
		}
	}
	return step
}

// solve runs the predictor-corrector method. tolerance bounds the relative
// primal and dual residuals and the relative duality gap.
func (qp *interiorQP) solve(tolerance float64, maxIterations int) (qpResult, error) {
	shapes, err := qp.shapes()
	if err != nil {
		return qpResult{}, err
	}
	nx := len(qp.q)
	mi, p := len(qp.G), len(qp.A)

	// Starting point (CVXOPT coneqp): the solution of the Newton system with
	// unit weights, then slacks and multipliers shifted into the interior.
	ones := make([]float64, mi)
	for j := range ones {
		ones[j] = 1
	}
	f, err := qp.factor(shapes, ones)
	if err != nil {
		return qpResult{}, err
	}
	r1 := make([]float64, nx)
	for i := range r1 {
		r1[i] = -qp.q[i]
	}
	for j, row := range qp.G {
		row.addTo(r1, qp.h[j])
	}
	x, y := qp.refinedSolve(f, ones, r1, append([]float64(nil), qp.b...))
	s := make([]float64, mi)
	z := make([]float64, mi)
	for j, row := range qp.G {
		s[j] = qp.h[j] - row.dot(x)
		z[j] = -s[j]
	}
	shiftInterior(s)
	shiftInterior(z)

	normB, normH, normQ := maxAbs(qp.b), maxAbs(qp.h), maxAbs(qp.q)
	rd := make([]float64, nx)
	rp := make([]float64, p)
	rg := make([]float64, mi)
	residuals := func() (primal, dual, gap float64) {
		px := qp.pTimes(x)
		for i := range rd {
			rd[i] = px[i] + qp.q[i]
		}
		for r, row := range qp.A {
			row.addTo(rd, y[r])
			rp[r] = row.dot(x) - qp.b[r]
		}
		for j, row := range qp.G {
			row.addTo(rd, z[j])
			rg[j] = row.dot(x) + s[j] - qp.h[j]
		}
		primal = math.Max(maxAbs(rp)/(1+normB), maxAbs(rg)/(1+normH))
		dual = maxAbs(rd) / (1 + math.Max(normQ, maxAbs(px)))
		objective := 0.5*dotFloat(px, x) + dotFloat(qp.q, x)
		gap = dotFloat(s, z) / math.Max(1, math.Abs(objective))
		return primal, dual, gap
	}

	violation := func() float64 {
		worst := 0.0
		for r, row := range qp.A {
			worst = math.Max(worst, math.Abs(row.dot(x)-qp.b[r])/(1+normB))
		}
		for j, row := range qp.G {
			worst = math.Max(worst, math.Max(0, row.dot(x)-qp.h[j])/(1+normH))
		}
		return worst
	}

	d := make([]float64, mi)
	iterations := 0
	for iterations < maxIterations {
		primal, dual, gap := residuals()
		if primal <= tolerance && dual <= tolerance && gap <= tolerance {
			return qpResult{x: x, iterations: iterations, converged: true, primalResidual: violation()}, nil
		}
		iterations++
		mu := dotFloat(s, z) / float64(mi)
		for j := range d {
			d[j] = z[j] / s[j]
		}
		f := qp.tryFactor(shapes, d)
		if f == nil {
			// The weights have spread too far for the Newton system to be
			// factorized; the iterate so far is the answer.
			break
		}

		// direction solves the Newton system for complementarity target rc
		// (the right-hand side of Z ds + S dz = rc).
		direction := func(rc []float64) (dx, dy, ds, dz []float64) {
			tmp := make([]float64, mi)
			for j := range tmp {
				tmp[j] = (rc[j] + z[j]*rg[j]) / s[j]
			}
			r1 := make([]float64, nx)
			for i := range r1 {
				r1[i] = -rd[i]
			}
			for j, row := range qp.G {
				row.addTo(r1, -tmp[j])
			}
			r2 := make([]float64, p)
			for r := range r2 {
				r2[r] = -rp[r]
			}
			dx, dy = qp.refinedSolve(f, d, r1, r2)
			ds = make([]float64, mi)
			dz = make([]float64, mi)
			for j, row := range qp.G {
				gdx := row.dot(dx)
				ds[j] = -rg[j] - gdx
				dz[j] = tmp[j] + d[j]*gdx
			}
			return dx, dy, ds, dz
		}

		rc := make([]float64, mi)
		for j := range rc {
			rc[j] = -s[j] * z[j]
		}
		_, _, dsAff, dzAff := direction(rc)
		alphaAff := math.Min(stepTo(s, dsAff), stepTo(z, dzAff))
		muAff := 0.0
		for j := range s {
			muAff += (s[j] + alphaAff*dsAff[j]) * (z[j] + alphaAff*dzAff[j])
		}
		muAff /= float64(mi)
		ratio := muAff / mu
		sigma := ratio * ratio * ratio

		for j := range rc {
			rc[j] = -s[j]*z[j] - dsAff[j]*dzAff[j] + sigma*mu
		}
		dx, dy, ds, dz := direction(rc)
		alpha := math.Min(1, 0.99*math.Min(stepTo(s, ds), stepTo(z, dz)))
		if alpha < 1e-12 {
			break
		}
		for i := range x {
			x[i] += alpha * dx[i]
		}
		for r := range y {
			y[r] += alpha * dy[r]
		}
		for j := range s {
			s[j] += alpha * ds[j]
			z[j] += alpha * dz[j]
		}
	}
	return qpResult{x: x, iterations: iterations, converged: false, primalResidual: violation()}, nil
}

// shiftInterior moves v strictly inside the nonnegative orthant the way
// CVXOPT does: unchanged when already positive, otherwise shifted by
// 1 - min(v).
func shiftInterior(v []float64) {
	smallest := math.Inf(1)
	for _, x := range v {
		smallest = math.Min(smallest, x)
	}
	if smallest > 0 {
		return
	}
	for i := range v {
		v[i] += 1 - smallest
	}
}
