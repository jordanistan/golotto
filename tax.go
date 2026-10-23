package main

import (
	"fmt"
	"math"
	"strings"
)

type bracket struct {
	Over float64 // taxable income above this is taxed at Rate
	Rate float64
}

// 2026 federal brackets and standard deduction (IRS Rev. Proc. 2025-32).
var federal = map[string]struct {
	StdDeduction float64
	Brackets     []bracket
}{
	"single": {16_100, []bracket{
		{0, .10}, {12_400, .12}, {50_400, .22}, {105_700, .24}, {201_775, .32}, {256_225, .35}, {640_600, .37},
	}},
	"joint": {32_200, []bracket{
		{0, .10}, {24_800, .12}, {100_800, .22}, {211_400, .24}, {403_550, .32}, {512_450, .35}, {768_700, .37},
	}},
}

// stateRates is the 2026 top individual income tax rate, which is what a large
// prize is taxed at (Tax Foundation, 2026). California doesn't tax lottery prizes.
var stateRates = map[string]float64{
	"AK": 0, "AZ": .025, "AR": .039, "CA": 0, "CO": .044, "CT": .0699,
	"DE": .066, "DC": .1075, "FL": 0, "GA": .0519, "ID": .053, "IL": .0495, "IN": .0295,
	"IA": .038, "KS": .0558, "KY": .035, "LA": .03, "ME": .0715, "MD": .065, "MA": .09,
	"MI": .0425, "MN": .0985, "MS": .04, "MO": .047, "MT": .0565, "NE": .0455,
	"NH": 0, "NJ": .1075, "NM": .059, "NY": .109, "NC": .0399, "ND": .025, "OH": .0275,
	"OK": .045, "OR": .099, "PA": .0307, "RI": .0599, "SC": .06, "SD": 0, "TN": 0,
	"TX": 0, "VT": .0875, "VA": .0575, "WA": 0, "WV": .0482, "WI": .0765, "WY": 0,
}

// noLottery lists states that sell neither Powerball nor Mega Millions.
var noLottery = map[string]bool{"AL": true, "AK": true, "HI": true, "NV": true, "UT": true}

// Taxes estimates the tax owed on lottery winnings, which are ordinary income
// stacked on top of the player's other income.
type Taxes struct {
	Filing    string // "single" or "joint"
	Income    float64
	State     string
	StateRate float64
	LocalRate float64 // e.g. New York City 0.03876
}

func newTaxes(filing string, income float64, state string, localRate float64) (Taxes, error) {
	t := Taxes{Filing: strings.ToLower(filing), Income: income, State: strings.ToUpper(state), LocalRate: localRate}
	if _, ok := federal[t.Filing]; !ok {
		return t, fmt.Errorf("filing status must be single or joint, not %q", filing)
	}
	if t.State != "" {
		if noLottery[t.State] {
			return t, fmt.Errorf("%s doesn't sell Powerball or Mega Millions tickets", t.State)
		}
		r, ok := stateRates[t.State]
		if !ok {
			return t, fmt.Errorf("unknown state %q (use a 2-letter code)", state)
		}
		t.StateRate = r
	}
	return t, nil
}

func federalTax(filing string, income float64) float64 {
	f := federal[filing]
	taxable := math.Max(0, income-f.StdDeduction)
	tax := 0.0
	for i, b := range f.Brackets {
		top := math.Inf(1)
		if i+1 < len(f.Brackets) {
			top = f.Brackets[i+1].Over
		}
		if taxable > b.Over {
			tax += (math.Min(taxable, top) - b.Over) * b.Rate
		}
	}
	return tax
}

// On returns the total tax owed on winnings won in one drawing.
func (t Taxes) On(winnings float64) float64 {
	if winnings <= 0 {
		return 0
	}
	fed := federalTax(t.Filing, t.Income+winnings) - federalTax(t.Filing, t.Income)
	return fed + winnings*(t.StateRate+t.LocalRate)
}

func (t Taxes) Net(winnings float64) float64 { return winnings - t.On(winnings) }

func (t Taxes) String() string {
	s := fmt.Sprintf("federal 2026 %s brackets on top of $%s income", t.Filing, commas(t.Income))
	if t.State != "" {
		s += fmt.Sprintf(", %s %.2f%%", t.State, t.StateRate*100)
	} else {
		s += ", no state tax (use -state XX)"
	}
	if t.LocalRate > 0 {
		s += fmt.Sprintf(", local %.3f%%", t.LocalRate*100)
	}
	return s
}
