package main

import (
	"fmt"
	"math/rand/v2"
	"sort"
)

// Ticket is one play: five white numbers (sorted) and a special ball.
type Ticket struct {
	White   [picksPerTicket]int
	Special int
}

func (t Ticket) String() string {
	return fmt.Sprintf("%02d %02d %02d %02d %02d  [%02d]", t.White[0], t.White[1], t.White[2], t.White[3], t.White[4], t.Special)
}

var strategies = map[string]string{
	"unpopular": "uniform odds, but avoids birthday numbers (1-31) and patterns other people play, so a win is less likely to be split",
	"random":    "pure quick pick: every number equally likely",
	"hot":       "favors numbers drawn most often (for fun: past draws do not affect future ones)",
	"cold":      "favors numbers drawn least often (for fun: numbers are never 'due')",
}

// birthdayMax is the highest number that appears in calendar dates. Most people
// pick from 1-31, so jackpots with several such numbers are split more often.
const birthdayMax = 31

func weights(counts []int, strategy string, max int) []float64 {
	w := make([]float64, max+1)
	hi := 0
	for _, c := range counts {
		hi = maxInt(hi, c)
	}
	for n := 1; n <= max; n++ {
		switch strategy {
		case "hot":
			w[n] = float64(counts[n] + 1)
		case "cold":
			w[n] = float64(hi - counts[n] + 1)
		default:
			w[n] = 1
		}
	}
	return w
}

// generateTickets builds n tickets. Every ticket has the same chance of winning
// as any other; the filters only reduce overlap between your own tickets (so one
// draw doesn't hit several of them identically) and, for "unpopular", reduce the
// chance of sharing a jackpot.
func generateTickets(g *Game, s *Stats, n int, strategy string, rng *rand.Rand) []Ticket {
	ww := weights(s.WhiteCount, strategy, g.WhiteMax)
	sw := weights(s.SpecialCount, strategy, g.SpecialMax)

	// Hand out special balls without repeats until all have been used, which
	// guarantees the cheapest prize tiers are spread across as many draws as possible.
	var specialBag []int
	nextSpecial := func() int {
		if len(specialBag) == 0 {
			for k := 0; k < g.SpecialMax; k++ {
				specialBag = append(specialBag, weightedPick(sw, specialBag, rng))
			}
		}
		x := specialBag[0]
		specialBag = specialBag[1:]
		return x
	}

	used := map[[picksPerTicket]int]bool{}
	var tickets []Ticket
	var masks []mask // white-ball masks of tickets, for fast overlap checks
	for len(tickets) < n {
		var best [picksPerTicket]int
		bestOverlap := picksPerTicket + 1
		// Past a couple hundred tickets, no-overlap sets run out, so try less hard.
		attempts := 500
		if len(tickets) > 200 {
			attempts = 20
		}
		for attempt := 0; attempt < attempts; attempt++ {
			w := drawWhite(ww, rng)
			if used[w] || s.Drawn[w] || !acceptable(w, strategy) {
				continue
			}
			ov := maxOverlapMask(whiteMask(w), masks)
			if ov < bestOverlap {
				best, bestOverlap = w, ov
			}
			if ov <= 1 {
				break
			}
		}
		if bestOverlap > picksPerTicket {
			// Filters too strict for this many tickets; fall back to any unused combination.
			for {
				best = drawWhite(ww, rng)
				if !used[best] {
					break
				}
			}
		}
		used[best] = true
		masks = append(masks, whiteMask(best))
		tickets = append(tickets, Ticket{White: best, Special: nextSpecial()})
	}
	return tickets
}

func drawWhite(w []float64, rng *rand.Rand) [picksPerTicket]int {
	var picked []int
	for len(picked) < picksPerTicket {
		picked = append(picked, weightedPick(w, picked, rng))
	}
	sort.Ints(picked)
	var out [picksPerTicket]int
	copy(out[:], picked)
	return out
}

// weightedPick chooses a number with probability proportional to w, skipping exclude.
func weightedPick(w []float64, exclude []int, rng *rand.Rand) int {
	skip := map[int]bool{}
	for _, x := range exclude {
		skip[x] = true
	}
	total := 0.0
	for n := 1; n < len(w); n++ {
		if !skip[n] {
			total += w[n]
		}
	}
	r := rng.Float64() * total
	last := 0
	for n := 1; n < len(w); n++ {
		if skip[n] {
			continue
		}
		last = n
		if r -= w[n]; r < 0 {
			return n
		}
	}
	return last
}

// acceptable rejects combinations that lots of other players also choose.
func acceptable(w [picksPerTicket]int, strategy string) bool {
	if strategy != "unpopular" {
		return true
	}
	low, run, longest := 0, 1, 1
	decades := map[int]bool{}
	for i, n := range w {
		if n <= birthdayMax {
			low++
		}
		decades[n/10] = true
		if i > 0 && n == w[i-1]+1 {
			run++
			longest = maxInt(longest, run)
		} else {
			run = 1
		}
	}
	// equal spacing (5 10 15 20 25 etc.) is a common pattern on play slips
	step := w[1] - w[0]
	arithmetic := true
	for i := 2; i < picksPerTicket; i++ {
		if w[i]-w[i-1] != step {
			arithmetic = false
		}
	}
	return low <= 2 && longest < 3 && len(decades) >= 3 && !arithmetic
}

// maxOverlapMask is maxOverlap using precomputed white-ball masks.
func maxOverlapMask(w mask, masks []mask) int {
	best := 0
	for _, m := range masks {
		if c := w.and(m); c > best {
			if best = c; best == picksPerTicket {
				break
			}
		}
	}
	return best
}

func overlap(a, b [picksPerTicket]int) int {
	n := 0
	for _, x := range a {
		for _, y := range b {
			if x == y {
				n++
			}
		}
	}
	return n
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
