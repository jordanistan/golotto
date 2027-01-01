/*
title   : golotto
author  : Jordan Robison
usage   : golotto [-game powerball|megamillions] [-budget 20] [-state TX]   (or: go run .)

Downloads the full winning-number history, checks whether the drawings show any
pattern at all, generates tickets for your budget, and works out exactly what
those tickets are likely to put in your pocket after taxes.
*/
package main

import (
	"bufio"
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

func main() {
	gameFlag := flag.String("game", "", "powerball or megamillions (asks if omitted)")
	budget := flag.Float64("budget", 0, "dollars to spend per drawing (asks if omitted)")
	target := flag.Float64("target", 100, "take-home amount you are hoping for, in dollars")
	strategy := flag.String("strategy", "unpopular", "unpopular, random, hot or cold")
	powerPlay := flag.Bool("powerplay", false, "add Power Play (+$1 per Powerball ticket)")
	doublePlay := flag.Bool("doubleplay", false, "add Double Play (+$1 per Powerball ticket, not sold in every state)")
	state := flag.String("state", "", "your state, e.g. NY, for state tax (asks if omitted in the menu)")
	filing := flag.String("filing", "single", "federal filing status: single or joint")
	income := flag.Float64("income", 60_000, "your other yearly income, which sets your tax bracket")
	localTax := flag.Float64("local-tax", 0, "city tax rate on winnings, e.g. 0.03876 for New York City")
	cash := flag.Float64("jackpot", 0, "jackpot cash value in dollars (0 = fetch the live value)")
	annuity := flag.Float64("annuity", 0, "advertised jackpot in dollars (0 = fetch the live value)")
	sales := flag.Float64("sales", 0, "tickets sold per drawing (0 = estimate from the last drawing)")
	quickPick := flag.Float64("quickpick", 0.7, "share of other players using quick picks (jackpot split model)")
	bias := flag.Float64("birthday-bias", 2, "how much more often people pick 1-31 (jackpot split model)")
	draws := flag.Int("draws", 0, "drawings to play for the long-run view (0 = one year)")
	trials := flag.Int("trials", 20_000, "simulated seasons for the long-run view")
	exactMax := flag.Int("exact-max", 300, "check every possible drawing when you have at most this many tickets")
	sims := flag.Int("sims", 2_000_000, "random drawings to sample when there are too many tickets for the exact check")
	refresh := flag.Bool("refresh", false, "force re-download of winning numbers")
	out := flag.String("out", "combo-list.txt", "file to save your numbers to (empty to skip)")
	dataDir := flag.String("data", "data", "directory for cached winning-number history")
	seed := flag.Uint64("seed", 0, "random seed (0 = random)")
	check := flag.String("check", "", "check a saved ticket file (e.g. combo-list.txt) against the drawing results")
	maxTickets := flag.Int("max-tickets", 2_000, "refuse budgets that buy more tickets than this (the odds work gets slow)")
	checkDate := flag.String("date", "", "with -check: drawing date to check, e.g. 2026-10-24 (default: the file's date)")
	flag.Parse()

	if err := validateFlags(flagValues{
		Budget: *budget, Target: *target, Income: *income, LocalTax: *localTax, QuickPick: *quickPick, Bias: *bias,
		Cash: *cash, Annuity: *annuity, Sales: *sales,
		Draws: *draws, Trials: *trials, Sims: *sims, ExactMax: *exactMax, MaxTickets: *maxTickets,
	}); err != nil {
		fatalf("%v", err)
	}

	if *check != "" {
		tax, err := newTaxes(*filing, *income, *state, *localTax)
		if err != nil {
			fatalf("%v", err)
		}
		runCheck(*check, *gameFlag, *checkDate, *dataDir, tax)
		return
	}

	if _, ok := strategies[*strategy]; !ok {
		fatalf("unknown strategy %q", *strategy)
	}
	in := bufio.NewReader(os.Stdin)
	fmt.Println(" Hello ....Are we feeling risky today? ")

	interactive := *gameFlag == "" || *budget <= 0
	g := chooseGame(*gameFlag, in)
	opts := Options{PowerPlay: *powerPlay, DoublePlay: *doublePlay}
	if g.PowerPlay == nil && (opts.PowerPlay || opts.DoublePlay) {
		fatalf("Power Play and Double Play are Powerball add-ons; Mega Millions has its multiplier built in")
	}
	if *budget <= 0 {
		*budget = askFloat(in, fmt.Sprintf("How much do you want to spend? ($%.0f per ticket): $", g.costPerTicket(opts)))
	}
	if interactive && *state == "" {
		*state = strings.TrimSpace(readLine(in, "Your state for taxes (2 letters, blank to skip): "))
	}
	tax, err := newTaxes(*filing, *income, *state, *localTax)
	if err != nil {
		fatalf("%v", err)
	}
	if tax.State == "CA" && (opts.PowerPlay || opts.DoublePlay) {
		fatalf("California doesn't offer Power Play or Double Play")
	}
	cost := g.costPerTicket(opts)
	n, err := ticketsForBudget(*budget, cost, *maxTickets, g.Name)
	if err != nil {
		fatalf("%v", err)
	}

	s := *seed
	if s == 0 {
		s = uint64(time.Now().UnixNano())
	}
	rng := rand.New(rand.NewPCG(s, s^0x9e3779b97f4a7c15))

	fmt.Println("Updating winning numbers.. .. .. ..")
	history, err := loadHistory(g, *dataDir, *refresh)
	if err != nil {
		fatalf("%v", err)
	}
	st := analyze(g, history)
	printHistory(g, history, st)

	live := currentJackpot(g, history[0].Date, *dataDir, *cash, *annuity, *sales)
	split := SplitModel{Sales: live.Sales, QuickPick: *quickPick, BirthdayBias: *bias}

	fmt.Println("\nStarting Calculation.. .. .. ..")
	tickets := generateTickets(g, st, n, *strategy, rng)
	printTickets(g, tickets, *strategy, opts)
	if *out != "" {
		tf := TicketFile{Game: g, Draw: g.nextDraw(time.Now()), Options: opts, Tickets: tickets}
		if err := saveTickets(*out, tf); err != nil {
			fmt.Fprintln(os.Stderr, "warning:", err)
		} else {
			fmt.Printf("\n Saved to %s for the %s drawing ... try not to lose them\n", *out, tf.Draw.Format("Mon Jan 2"))
			fmt.Printf(" After the drawing, check them with: %s -check %s\n", thisCommand(), *out)
		}
	}

	exact := n <= *exactMax
	start := time.Now()
	hist := matchHistogram(g, tickets, exact, *sims, rng)
	elapsed := time.Since(start)

	share := split.AvgShare(g, tickets)
	jackpotValue := live.Cash * share
	withJP := newOutcomes(newPayout(g, opts, jackpotValue, live.Annuity).gross(hist), tax)
	noJP := newOutcomes(newPayout(g, opts, 0, live.Annuity).gross(hist), tax)

	spent := float64(n) * cost
	if exact {
		fmt.Printf("\nExact odds for these %d tickets ($%s), checked against all %s possible drawings in %.1fs:\n",
			n, commas(spent), commas(binomial(g.WhiteMax, picksPerTicket)*float64(g.SpecialMax)), elapsed.Seconds())
	} else {
		fmt.Printf("\nOdds for these %d tickets ($%s), from %s sampled drawings (too many tickets for the exact check):\n",
			n, commas(spent), commas(float64(*sims)*float64(g.SpecialMax)))
	}
	fmt.Printf("Taxes: %s.\nAll lottery winnings are taxable income, even small ones.\n\n", tax)
	row := func(label, value string) { fmt.Printf("  %-38s: %s\n", label, value) }
	row("Win anything at all", pct(withJP.atLeast(0.01, false)))
	row(fmt.Sprintf("Win $%s+ in prizes (before tax)", commas(spent)), pct(withJP.atLeast(spent, false)))
	row(fmt.Sprintf("Win a $%s+ total (before tax)", commas(*target)), pct(withJP.atLeast(*target, false)))
	row(fmt.Sprintf("Take home $%s+ (after tax)", commas(*target)), pct(withJP.atLeast(*target, true)))
	row("Typical (median) take-home", fmt.Sprintf("$%.0f", withJP.median()))
	row("Average take-home, no jackpot", fmt.Sprintf("$%.2f  (%.0f cents per dollar spent)", noJP.mean(true), 100*noJP.mean(true)/spent))
	roughNote := ""
	if live.Rough {
		roughNote = "  [placeholder jackpot, see below]"
	}
	row("Average take-home, with jackpot", fmt.Sprintf("$%.2f  (%.0f cents per dollar spent)%s", withJP.mean(true), 100*withJP.mean(true)/spent, roughNote))

	printJackpot(g, tickets, live, split, share, tax)

	need := ticketsNeeded(g, *target, 0.9, jackpotValue)
	// base-game tickets only, matching what ticketsNeeded counts
	base := newOutcomes(newPayout(g, Options{}, 0, live.Annuity).gross(hist), tax)
	perTicket := base.mean(true) / float64(n)
	if total := ticketsForTotal(g, st, *strategy, *target, 0.9, rng); total > 0 {
		fmt.Printf("\n  To win $%s+ in total (many small prizes added up) in 90%% of drawings you'd need about\n", commas(*target))
		fmt.Printf("  %s tickets ($%s), and on average you'd take home only $%s of that after tax.\n",
			commas(float64(total)), commas(float64(total)*g.TicketPrice), commas(float64(total)*perTicket))
	} else {
		fmt.Printf("\n  Even %s tickets ($%s) wouldn't win $%s+ in total (many small prizes added up) in 90%% of drawings.\n",
			commas(maxTotalSearch), commas(maxTotalSearch*g.TicketPrice), commas(*target))
	}
	fmt.Printf("  For a 90%% chance at a single $%s+ prize you'd need about %s tickets ($%s),\n",
		commas(*target), commas(need), commas(need*g.TicketPrice))
	fmt.Printf("  and on average you'd take home only $%s of that after tax.\n", commas(need*perTicket))

	if *draws <= 0 {
		*draws = g.DrawsPerWeek * 52
	}
	season := playSeason(withJP, *draws, *trials, spent, *target, rng)
	printSeason(g, season, *target)
	if live.Rough {
		fmt.Printf("    (includes the placeholder %s; see the jackpot note above)\n", live.Placeholder)
	}

	if tax.State == "CA" {
		fmt.Println("\n  Note: California pays every non-jackpot prize pari-mutuel (a share of a pool), so real\n  California prizes vary from draw to draw and are usually lower than the fixed amounts used here.")
	}
	if opts.DoublePlay {
		fmt.Println("\n  Note: Double Play is only sold in some states. Check that yours offers it.")
	}
	fmt.Println("\n  No pattern, history or 'card counting' changes these odds: every drawing is independent.")
	fmt.Println("  Play only what you're happy to lose. Problem gambling help: 1-800-GAMBLER")
}

// currentJackpot fetches the live jackpot and sales estimate unless overridden.
func currentJackpot(g *Game, latest time.Time, dataDir string, cash, annuity, sales float64) Live {
	l := Live{Cash: cash, Annuity: annuity, Sales: sales}
	if cash > 0 && annuity > 0 && sales > 0 {
		return l
	}
	fetched, err := loadLive(g, latest, dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: couldn't fetch the live jackpot (%v); using rough defaults, override with -jackpot/-annuity/-sales\n", err)
		fetched = Live{Annuity: 200e6, Cash: 90e6, Sales: 15e6, Rough: true}
		if g.Slug == "megamillions" {
			fetched.Sales = 5e6
		}
	}
	if l.Cash <= 0 {
		l.Cash = fetched.Cash
	}
	if l.Annuity <= 0 {
		l.Annuity = fetched.Annuity
	}
	if l.Sales <= 0 {
		l.Sales = fetched.Sales
	}
	// Name only the figures that actually came from the placeholder defaults.
	if fetched.Rough {
		var ph []string
		for _, f := range []struct {
			given bool
			name  string
		}{{annuity > 0, "advertised jackpot"}, {cash > 0, "cash value"}, {sales > 0, "ticket sales"}} {
			if !f.given {
				ph = append(ph, f.name)
			}
		}
		l.Placeholder = strings.Join(ph, ", ")
		l.Rough = len(ph) > 0
	}
	return l
}

func chooseGame(name string, in *bufio.Reader) *Game {
	for name == "" {
		fmt.Println("\n  1) Powerball\n  2) Mega Millions")
		switch strings.TrimSpace(readLine(in, "Choose a game: ")) {
		case "1":
			name = "powerball"
		case "2":
			name = "megamillions"
		}
	}
	if g := findGame(name); g != nil {
		return g
	}
	fatalf("unknown game %q (use powerball or megamillions)", name)
	return nil
}

func printHistory(g *Game, draws []Draw, st *Stats) {
	if len(draws) == 0 {
		fatalf("no drawings found")
	}
	latest := draws[0]
	fmt.Printf("\n%s: %d drawings on file; %d with white balls 1-%d (since %s), %d with %s 1-%d (since %s)\n",
		g.Name, len(draws), st.WhiteDraws, g.WhiteMax, g.RulesSince.Format("Jan 2006"),
		st.SpecialDraws, g.SpecialName, g.SpecialMax, g.SpecialRulesSince.Format("Jan 2006"))
	fmt.Printf("Latest draw %s: %s\n", latest.Date.Format("Mon Jan 2 2006"), Ticket{latest.White, latest.Special})

	hot, cold := ranked(st.WhiteCount), ranked(st.WhiteCount)
	sort.SliceStable(cold, func(i, j int) bool { return st.WhiteCount[cold[i]] < st.WhiteCount[cold[j]] })
	fmt.Printf("Most drawn : %s\n", countList(hot[:8], st.WhiteCount))
	fmt.Printf("Least drawn: %s\n", countList(cold[:8], st.WhiteCount))
	fmt.Printf("Top %-10s %s\n", g.SpecialName+"s:", countList(ranked(st.SpecialCount)[:5], st.SpecialCount))

	fmt.Println("\nDoes the machine show any pattern? Each p is the chance a perfectly fair machine")
	fmt.Println("looks at least this unusual (below 0.05 would be worth a second look):")
	tests := append([]RandomnessTest{
		{"how often each white ball comes up", st.WhiteP},
		{"how often each " + g.SpecialName + " comes up", st.SpecialP},
	}, st.Tests...)
	flagged := 0
	for _, t := range tests {
		mark := ""
		if t.P < 0.05 {
			mark = "  <- unusual"
			flagged++
		}
		fmt.Printf("  %-40s p = %.2f%s\n", t.Name, t.P, mark)
	}
	switch {
	case flagged == 0:
		fmt.Println("  -> Everything looks exactly like a fair, random machine. No number is favored or 'due'.")
	case flagged == 1:
		fmt.Printf("  -> One of %d tests flagged, about what chance alone produces (1 in 20 per test).\n", len(tests))
	default:
		fmt.Printf("  -> %d of %d tests flagged. Still no evidence it predicts the next draw.\n", flagged, len(tests))
	}
}

func countList(nums, counts []int) string {
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = fmt.Sprintf("%d(%d)", n, counts[n])
	}
	return strings.Join(parts, " ")
}

func printTickets(g *Game, tickets []Ticket, strategy string, opts Options) {
	var extras []string
	if opts.PowerPlay {
		extras = append(extras, "Power Play")
	}
	if opts.DoublePlay {
		extras = append(extras, "Double Play")
	}
	with := ""
	if len(extras) > 0 {
		with = " with " + strings.Join(extras, " and ")
	}
	fmt.Printf("\n Winner Winner Chicken Dinner !!!  %d %s tickets%s (%s strategy: %s)\n\n",
		len(tickets), g.Name, with, strategy, strategies[strategy])
	for i, t := range tickets {
		fmt.Printf("  %3d)  %s\n", i+1, t)
	}
}

func printJackpot(g *Game, tickets []Ticket, live Live, split SplitModel, share float64, tax Taxes) {
	birthday := Ticket{White: [picksPerTicket]int{3, 7, 12, 19, 25}, Special: 1}
	jp := 1 / (binomial(g.WhiteMax, picksPerTicket) * float64(g.SpecialMax))
	fmt.Printf("\n  Jackpot: $%s advertised, $%s cash; about %s tickets sold per drawing.\n",
		commas(live.Annuity), commas(live.Cash), commas(live.Sales))
	if live.Rough {
		fmt.Printf("  (ROUGH PLACEHOLDER for the %s: the live jackpot couldn't be fetched, so jackpot\n", live.Placeholder)
		fmt.Println("   figures here and in the one-year view are estimates. Pass -jackpot, -annuity and -sales for real numbers.)")
	}
	fmt.Printf("  Chance one of your tickets hits it: 1 in %s.\n", commas(1/(jp*float64(len(tickets)))))
	fmt.Printf("  If you do, you'd expect to keep %.1f%% of it after splits (a birthday ticket like %s: %.1f%%),\n",
		share*100, birthday, split.Share(g, birthday)*100)
	fmt.Printf("  or $%s after tax.\n", commas(tax.Net(live.Cash*share)))
}

func printSeason(g *Game, s Season, target float64) {
	years := float64(s.Draws) / float64(g.DrawsPerWeek*52)
	fmt.Printf("\n  Playing these tickets every drawing for %d drawings (%.1f years): spent $%s\n",
		s.Draws, years, commas(s.Spent))
	row := func(label, value string) { fmt.Printf("    %-33s: %s\n", label, value) }
	row("Finish ahead of what you spent", pct(s.Ahead))
	row(fmt.Sprintf("Win a $%s+ prize at least once", commas(target)), pct(s.AnyTarget))
	row("Total take-home, typical", "$"+commas(s.P50))
	row("Total take-home, unlucky 10%", fmt.Sprintf("$%s or less", commas(s.P10)))
	row("Total take-home, lucky 10%", fmt.Sprintf("$%s or more", commas(s.P90)))
	row("Typical net loss", "$"+commas(s.Spent-s.P50))
}

func pct(p float64) string {
	if p <= 0 {
		return "<0.0001%"
	}
	if p < 0.01 {
		return fmt.Sprintf("%.4f%% (about 1 in %s)", p*100, commas(math.Round(1/p)))
	}
	return fmt.Sprintf("%.1f%%", p*100)
}

func commas(v float64) string {
	if math.IsInf(v, 0) {
		return "∞"
	}
	s := strconv.FormatFloat(math.Round(math.Abs(v)), 'f', 0, 64)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if v < 0 {
		s = "-" + s
	}
	return s
}

// ticketsForBudget is how many whole tickets budget buys, refusing fewer than
// one or more than max (checked before converting, so huge budgets can't overflow).
func ticketsForBudget(budget, cost float64, max int, name string) (int, error) {
	whole := math.Floor(budget / cost)
	if whole < 1 {
		return 0, fmt.Errorf("$%.2f doesn't buy a $%.0f %s ticket", budget, cost, name)
	}
	if whole > float64(max) {
		return 0, fmt.Errorf("$%s buys more than %s tickets, which would take a very long time to analyze; lower -budget or raise -max-tickets",
			commas(budget), commas(float64(max)))
	}
	return int(whole), nil
}

func readLine(in *bufio.Reader, prompt string) string {
	fmt.Print(prompt)
	line, err := in.ReadString('\n')
	if err != nil && line == "" {
		fatalf("no input")
	}
	return line
}

func askFloat(in *bufio.Reader, prompt string) float64 {
	for {
		v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(readLine(in, prompt)), "$")), 64)
		if err == nil && v > 0 && !math.IsInf(v, 0) {
			return v
		}
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
	os.Exit(1)
}
