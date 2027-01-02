package main

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

// TicketFile is a saved set of tickets and the drawing they were bought for.
type TicketFile struct {
	Game    *Game
	Draw    time.Time
	Options Options
	Tickets []Ticket
	// Skipped are line numbers that looked like tickets but couldn't be read.
	Skipped []int
}

var (
	ticketLine = regexp.MustCompile(`^\s*(?:\d+\)\s*)?(\d{1,2})\s+(\d{1,2})\s+(\d{1,2})\s+(\d{1,2})\s+(\d{1,2})\s+\[(\d{1,2})\]`)
	headerLine = regexp.MustCompile(`^# golotto (.*)$`)
	// looksLikeTicket is a line holding five or more separate 1-3 digit numbers
	// (3 so out-of-range typos like 168 are caught) separated only by spaces or
	// punctuation, never words or parts of longer digit runs like years, that
	// ticketLine rejected.
	looksLikeTicket = regexp.MustCompile(`(?:^|[^\dA-Za-z])\d{1,3}(?:[^\dA-Za-z]+\d{1,3}){4,}(?:[^\dA-Za-z]|$)`)
)

func saveTickets(path string, tf TicketFile) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# golotto game=%s draw=%s powerplay=%t doubleplay=%t\n",
		tf.Game.Slug, tf.Draw.Format("2006-01-02"), tf.Options.PowerPlay, tf.Options.DoublePlay)
	fmt.Fprintf(&b, "Hello Beautiful:\n\nHere are your %s numbers for the %s drawing:\n\n",
		tf.Game.Name, tf.Draw.Format("Mon Jan 2, 2006"))
	for _, t := range tf.Tickets {
		fmt.Fprintln(&b, t)
	}
	fmt.Fprintf(&b, "\nCheck them after the drawing with: %s -check %s\n", thisCommand(), path)
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// loadTickets reads a ticket file. Files without a golotto header (or typed by
// hand) need the game given separately; the draw date is then left zero.
func loadTickets(path string, gameOverride string) (TicketFile, error) {
	var tf TicketFile
	f, err := os.Open(path)
	if err != nil {
		return tf, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := sc.Text()
		if m := headerLine.FindStringSubmatch(line); m != nil {
			for _, kv := range strings.Fields(m[1]) {
				k, v, _ := strings.Cut(kv, "=")
				switch k {
				case "game":
					tf.Game = findGame(v)
				case "draw":
					if tf.Draw, err = time.Parse("2006-01-02", v); err != nil {
						return tf, fmt.Errorf("%s: the header's draw=%s isn't a real date (expected draw=2026-10-24); fix that line", path, v)
					}
				case "powerplay":
					tf.Options.PowerPlay = v == "true"
				case "doubleplay":
					tf.Options.DoublePlay = v == "true"
				}
			}
			continue
		}
		if m := ticketLine.FindStringSubmatch(line); m != nil {
			fields := m[1:]
			t, _ := parseNumbers(fields)
			tf.Tickets = append(tf.Tickets, t)
		} else if looksLikeTicket.MatchString(line) {
			tf.Skipped = append(tf.Skipped, lineNo)
		}
	}
	if err := sc.Err(); err != nil {
		return tf, fmt.Errorf("reading %s: %w", path, err)
	}
	if gameOverride != "" {
		if tf.Game = findGame(gameOverride); tf.Game == nil {
			return tf, fmt.Errorf("unknown game %q (use powerball or megamillions)", gameOverride)
		}
	}
	if tf.Game != nil && tf.Game.PowerPlay == nil {
		tf.Options.PowerPlay = false
	}
	if tf.Game != nil && tf.Game.DoublePlay == nil {
		tf.Options.DoublePlay = false
	}
	if tf.Game == nil {
		return tf, fmt.Errorf("%s doesn't say which game it's for; add -game powerball or -game megamillions", path)
	}
	if len(tf.Tickets) == 0 {
		return tf, fmt.Errorf("no tickets found in %s (expected lines like \"03 24 53 57 68  [24]\")", path)
	}
	for _, t := range tf.Tickets {
		if err := validTicket(tf.Game, t); err != nil {
			return tf, err
		}
	}
	return tf, nil
}

func validTicket(g *Game, t Ticket) error {
	for i, n := range t.White {
		if n < 1 || n > g.WhiteMax || (i > 0 && n == t.White[i-1]) {
			return fmt.Errorf("ticket %s isn't valid for %s (white balls are 5 different numbers 1-%d)", t, g.Name, g.WhiteMax)
		}
	}
	if t.Special < 1 || t.Special > g.SpecialMax {
		return fmt.Errorf("ticket %s isn't valid for %s (%s is 1-%d)", t, g.Name, g.SpecialName, g.SpecialMax)
	}
	return nil
}

func findGame(name string) *Game {
	key := strings.ReplaceAll(strings.ToLower(name), " ", "")
	for i := range games {
		if games[i].Slug == key {
			return &games[i]
		}
	}
	return nil
}

// TicketResult is what one ticket won in one drawing.
type TicketResult struct {
	White   int
	Special bool
	Tier    int // -1 if no prize
	// Min and Max are equal except for Mega Millions, whose multiplier is
	// printed on each ticket rather than drawn.
	Min, Max float64
	Jackpot  bool
	DPWhite  int
	DPMatch  bool
	DP       float64
}

func checkTicket(g *Game, t Ticket, d Draw, opts Options) TicketResult {
	r := TicketResult{White: overlap(t.White, d.White), Special: t.Special == d.Special}
	r.Tier = g.tierIndex(r.White, r.Special)
	if r.Tier >= 0 {
		pr := g.Prizes[r.Tier]
		switch {
		case pr.Jackpot:
			r.Jackpot = true
		case len(g.Multipliers) > 0:
			lo, hi := g.Multipliers[0].Factor, g.Multipliers[0].Factor
			for _, m := range g.Multipliers {
				lo, hi = minFloat(lo, m.Factor), maxFloat(hi, m.Factor)
			}
			r.Min, r.Max = pr.Amount*lo, pr.Amount*hi
		case opts.PowerPlay && g.PowerPlay != nil && pr.White == picksPerTicket:
			r.Min = g.PowerPlay.Match5Prize
		case opts.PowerPlay && d.Multiplier > 0:
			r.Min = pr.Amount * float64(d.Multiplier)
		default:
			r.Min = pr.Amount
		}
		if r.Max < r.Min {
			r.Max = r.Min
		}
	}
	if opts.DoublePlay && g.DoublePlay != nil && d.DoublePlay != nil {
		r.DPWhite = overlap(t.White, d.DoublePlay.White)
		r.DPMatch = t.Special == d.DoublePlay.Special
		if tier := g.tierIndex(r.DPWhite, r.DPMatch); tier >= 0 {
			r.DP = g.DoublePlay.Amounts[tier]
		}
	}
	return r
}

func runCheck(path, gameOverride, dateOverride, dataDir string, tax Taxes) {
	tf, err := loadTickets(path, gameOverride)
	if err != nil {
		fatalf("%v", err)
	}
	g := tf.Game
	for _, n := range tf.Skipped {
		fmt.Fprintf(os.Stderr, "warning: %s line %d looks like a ticket but isn't in the form \"03 24 53 57 68 [24]\"; it was NOT checked\n", path, n)
	}
	if dateOverride != "" {
		if tf.Draw, err = time.Parse("2006-01-02", dateOverride); err != nil {
			fatalf("-date must look like 2026-10-24")
		}
	}

	history, err := loadHistory(g, dataDir, false)
	if err == nil && (tf.Draw.IsZero() || history[0].Date.Before(tf.Draw)) {
		// The cached copy may predate the drawing; get the newest results.
		history, err = loadHistory(g, dataDir, true)
	}
	if err != nil {
		fatalf("%v", err)
	}
	if tf.Draw.IsZero() {
		tf.Draw = history[0].Date
		fmt.Printf("No drawing date in %s; checking the latest drawing.\n", path)
	}
	var draw *Draw
	for i := range history {
		if history[i].Date.Equal(tf.Draw) {
			draw = &history[i]
			break
		}
	}
	if draw == nil {
		if !g.isDrawDay(tf.Draw) {
			fatalf("%s doesn't draw on %ss (%s); check the date", g.Name, tf.Draw.Weekday(), tf.Draw.Format("Jan 2, 2006"))
		}
		if tf.Draw.After(history[0].Date) {
			fmt.Printf("Results for the %s %s drawing aren't posted yet (latest is %s).\n",
				g.Name, tf.Draw.Format("Mon Jan 2"), history[0].Date.Format("Mon Jan 2"))
			fmt.Println("The official data usually updates the morning after a drawing. Try again later.")
			return
		}
		fatalf("there was no %s drawing on %s", g.Name, tf.Draw.Format("Mon Jan 2, 2006"))
	}

	fmt.Print(drawingHeader(g, draw, tf.Options))

	var lo, hi float64
	jackpot, winners := false, 0
	for i, t := range tf.Tickets {
		r := checkTicket(g, t, *draw, tf.Options)
		line := fmt.Sprintf("  %3d)  %s   matched %d%s", i+1, t, r.White, plusSpecial(g, r.Special))
		switch {
		case r.Jackpot:
			line += "   *** JACKPOT! Sign the back of this ticket and call your state lottery. ***"
			jackpot = true
		case r.Max > r.Min:
			line += fmt.Sprintf("   wins $%s x the multiplier on your ticket = $%s-$%s",
				commas(g.Prizes[r.Tier].Amount), commas(r.Min), commas(r.Max))
		case r.Min > 0:
			line += fmt.Sprintf("   wins $%s", commas(r.Min))
		}
		if r.DP > 0 {
			line += fmt.Sprintf("   Double Play: matched %d%s, wins $%s", r.DPWhite, plusSpecial(g, r.DPMatch), commas(r.DP))
		}
		if r.Jackpot || r.Min > 0 || r.DP > 0 {
			winners++
		}
		lo += r.Min + r.DP
		hi += r.Max + r.DP
		fmt.Println(line)
	}

	spent := float64(len(tf.Tickets)) * g.costPerTicket(tf.Options)
	fmt.Printf("\n%d of %d tickets won. Spent $%s.\n", winners, len(tf.Tickets), commas(spent))
	switch {
	case jackpot:
		fmt.Println("You hit the jackpot. Talk to a lawyer and a tax adviser before claiming.")
	case hi == 0:
		fmt.Printf("No prizes this time: down $%s.\n", commas(spent))
	case hi > lo:
		fmt.Printf("Total prizes: $%s-$%s depending on the multipliers printed on your tickets.\n", commas(lo), commas(hi))
		fmt.Printf("After tax (%s): about $%s-$%s.\n", tax, commas(tax.Net(lo)), commas(tax.Net(hi)))
	default:
		fmt.Printf("Total prizes: $%s (%s $%s overall). After tax: about $%s.\n",
			commas(lo), upDown(lo-spent), commas(abs(lo-spent)), commas(tax.Net(lo)))
	}
	if hi > 600 {
		fmt.Println("Prizes over $600 are claimed at a lottery office or claim center, not a store.")
	}
}

func plusSpecial(g *Game, hit bool) string {
	if hit {
		return " + " + g.SpecialName
	}
	return ""
}

func upDown(v float64) string {
	if v >= 0 {
		return "up"
	}
	return "down"
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

// nationalNote answers "why New York?" for players elsewhere: both games are
// drawn once for every state that sells them, so the numbers are the same
// everywhere, and data.ny.gov is just the free public copy golotto reads.
const nationalNote = "These are the national numbers, the same in every state (from New York's public copy, data.ny.gov)."

// drawingHeader is the block runCheck prints before the ticket results.
func drawingHeader(g *Game, draw *Draw, opts Options) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s drawing %s: %s", g.Name, draw.Date.Format("Mon Jan 2, 2006"), Ticket{draw.White, draw.Special})
	if opts.PowerPlay && draw.Multiplier > 0 {
		fmt.Fprintf(&b, "   Power Play %dX", draw.Multiplier)
	}
	b.WriteString("\n")
	if opts.DoublePlay {
		if draw.DoublePlay != nil {
			fmt.Fprintf(&b, "Double Play numbers: %s\n", *draw.DoublePlay)
		} else {
			b.WriteString("No Double Play results were published for this drawing.\n")
		}
	}
	b.WriteString(nationalNote + "\n\n")
	return b.String()
}
