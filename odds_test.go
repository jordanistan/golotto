package main

import (
	"math"
	"math/rand/v2"
	"testing"
)

func game(t *testing.T, slug string) *Game {
	t.Helper()
	for i := range games {
		if games[i].Slug == slug {
			return &games[i]
		}
	}
	t.Fatalf("no game %s", slug)
	return nil
}

func near(t *testing.T, name string, got, want, relTol float64) {
	t.Helper()
	if math.Abs(got-want) > relTol*math.Abs(want) {
		t.Errorf("%s = %v, want %v (±%.2g%%)", name, got, want, relTol*100)
	}
}

// Published "1 in N" odds for each tier, in prize-table order.
var publishedOdds = map[string][]float64{
	"powerball":    {292_201_338, 11_688_053.52, 913_129.18, 36_525.17, 14_494.11, 579.76, 701.33, 91.98, 38.32},
	"megamillions": {290_472_336, 12_629_232, 893_761, 38_859, 13_965, 607.17, 665.00, 85.81, 35.17},
}

func TestTierOddsMatchPublished(t *testing.T) {
	for slug, odds := range publishedOdds {
		g := game(t, slug)
		any := 0.0
		for i, pr := range g.Prizes {
			p := tierProb(g, pr.White, pr.Special)
			any += p
			near(t, slug+" tier "+pr.String(), 1/p, odds[i], 2e-4) // published odds are rounded
		}
		overall := map[string]float64{"powerball": 24.87, "megamillions": 23.07}[slug]
		near(t, slug+" overall odds", 1/any, overall, 1e-3)
	}
}

func TestMultiplierTablesSumToOne(t *testing.T) {
	pb, mm := game(t, "powerball"), game(t, "megamillions")
	for name, ms := range map[string][]Multiplier{
		"power play":     pb.PowerPlay.Multipliers,
		"power play 10x": pb.PowerPlay.MultipliersTenX,
		"mega millions":  mm.Multipliers,
	} {
		sum := 0.0
		for _, m := range ms {
			sum += m.Prob
		}
		near(t, name, sum, 1, 1e-12)
	}
}

func TestExactHistogramOneTicket(t *testing.T) {
	g := game(t, "powerball")
	tk := []Ticket{{White: [5]int{3, 18, 27, 44, 69}, Special: 7}}
	hist := matchHistogram(g, tk, true, 0, nil)
	got := make([]float64, numTiers)
	none := 0.0
	for k, p := range hist {
		hit := false
		for tier, c := range k {
			if c > 0 {
				got[tier] += p
				hit = true
			}
		}
		if !hit {
			none += p
		}
	}
	anyWin := 0.0
	for i, pr := range g.Prizes {
		want := tierProb(g, pr.White, pr.Special)
		anyWin += want
		near(t, "tier "+pr.String(), got[i], want, 1e-9)
	}
	near(t, "no prize", none, 1-anyWin, 1e-9)
}

func TestSampledAgreesWithExact(t *testing.T) {
	g := game(t, "megamillions")
	rng := rand.New(rand.NewPCG(1, 2))
	tickets := generateTickets(g, &Stats{WhiteCount: make([]int, 71), SpecialCount: make([]int, 25)}, 4, "random", rng)
	exact := newOutcomes(newPayout(g, Options{}, 0, 1e9).gross(matchHistogram(g, tickets, true, 0, rng)), Taxes{Filing: "single"})
	sampled := newOutcomes(newPayout(g, Options{}, 0, 1e9).gross(matchHistogram(g, tickets, false, 300_000, rng)), Taxes{Filing: "single"})
	near(t, "P(any win)", sampled.atLeast(0.01, false), exact.atLeast(0.01, false), 0.01)
	near(t, "P($20+)", sampled.atLeast(20, false), exact.atLeast(20, false), 0.03)
}

// meanFor computes expected pre-tax winnings for one ticket from the engine.
func meanFor(t *testing.T, g *Game, opts Options, annuity float64) float64 {
	tk := []Ticket{{White: [5]int{1, 2, 3, 4, 5}, Special: 1}}
	return newOutcomes(newPayout(g, opts, 0, annuity).gross(matchHistogram(g, tk, true, 0, nil)), Taxes{Filing: "single"}).mean(false)
}

func TestAddOnExpectedValues(t *testing.T) {
	if testing.Short() {
		t.Skip("enumerates every drawing")
	}
	g := game(t, "powerball")
	base, dpOnly, ppHigh := 0.0, 0.0, 0.0
	ef := 0.0
	for _, m := range g.PowerPlay.Multipliers {
		ef += m.Factor * m.Prob
	}
	for i, pr := range g.Prizes {
		p := tierProb(g, pr.White, pr.Special)
		base += p * pr.Amount
		dpOnly += p * g.DoublePlay.Amounts[i]
		switch {
		case pr.Jackpot:
		case pr.White == 5:
			ppHigh += p * g.PowerPlay.Match5Prize
		default:
			ppHigh += p * pr.Amount * ef
		}
	}
	near(t, "base EV", meanFor(t, g, Options{}, 1e9), base, 1e-9)
	near(t, "double play EV", meanFor(t, g, Options{DoublePlay: true}, 1e9), base+dpOnly, 1e-9)
	near(t, "power play EV", meanFor(t, g, Options{PowerPlay: true}, 1e9), ppHigh, 1e-9)
}

func TestMegaMillionsMultiplierEV(t *testing.T) {
	if testing.Short() {
		t.Skip("enumerates every drawing")
	}
	g := game(t, "megamillions")
	ef, base := 0.0, 0.0
	for _, m := range g.Multipliers {
		ef += m.Factor * m.Prob
	}
	for _, pr := range g.Prizes {
		base += tierProb(g, pr.White, pr.Special) * pr.Amount * ef
	}
	near(t, "mega millions EV", meanFor(t, g, Options{}, 1e9), base, 1e-9)
}

func TestTicketsNeeded(t *testing.T) {
	g := game(t, "powerball")
	p := tierProb(g, 4, false) + tierProb(g, 3, true) + tierProb(g, 4, true) + tierProb(g, 5, false) + tierProb(g, 5, true)
	want := math.Ceil(math.Log(0.1) / math.Log(1-p))
	near(t, "tickets for $100 prize", ticketsNeeded(g, 100, 0.9, 1e8), want, 0)
}

func TestPlaySeasonDeterministic(t *testing.T) {
	o := Outcomes{Gross: []float64{5}, Net: []float64{5}, Prob: []float64{1}}
	s := playSeason(o, 10, 100, 2, 5, rand.New(rand.NewPCG(1, 1)))
	if s.Mean != 50 || s.Ahead != 1 || s.AnyTarget != 1 || s.P50 != 50 {
		t.Errorf("season = %+v", s)
	}
}

func (p Prize) String() string {
	s := string(rune('0' + p.White))
	if p.Special {
		s += "+special"
	}
	return s
}
