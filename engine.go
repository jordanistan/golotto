package main

import (
	"math/bits"
	"math/rand/v2"
	"runtime"
	"sync"
)

// numTiers is the number of prize tiers in both games.
const numTiers = 9

// tierCounts is how many of your tickets landed in each prize tier in one drawing.
type tierCounts [numTiers]uint32

type mask [2]uint64

func bit(n int) (m mask) {
	m[n/64] = 1 << (n % 64)
	return
}
func (m mask) or(o mask) mask { return mask{m[0] | o[0], m[1] | o[1]} }
func (m mask) and(o mask) int { return bits.OnesCount64(m[0]&o[0]) + bits.OnesCount64(m[1]&o[1]) }

func whiteMask(w [picksPerTicket]int) (m mask) {
	for _, n := range w {
		m = m.or(bit(n))
	}
	return
}

// matcher scores one white-ball drawing against every ticket, for all possible
// special balls at once.
type matcher struct {
	masks        []mask
	tier0, tierS [][picksPerTicket + 1]int8 // prize tier by white matches, without/with special
	groups       [][]int                    // ticket indexes sharing each special ball
	others       float64                    // special balls none of the tickets hold
}

func newMatcher(g *Game, tickets []Ticket) *matcher {
	m := &matcher{
		masks: make([]mask, len(tickets)),
		tier0: make([][picksPerTicket + 1]int8, len(tickets)),
		tierS: make([][picksPerTicket + 1]int8, len(tickets)),
	}
	bySpecial := map[int][]int{}
	for i, t := range tickets {
		m.masks[i] = whiteMask(t.White)
		for w := 0; w <= picksPerTicket; w++ {
			m.tier0[i][w] = int8(g.tierIndex(w, false))
			m.tierS[i][w] = int8(g.tierIndex(w, true))
		}
		bySpecial[t.Special] = append(bySpecial[t.Special], i)
	}
	for _, grp := range bySpecial {
		m.groups = append(m.groups, grp)
	}
	m.others = float64(g.SpecialMax - len(bySpecial))
	return m
}

func (m *matcher) add(draw mask, buf []int, hist map[tierCounts]float64) {
	var k0 tierCounts
	for i, tm := range m.masks {
		c := draw.and(tm)
		buf[i] = c
		if t := m.tier0[i][c]; t >= 0 {
			k0[t]++
		}
	}
	if m.others > 0 {
		hist[k0] += m.others
	}
	for _, grp := range m.groups {
		k := k0
		for _, i := range grp {
			c := buf[i]
			if t := m.tier0[i][c]; t >= 0 {
				k[t]--
			}
			if t := m.tierS[i][c]; t >= 0 {
				k[t]++
			}
		}
		hist[k]++
	}
}

// matchHistogram returns the probability of every combination of prize tiers
// your tickets can hit in one drawing. With exact it checks every possible
// drawing (about 292 million for Powerball); otherwise it samples `sims`
// random white-ball drawings, each paired with every possible special ball.
func matchHistogram(g *Game, tickets []Ticket, exact bool, sims int, rng *rand.Rand) map[tierCounts]float64 {
	m := newMatcher(g, tickets)
	workers := runtime.NumCPU()
	parts := make([]map[tierCounts]float64, workers)
	var wg sync.WaitGroup

	if exact {
		jobs := make(chan int)
		for w := 0; w < workers; w++ {
			parts[w] = map[tierCounts]float64{}
			wg.Add(1)
			go func(hist map[tierCounts]float64) {
				defer wg.Done()
				buf := make([]int, len(tickets))
				n := g.WhiteMax
				for a := range jobs {
					ma := bit(a)
					for b := a + 1; b <= n-3; b++ {
						mb := ma.or(bit(b))
						for c := b + 1; c <= n-2; c++ {
							mc := mb.or(bit(c))
							for d := c + 1; d <= n-1; d++ {
								md := mc.or(bit(d))
								for e := d + 1; e <= n; e++ {
									m.add(md.or(bit(e)), buf, hist)
								}
							}
						}
					}
				}
			}(parts[w])
		}
		for a := 1; a <= g.WhiteMax-4; a++ {
			jobs <- a
		}
		close(jobs)
	} else {
		per := (sims + workers - 1) / workers
		for w := 0; w < workers; w++ {
			parts[w] = map[tierCounts]float64{}
			seed := rng.Uint64()
			wg.Add(1)
			go func(hist map[tierCounts]float64) {
				defer wg.Done()
				r := rand.New(rand.NewPCG(seed, seed>>1|1))
				buf := make([]int, len(tickets))
				pool := make([]int, g.WhiteMax)
				for s := 0; s < per; s++ {
					for i := range pool {
						pool[i] = i + 1
					}
					var draw mask
					for i := 0; i < picksPerTicket; i++ {
						j := i + r.IntN(len(pool)-i)
						pool[i], pool[j] = pool[j], pool[i]
						draw = draw.or(bit(pool[i]))
					}
					m.add(draw, buf, hist)
				}
			}(parts[w])
		}
	}
	wg.Wait()

	total := 0.0
	hist := map[tierCounts]float64{}
	for _, p := range parts {
		for k, v := range p {
			hist[k] += v
			total += v
		}
	}
	for k := range hist {
		hist[k] /= total
	}
	return hist
}

// Payout turns tier hits into dollars for a given set of options.
type Payout struct {
	g            *Game
	opts         Options
	jackpotValue float64      // your expected cash share of the jackpot
	powerPlay    []Multiplier // multiplier table in force for this drawing
}

func newPayout(g *Game, opts Options, jackpotValue, annuity float64) Payout {
	p := Payout{g: g, opts: opts, jackpotValue: jackpotValue}
	if opts.PowerPlay && g.PowerPlay != nil {
		p.powerPlay = g.PowerPlay.Multipliers
		if annuity <= g.PowerPlay.TenXMaxJackpot {
			p.powerPlay = g.PowerPlay.MultipliersTenX
		}
	}
	return p
}

type dist map[float64]float64 // dollar amount -> probability

func convolve(a, b dist) dist {
	out := dist{}
	for va, pa := range a {
		for vb, pb := range b {
			out[va+vb] += pa * pb
		}
	}
	return out
}

// gross is the distribution of total pre-tax winnings in one drawing.
func (p Payout) gross(hist map[tierCounts]float64) dist {
	g := p.g
	jt := g.jackpotTier()
	match5 := g.tierIndex(picksPerTicket, false)

	// Per-ticket multipliers: each winning ticket's prize is multiplied independently.
	single := make([]dist, numTiers)
	for t, pr := range g.Prizes {
		single[t] = dist{}
		for _, m := range multipliersOf(g) {
			single[t][pr.Amount*m.Factor] += m.Prob
		}
	}

	main := dist{}
	for k, prob := range hist {
		jackpot := float64(k[jt]) * p.jackpotValue
		switch {
		case len(g.Multipliers) > 0:
			winners := 0
			for t, c := range k {
				if t != jt {
					winners += int(c)
				}
			}
			if winners > exactMultiplierWinners {
				// Exact convolution grows explosively with the number of winning
				// tickets; average over random multiplier assignments instead.
				// Seeded from the outcome itself (not shared across the map loop, whose
				// order is random), so the same tickets always give the same odds.
				mrng := rand.New(rand.NewPCG(keySeed(k), 0x9e3779b97f4a7c15))
				for s := 0; s < multiplierSamples; s++ {
					sum := jackpot
					for t, c := range k {
						for i := 0; i < int(c) && t != jt; i++ {
							sum += g.Prizes[t].Amount * pickMultiplier(g.Multipliers, mrng.Float64())
						}
					}
					main[sum] += prob / multiplierSamples
				}
				continue
			}
			d := dist{jackpot: 1}
			for t, c := range k {
				for i := 0; i < int(c) && t != jt; i++ {
					d = convolve(d, single[t])
				}
			}
			for v, q := range d {
				main[v] += prob * q
			}
		case p.powerPlay != nil:
			for _, m := range p.powerPlay {
				sum := jackpot
				for t, c := range k {
					switch t {
					case jt:
					case match5:
						sum += float64(c) * g.PowerPlay.Match5Prize
					default:
						sum += float64(c) * g.Prizes[t].Amount * m.Factor
					}
				}
				main[sum] += prob * m.Prob
			}
		default:
			sum := jackpot
			for t, c := range k {
				if t != jt {
					sum += float64(c) * g.Prizes[t].Amount
				}
			}
			main[sum] += prob
		}
	}
	if !p.opts.DoublePlay || g.DoublePlay == nil {
		return main
	}
	// Double Play is a second, independent drawing played with the same numbers.
	dp := dist{}
	for k, prob := range hist {
		sum := 0.0
		for t, c := range k {
			sum += float64(c) * g.DoublePlay.Amounts[t]
		}
		dp[sum] += prob
	}
	return convolve(main, dp)
}

// Drawings where more than exactMultiplierWinners of your tickets win are
// scored with multiplierSamples random multiplier assignments, not exactly.
const (
	exactMultiplierWinners = 16
	multiplierSamples      = 64
)

// keySeed is a deterministic hash (FNV-1a) of an outcome.
func keySeed(k tierCounts) uint64 {
	h := uint64(14695981039346656037)
	for _, c := range k {
		h = (h ^ uint64(c)) * 1099511628211
	}
	return h
}

// pickMultiplier returns the factor whose cumulative probability covers u in [0,1).
func pickMultiplier(ms []Multiplier, u float64) float64 {
	for _, m := range ms {
		if u -= m.Prob; u < 0 {
			return m.Factor
		}
	}
	return ms[len(ms)-1].Factor
}

func multipliersOf(g *Game) []Multiplier {
	if len(g.Multipliers) == 0 {
		return []Multiplier{{1, 1}}
	}
	return g.Multipliers
}
