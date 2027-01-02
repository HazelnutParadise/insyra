package ta

import "math"

// The functions in this file compute the same indicators as TA-Lib, from the
// definitions, for the periods and series lengths TA-Lib refuses. Like the
// TA-Lib path, they return NaN for a window that is not full or has no value.

func plainSMA(v []float64, n int) []float64 {
	out := nanSeries(len(v))
	var sum float64
	for i, x := range v {
		sum += x
		if i >= n {
			sum -= v[i-n]
		}
		if i >= n-1 {
			out[i] = sum / float64(n)
		}
	}
	return out
}

func plainEMA(v []float64, n int) []float64 {
	out := nanSeries(len(v))
	if len(v) < n {
		return out
	}
	var seed float64
	for _, x := range v[:n] {
		seed += x
	}
	prev := seed / float64(n)
	out[n-1] = prev
	k := 2 / (float64(n) + 1)
	for i := n; i < len(v); i++ {
		prev = (v[i]-prev)*k + prev
		out[i] = prev
	}
	return out
}

func plainBollinger(p []float64, n int, k float64) (up, mid, lo []float64) {
	up, mid, lo = nanSeries(len(p)), plainSMA(p, n), nanSeries(len(p))
	for i := n - 1; i < len(p); i++ {
		var ss float64
		for _, x := range p[i-n+1 : i+1] {
			d := x - mid[i]
			ss += d * d
		}
		sd := math.Sqrt(ss / float64(n))
		up[i], lo[i] = mid[i]+k*sd, mid[i]-k*sd
	}
	return up, mid, lo
}

func plainTrueRange(h, l, c []float64) []float64 {
	tr := nanSeries(len(h))
	for i := 1; i < len(h); i++ {
		tr[i] = math.Max(h[i]-l[i], math.Max(math.Abs(h[i]-c[i-1]), math.Abs(l[i]-c[i-1])))
	}
	return tr
}

func plainATR(h, l, c []float64, n int) []float64 {
	out := nanSeries(len(h))
	if len(h) <= n {
		return out
	}
	tr := plainTrueRange(h, l, c)
	var sum float64
	for _, x := range tr[1 : n+1] {
		sum += x
	}
	prev := sum / float64(n)
	out[n] = prev
	for i := n + 1; i < len(h); i++ {
		prev = (prev*float64(n-1) + tr[i]) / float64(n)
		out[i] = prev
	}
	return out
}

// plainRSI is Wilder's RSI.
func plainRSI(p []float64, n int) []float64 {
	out := nanSeries(len(p))
	if len(p) <= n {
		return out
	}
	fn := float64(n)
	var avgGain, avgLoss float64
	for t := 1; t < len(p); t++ {
		change := p[t] - p[t-1]
		gain, loss := math.Max(change, 0), math.Max(-change, 0)
		if t <= n {
			avgGain += gain / fn
			avgLoss += loss / fn
		} else {
			avgGain = (avgGain*(fn-1) + gain) / fn
			avgLoss = (avgLoss*(fn-1) + loss) / fn
		}
		if t >= n && avgGain+avgLoss != 0 {
			out[t] = 100 * avgGain / (avgGain + avgLoss)
		}
	}
	return out
}

func plainCCI(h, l, c []float64, n int) []float64 {
	tp := make([]float64, len(c))
	for i := range c {
		tp[i] = (h[i] + l[i] + c[i]) / 3
	}
	mean, out := plainSMA(tp, n), nanSeries(len(c))
	still := 0 // rows in a row whose typical price equals the one before
	for i := range tp {
		if i > 0 && unmoved(tp[i], tp[i-1]) {
			still++
		} else {
			still = 0
		}
		if i < n-1 || still >= n-1 {
			continue
		}
		var dev float64
		for _, x := range tp[i-n+1 : i+1] {
			dev += math.Abs(x - mean[i])
		}
		out[i] = (tp[i] - mean[i]) / (0.015 * dev / float64(n))
	}
	return out
}

func plainMFI(h, l, c, v []float64, n int) []float64 {
	out := nanSeries(len(c))
	if len(c) <= n {
		return out
	}
	tp := make([]float64, len(c))
	for i := range c {
		tp[i] = (h[i] + l[i] + c[i]) / 3
	}
	for i := n; i < len(c); i++ {
		var pos, neg float64
		for j := i - n + 1; j <= i; j++ {
			switch flow := tp[j] * v[j]; {
			case unmoved(tp[j], tp[j-1]):
			case tp[j] > tp[j-1]:
				pos += flow
			default:
				neg += flow
			}
		}
		if pos+neg != 0 {
			out[i] = 100 * pos / (pos + neg)
		}
	}
	return out
}

func plainAD(h, l, c, v []float64) []float64 {
	out := moneyFlowVolume(h, l, c, v)
	for i := 1; i < len(out); i++ {
		out[i] += out[i-1]
	}
	return out
}
