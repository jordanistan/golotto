package main

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"
)

func TestFederalTax(t *testing.T) {
	near(t, "single at top of 10%", federalTax("single", 16_100+12_400), 1_240, 1e-12)
	near(t, "single at top of 12%", federalTax("single", 16_100+50_400), 1_240+0.12*38_000, 1e-12)
	near(t, "below deduction", federalTax("joint", 30_000), 0, 0)
	tx, err := newTaxes("single", 60_000, "NY", 0)
	if err != nil {
		t.Fatal(err)
	}
	// $1,000 on top of $43,900 taxable income is all in the 12% bracket.
	near(t, "NY $1,000", tx.On(1_000), 120+109, 1e-9)
	// A huge prize is taxed almost entirely at 37% + 10.9%.
	near(t, "NY $100M", tx.On(100e6)/100e6, 0.479, 0.002)
}

func TestNewTaxesErrors(t *testing.T) {
	for _, c := range []struct{ filing, state string }{{"single", "UT"}, {"single", "ZZ"}, {"widow", ""}} {
		if _, err := newTaxes(c.filing, 0, c.state, 0); err == nil {
			t.Errorf("newTaxes(%q, %q) succeeded", c.filing, c.state)
		}
	}
	if tx, _ := newTaxes("joint", 0, "ca", 0); tx.StateRate != 0 {
		t.Errorf("California should not tax lottery winnings")
	}
}

func TestParseHistory(t *testing.T) {
	pb := "Draw Date,Winning Numbers,Multiplier,double_play_winning_numbers\n" +
		"10/19/2026,08 31 32 42 48 23,4,11 23 24 47 49 11\n" +
		"10/21/2026,57 21 44 50 01 05,2,07 23 31 45 59 08\n" +
		"bad,1 2 3,1\n"
	draws, err := parseHistory(strings.NewReader(pb))
	if err != nil || len(draws) != 2 {
		t.Fatalf("powerball: %v, %d draws", err, len(draws))
	}
	if draws[0].White != [5]int{1, 21, 44, 50, 57} || draws[0].Special != 5 || draws[0].Multiplier != 2 {
		t.Errorf("newest draw = %+v", draws[0])
	}
	if dp := draws[0].DoublePlay; dp == nil || dp.White != [5]int{7, 23, 31, 45, 59} || dp.Special != 8 {
		t.Errorf("double play = %+v", dp)
	}
	mm := "Draw Date,Winning Numbers,Mega Ball,Multiplier\n10/20/2026,13 28 33 35 48,03,\n"
	draws, err = parseHistory(strings.NewReader(mm))
	if err != nil || len(draws) != 1 || draws[0].Special != 3 {
		t.Fatalf("mega millions: %v %+v", err, draws)
	}
}

func TestParseLive(t *testing.T) {
	for in, want := range map[string]float64{"$674 Million": 674e6, "$1.25 Billion": 1.25e9, "$289.1 Million": 289.1e6} {
		got, err := parseMoney(in)
		if err != nil || math.Abs(got-want) > 1 {
			t.Errorf("parseMoney(%q) = %v, %v", in, got, err)
		}
	}
	home := `<span class="game-jackpot-number">$1 Million</span><div id="next-drawing">
		<span class="game-jackpot-number text-xxxl">$674 Million</span> Cash Value
		<span class="game-jackpot-number text-lg">$289.1 Million</span>`
	a, c, err := parsePowerballHome(home)
	if err != nil || a != 674e6 || math.Abs(c-289.1e6) > 1 {
		t.Errorf("parsePowerballHome = %v %v %v", a, c, err)
	}
	results := `<th>Power Play Prize</th></tr><tr><td>0</td><td>Grand Prize</td></tr>
		<tr><td>1</td><td>$1,000,000</td><td>2</td><td>$2,000,000</td></tr>
		<tr><td>19,796</td><td>$7</td><td>5,730</td><td>$14</td></tr>
		<tr><td>377,294</td><td>$4</td><td>111,216</td><td>$8</td></tr>`
	w1, w0, err := parsePowerballWinners(results)
	if err != nil || w1 != 25_526 || w0 != 488_510 {
		t.Errorf("parsePowerballWinners = %v %v %v", w1, w0, err)
	}
	mm := `{"d":"{\"Jackpot\":{\"NextPrizePool\":433000000.0,\"NextCashValue\":178600000.0},` +
		`\"PrizeTiers\":[{\"Tier\":7,\"Winners\":60000},{\"Tier\":7,\"Winners\":9057},{\"Tier\":8,\"Winners\":167143}]}"}`
	l, err := parseMegaMillions(game(t, "megamillions"), mm)
	if err != nil || l.Annuity != 433e6 || l.Cash != 178.6e6 {
		t.Fatalf("parseMegaMillions = %+v %v", l, err)
	}
	near(t, "mega millions sales", l.Sales, 5.89e6, 0.01)
}

func TestGammaQ(t *testing.T) {
	for _, x := range []float64{0.1, 1, 3, 10, 40} {
		near(t, "Q(1,x)", gammaQ(1, x), math.Exp(-x), 1e-9)
		near(t, "Q(1/2,x)", gammaQ(0.5, x), math.Erfc(math.Sqrt(x)), 1e-9)
	}
}

func fakeDraws(g *Game, n int, pick func(i int) [5]int) []Draw {
	draws := make([]Draw, n)
	for i := range draws {
		// newest first, like parseHistory
		draws[i] = Draw{Date: g.RulesSince.AddDate(0, 0, 3*(n-i)), White: pick(i), Special: 1 + i%g.SpecialMax}
	}
	return draws
}

func TestRandomnessTests(t *testing.T) {
	g := game(t, "powerball")
	rng := rand.New(rand.NewPCG(9, 9))
	w := make([]float64, g.WhiteMax+1)
	for i := range w {
		w[i] = 1
	}
	fair := randomnessTests(g, fakeDraws(g, 3000, func(int) [5]int { return drawWhite(w, rng) }))
	for _, r := range fair {
		if r.P < 0.001 {
			t.Errorf("fair machine flagged on %s (p=%g)", r.Name, r.P)
		}
	}
	sticky := randomnessTests(g, fakeDraws(g, 3000, func(i int) [5]int { return [5]int{1, 2, 3, 4, 5 + i%60} }))
	for _, r := range sticky {
		if r.P > 1e-6 && r.Name != "odd/even balance" {
			t.Errorf("rigged machine not flagged on %s (p=%g)", r.Name, r.P)
		}
	}
}

func TestGenerateTickets(t *testing.T) {
	g := game(t, "powerball")
	drawn := [5]int{40, 45, 50, 55, 60}
	st := &Stats{WhiteCount: make([]int, 70), SpecialCount: make([]int, 27), Drawn: map[[5]int]bool{drawn: true}}
	rng := rand.New(rand.NewPCG(3, 4))
	tickets := generateTickets(g, st, 60, "unpopular", rng)
	seen := map[[5]int]bool{}
	specials := map[int]int{}
	for _, tk := range tickets {
		if seen[tk.White] || tk.White == drawn {
			t.Errorf("duplicate or previously drawn ticket %v", tk)
		}
		seen[tk.White] = true
		specials[tk.Special]++
		for i, n := range tk.White {
			if n < 1 || n > g.WhiteMax || (i > 0 && n <= tk.White[i-1]) {
				t.Errorf("bad ticket %v", tk)
			}
		}
		if !acceptable(tk.White, "unpopular") {
			t.Errorf("unpopular ticket uses a popular pattern: %v", tk)
		}
	}
	for s, c := range specials {
		if c > 3 {
			t.Errorf("special %d used %d times; 60 tickets should spread over 26 balls", s, c)
		}
	}
}

func TestSplitModel(t *testing.T) {
	g := game(t, "powerball")
	m := SplitModel{Sales: 20e6, QuickPick: 0.7, BirthdayBias: 1}
	tk := Ticket{White: [5]int{3, 7, 12, 19, 25}, Special: 1}
	near(t, "unbiased manual prob", m.manualProb(g, tk), 1/(binomial(69, 5)*26), 1e-9)
	m.BirthdayBias = 2
	high := Ticket{White: [5]int{33, 41, 52, 60, 68}, Special: 1}
	if m.Share(g, tk) >= m.Share(g, high) {
		t.Errorf("birthday ticket should share the jackpot more often")
	}
	if s := (SplitModel{Sales: 0}).Share(g, tk); s != 1 {
		t.Errorf("no other players should mean the whole jackpot, got %v", s)
	}
}
