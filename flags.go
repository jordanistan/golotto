package main

import (
	"fmt"
	"math"
)

// flagValues are the numeric command-line settings, checked before any work starts.
type flagValues struct {
	Budget, Target, Income, LocalTax, QuickPick, Bias float64
	Cash, Annuity, Sales                              float64
	Draws, Trials, Sims, ExactMax, MaxTickets         int
}

// validateFlags rejects values that would crash the program or produce
// misleading numbers. Zero keeps its documented meaning where it has one
// (budget: ask; jackpot/annuity/sales: fetch live; draws: one year).
func validateFlags(f flagValues) error {
	finite := func(name string, v float64) error {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("-%s must be a number, not %v", name, v)
		}
		return nil
	}
	for _, c := range []struct {
		name   string
		v      float64
		ok     bool
		accept string
	}{
		{"budget", f.Budget, f.Budget >= 0, "0 (ask) or more"},
		{"target", f.Target, f.Target > 0, "more than 0"},
		{"income", f.Income, f.Income >= 0, "0 or more"},
		{"local-tax", f.LocalTax, f.LocalTax >= 0 && f.LocalTax < 1, "a rate from 0 to 1, e.g. 0.03876"},
		{"quickpick", f.QuickPick, f.QuickPick >= 0 && f.QuickPick <= 1, "a share from 0 to 1"},
		{"birthday-bias", f.Bias, f.Bias > 0, "more than 0"},
		{"jackpot", f.Cash, f.Cash >= 0, "0 (live) or more"},
		{"annuity", f.Annuity, f.Annuity >= 0, "0 (live) or more"},
		{"sales", f.Sales, f.Sales >= 0, "0 (estimate) or more"},
	} {
		if err := finite(c.name, c.v); err != nil {
			return err
		}
		if !c.ok {
			return fmt.Errorf("-%s must be %s, not %v", c.name, c.accept, c.v)
		}
	}
	for _, c := range []struct {
		name string
		v    int
		min  int
	}{
		{"draws", f.Draws, 0}, {"trials", f.Trials, 1}, {"sims", f.Sims, 1},
		{"exact-max", f.ExactMax, 0}, {"max-tickets", f.MaxTickets, 1},
	} {
		if c.v < c.min {
			return fmt.Errorf("-%s must be at least %d, not %d", c.name, c.min, c.v)
		}
	}
	return nil
}
