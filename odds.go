package main

import (
	"math"
	"math/rand/v2"
	"sort"
)

func binomial(n, k int) float64 {
	if k < 0 || k > n {
		return 0
	}
	r := 1.0
	for i := 1; i <= k; i++ {
		r = r * float64(n-k+i) / float64(i)
	}
	return r
}

// tierProb is the exact probability that a single ticket matches exactly
// `white` white balls and (or not) the special ball.
func tierProb(g *Game, white int, special bool) float64 {
	p := binomial(picksPerTicket, white) * binomial(g.WhiteMax-picksPerTicket, picksPerTicket-white) /
		binomial(g.WhiteMax, picksPerTicket)
	if special {
		return p / float64(g.SpecialMax)
	}
	return p * float64(g.SpecialMax-1) / float64(g.SpecialMax)
}

// Outcomes is a sorted payout distribution for one drawing.
type Outcomes struct {
	Gross, Net, Prob []float64
}

func newOutcomes(d dist, tax Taxes) Outcomes {
	vals := make([]float64, 0, len(d))
	for v := range d {
		vals = append(vals, v)
	}
	sort.Float64s(vals)
	o := Outcomes{Gross: vals, Net: make([]float64, len(vals)), Prob: make([]float64, len(vals))}
	for i, v := range vals {
		o.Net[i] = tax.Net(v)
		o.Prob[i] = d[v]
	}
	return o
}

// atLeast is P(winnings >= amount), before tax or (net) after tax.
func (o Outcomes) atLeast(amount float64, net bool) float64 {
	vals := o.Gross
	if net {
		vals = o.Net
	}
	p := 0.0
	for i, v := range vals {
		if v >= amount && v > 0 {
			p += o.Prob[i]
		}
	}
	return p
}

func (o Outcomes) mean(net bool) float64 {
	m := 0.0
	for i := range o.Prob {
		v := o.Gross[i]
		if net {
			v = o.Net[i]
		}
		m += v * o.Prob[i]
	}
	return m
}

func (o Outcomes) median() float64 {
	acc := 0.0
	for i, p := range o.Prob {
		if acc += p; acc >= 0.5 {
			return o.Net[i]
		}
	}
	return o.Net[len(o.Net)-1]
}

// ticketsNeeded is roughly how many tickets one drawing needs for `confidence`
// probability that at least one of them wins a prize of `amount` or more.
func ticketsNeeded(g *Game, amount, confidence, jackpotValue float64) float64 {
	p := 0.0
	for _, pr := range g.Prizes {
		for _, m := range multipliersOf(g) {
			v := pr.Amount * m.Factor
			if pr.Jackpot {
				v = jackpotValue
			}
			if v >= amount {
				p += tierProb(g, pr.White, pr.Special) * m.Prob
			}
		}
	}
	if p <= 0 {
		return math.Inf(1)
	}
	return math.Ceil(math.Log(1-confidence) / math.Log(1-p))
}

// maxTotalSearch bounds ticketsForTotal: beyond this many tickets the search
// would take minutes, and the answer ("thousands of dollars") is already clear.
const maxTotalSearch = 1 << 12

// ticketsForTotal searches for roughly the fewest tickets whose combined prizes
// reach target in one drawing with probability confidence (before tax, base game).
// It returns -1 if even maxTotalSearch tickets aren't enough.
func ticketsForTotal(g *Game, st *Stats, strategy string, target, confidence float64, rng *rand.Rand) int {
	reaches := func(n int) bool {
		tickets := generateTickets(g, st, n, strategy, rng)
		hist := matchHistogram(g, tickets, false, 4000, rng)
		o := newOutcomes(newPayout(g, Options{}, 0, math.Inf(1)).gross(hist), Taxes{Filing: "single"})
		return o.atLeast(target, false) >= confidence
	}
	hi := 1
	for !reaches(hi) {
		if hi >= maxTotalSearch {
			return -1
		}
		hi *= 2
	}
	lo := hi / 2
	for hi-lo > maxInt(1, hi/50) {
		mid := (lo + hi) / 2
		if reaches(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return hi
}

// Season is the result of playing the same tickets for many drawings.
type Season struct {
	Draws         int
	Spent         float64
	Ahead         float64 // P(total take-home >= total spent)
	AnyTarget     float64 // P(at least one prize of the target or more)
	Mean          float64
	P10, P50, P90 float64
}

// playSeason samples `trials` runs of `draws` drawings from the per-drawing outcomes.
func playSeason(o Outcomes, draws, trials int, cost, target float64, rng *rand.Rand) Season {
	cum := make([]float64, len(o.Prob))
	acc := 0.0
	for i, p := range o.Prob {
		acc += p
		cum[i] = acc
	}
	s := Season{Draws: draws, Spent: cost * float64(draws)}
	totals := make([]float64, trials)
	for t := range totals {
		hit := false
		for d := 0; d < draws; d++ {
			i := sort.SearchFloat64s(cum, rng.Float64()*acc)
			if i >= len(cum) {
				i = len(cum) - 1
			}
			totals[t] += o.Net[i]
			if o.Gross[i] >= target {
				hit = true
			}
		}
		if hit {
			s.AnyTarget++
		}
		if totals[t] >= s.Spent {
			s.Ahead++
		}
		s.Mean += totals[t]
	}
	n := float64(trials)
	s.Ahead /= n
	s.AnyTarget /= n
	s.Mean /= n
	sort.Float64s(totals)
	s.P10, s.P50, s.P90 = totals[trials/10], totals[trials/2], totals[trials*9/10]
	return s
}
