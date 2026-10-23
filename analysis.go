package main

import (
	"math"
	"sort"
)

// Stats summarizes how often each number has been drawn under the current rules.
type Stats struct {
	WhiteDraws   int
	SpecialDraws int
	WhiteCount   []int // index = number
	SpecialCount []int
	LastSeen     []int // draws since each white number last appeared (-1 = never)
	Drawn        map[[picksPerTicket]int]bool
	// Chi-square goodness-of-fit against a perfectly uniform drawing. A large
	// p-value means the frequency differences are what pure chance produces.
	WhiteChi2, WhiteP     float64
	SpecialChi2, SpecialP float64
	Tests                 []RandomnessTest
}

// RandomnessTest is one check of whether the drawings behave like a fair machine.
// P is the probability a fair machine would look at least this unusual.
type RandomnessTest struct {
	Name string
	P    float64
}

func analyze(g *Game, draws []Draw) *Stats {
	s := &Stats{
		WhiteCount:   make([]int, g.WhiteMax+1),
		SpecialCount: make([]int, g.SpecialMax+1),
		LastSeen:     make([]int, g.WhiteMax+1),
		Drawn:        map[[picksPerTicket]int]bool{},
	}
	for i := range s.LastSeen {
		s.LastSeen[i] = -1
	}
	// draws are newest first
	for _, d := range draws {
		if d.Date.Before(g.RulesSince) {
			continue
		}
		for _, n := range d.White {
			if n >= 1 && n <= g.WhiteMax {
				s.WhiteCount[n]++
				if s.LastSeen[n] < 0 {
					s.LastSeen[n] = s.WhiteDraws
				}
			}
		}
		s.Drawn[d.White] = true
		s.WhiteDraws++
		if !d.Date.Before(g.SpecialRulesSince) && d.Special >= 1 && d.Special <= g.SpecialMax {
			s.SpecialCount[d.Special]++
			s.SpecialDraws++
		}
	}
	s.WhiteChi2, s.WhiteP = chiSquareUniform(s.WhiteCount[1:])
	s.SpecialChi2, s.SpecialP = chiSquareUniform(s.SpecialCount[1:])
	s.Tests = randomnessTests(g, draws)
	return s
}

// randomnessTests looks for the patterns a biased or "streaky" machine would
// leave behind. Each compares what happened with exact fair-machine odds.
func randomnessTests(g *Game, newestFirst []Draw) []RandomnessTest {
	var draws []Draw // oldest first, current rules only
	for i := len(newestFirst) - 1; i >= 0; i-- {
		if !newestFirst[i].Date.Before(g.RulesSince) {
			draws = append(draws, newestFirst[i])
		}
	}
	if len(draws) < 50 {
		return nil
	}
	n, k := g.WhiteMax, picksPerTicket
	hyper := func(pool, good, hits int) float64 {
		return binomial(good, hits) * binomial(pool-good, k-hits) / binomial(pool, k)
	}
	var tests []RandomnessTest

	// 1. Numbers repeating from the previous drawing (a sticky machine repeats more).
	rep := make([]float64, 3) // 0, 1, 2+
	for i := 1; i < len(draws); i++ {
		rep[minInt(overlap(draws[i].White, draws[i-1].White), 2)]++
	}
	p0, p1 := hyper(n, k, 0), hyper(n, k, 1)
	_, p := chiSquare(rep, []float64{p0, p1, 1 - p0 - p1})
	tests = append(tests, RandomnessTest{"repeats from the previous drawing", p})

	// 2. Odd/even balance per drawing.
	odd := (n + 1) / 2
	oddObs := make([]float64, 4) // 0-1, 2, 3, 4-5 odd numbers
	bin := []int{0, 0, 1, 2, 3, 3}
	for _, d := range draws {
		c := 0
		for _, x := range d.White {
			c += x % 2
		}
		oddObs[bin[c]]++
	}
	oddExp := make([]float64, 4)
	for c := 0; c <= k; c++ {
		oddExp[bin[c]] += hyper(n, odd, c)
	}
	_, p = chiSquare(oddObs, oddExp)
	tests = append(tests, RandomnessTest{"odd/even balance", p})

	// 3. Gaps between appearances of the same number ("due" numbers would show
	// up as too few long gaps). For a fair machine gaps are geometric.
	edges := []int{1, 6, 11, 16, 26, 41} // bins [1,5] [6,10] [11,15] [16,25] [26,40] [41,∞)
	gapObs := make([]float64, len(edges))
	last := make([]int, n+1)
	for i, d := range draws {
		for _, x := range d.White {
			if last[x] > 0 {
				gap := i + 1 - last[x]
				j := sort.Search(len(edges), func(j int) bool { return edges[j] > gap }) - 1
				gapObs[j]++
			}
			last[x] = i + 1
		}
	}
	q := 1 - float64(k)/float64(n)
	gapExp := make([]float64, len(edges))
	for j, lo := range edges {
		gapExp[j] = math.Pow(q, float64(lo-1))
		if j+1 < len(edges) {
			gapExp[j] -= math.Pow(q, float64(edges[j+1]-1))
		}
	}
	_, p = chiSquare(gapObs, gapExp)
	tests = append(tests, RandomnessTest{"gaps between a number's appearances", p})

	// 4. Sum of the five numbers (a ball-weight bias would shift it).
	sum := 0.0
	for _, d := range draws {
		for _, x := range d.White {
			sum += float64(x)
		}
	}
	mu := float64(k*(n+1)) / 2
	variance := float64(k) * float64(n*n-1) / 12 * float64(n-k) / float64(n-1)
	z := (sum/float64(len(draws)) - mu) / math.Sqrt(variance/float64(len(draws)))
	tests = append(tests, RandomnessTest{"average total of the five numbers", math.Erfc(math.Abs(z) / math.Sqrt2)})
	return tests
}

// chiSquare tests observed counts against expected probabilities.
func chiSquare(obs, probs []float64) (chi2, p float64) {
	total := 0.0
	for _, o := range obs {
		total += o
	}
	for i, o := range obs {
		e := probs[i] * total
		chi2 += (o - e) * (o - e) / e
	}
	return chi2, gammaQ(float64(len(obs)-1)/2, chi2/2)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ranked returns numbers ordered by count, highest first.
func ranked(counts []int) []int {
	nums := make([]int, 0, len(counts)-1)
	for n := 1; n < len(counts); n++ {
		nums = append(nums, n)
	}
	sort.SliceStable(nums, func(i, j int) bool { return counts[nums[i]] > counts[nums[j]] })
	return nums
}

func chiSquareUniform(counts []int) (chi2, p float64) {
	total := 0
	for _, c := range counts {
		total += c
	}
	if total == 0 {
		return 0, 1
	}
	exp := float64(total) / float64(len(counts))
	for _, c := range counts {
		d := float64(c) - exp
		chi2 += d * d / exp
	}
	return chi2, gammaQ(float64(len(counts)-1)/2, chi2/2)
}

// gammaQ is the regularized upper incomplete gamma function Q(a, x),
// which gives the chi-square survival function. (Numerical Recipes 6.2.)
func gammaQ(a, x float64) float64 {
	if x <= 0 {
		return 1
	}
	lg, _ := math.Lgamma(a)
	if x < a+1 {
		sum, del := 1/a, 1/a
		for ap := a; math.Abs(del) > math.Abs(sum)*1e-14; {
			ap++
			del *= x / ap
			sum += del
		}
		return 1 - sum*math.Exp(-x+a*math.Log(x)-lg)
	}
	const tiny = 1e-300
	b := x + 1 - a
	c, d := 1/tiny, 1/b
	h := d
	for i := 1; i < 1000; i++ {
		an := -float64(i) * (float64(i) - a)
		b += 2
		d = an*d + b
		if math.Abs(d) < tiny {
			d = tiny
		}
		c = b + an/c
		if math.Abs(c) < tiny {
			c = tiny
		}
		d = 1 / d
		del := d * c
		h *= del
		if math.Abs(del-1) < 1e-14 {
			break
		}
	}
	return math.Exp(-x+a*math.Log(x)-lg) * h
}
