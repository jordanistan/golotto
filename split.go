package main

import "math"

// SplitModel estimates how many other people would share a jackpot.
// Assumption: QuickPick of tickets are machine-random; the rest are picked by
// people, who favor calendar numbers (1-31) by a factor of BirthdayBias.
type SplitModel struct {
	Sales        float64 // other tickets in the drawing
	QuickPick    float64
	BirthdayBias float64
}

// manualProb is the chance a human-picked ticket is exactly t under the model.
func (m SplitModel) manualProb(g *Game, t Ticket) float64 {
	w := func(n int) float64 {
		if n <= birthdayMax {
			return m.BirthdayBias
		}
		return 1
	}
	// e[k] = elementary symmetric polynomial of degree k over all weights,
	// i.e. the total weight of every k-number combination.
	var e [picksPerTicket + 1]float64
	e[0] = 1
	for n := 1; n <= g.WhiteMax; n++ {
		for k := picksPerTicket; k >= 1; k-- {
			e[k] += e[k-1] * w(n)
		}
	}
	p := 1.0
	for _, n := range t.White {
		p *= w(n)
	}
	return p / e[picksPerTicket] / float64(g.SpecialMax)
}

// Share is the expected fraction of the jackpot you'd keep if t wins:
// E[1/(1+K)] with K ~ Poisson(λ) other winners = (1 - e^-λ) / λ.
func (m SplitModel) Share(g *Game, t Ticket) float64 {
	uniform := 1 / (binomial(g.WhiteMax, picksPerTicket) * float64(g.SpecialMax))
	lambda := m.Sales * (m.QuickPick*uniform + (1-m.QuickPick)*m.manualProb(g, t))
	if lambda < 1e-12 {
		return 1
	}
	return -math.Expm1(-lambda) / lambda
}

func (m SplitModel) AvgShare(g *Game, tickets []Ticket) float64 {
	sum := 0.0
	for _, t := range tickets {
		sum += m.Share(g, t)
	}
	return sum / float64(len(tickets))
}
