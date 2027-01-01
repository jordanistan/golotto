package main

import "time"

// Prize is one prize tier: match White main numbers plus (optionally) the special ball.
type Prize struct {
	White   int
	Special bool
	Amount  float64 // base amount in dollars; 0 for the jackpot
	Jackpot bool
}

// Multiplier is a multiplier value and its probability.
type Multiplier struct {
	Factor float64
	Prob   float64
}

// PowerPlay is Powerball's optional add-on: one multiplier is drawn for the whole
// drawing and applies to every Power Play ticket's non-jackpot prize.
type PowerPlay struct {
	Price float64
	// Multipliers when the advertised jackpot is above TenXMaxJackpot (no 10X ball).
	Multipliers []Multiplier
	// MultipliersTenX when the advertised jackpot is TenXMaxJackpot or less.
	MultipliersTenX []Multiplier
	TenXMaxJackpot  float64
	// Match5Prize replaces the multiplied Match 5 prize.
	Match5Prize float64
}

// DoublePlay is Powerball's optional second drawing using the same numbers.
type DoublePlay struct {
	Price   float64
	Amounts []float64 // aligned with Game.Prizes
}

// Game describes the current rules of a draw game.
type Game struct {
	Name        string
	Slug        string
	WhiteMax    int // white balls are 1..WhiteMax, 5 drawn
	SpecialMax  int // special ball is 1..SpecialMax
	SpecialName string
	TicketPrice float64
	Prizes      []Prize
	// Multipliers are built into every ticket and assigned per ticket (Mega
	// Millions since April 2025). Empty means base amounts.
	Multipliers  []Multiplier
	PowerPlay    *PowerPlay
	DoublePlay   *DoublePlay
	DrawDays     []time.Weekday // drawings are around 11 pm Eastern
	DrawsPerWeek int
	// RulesSince is the first draw under the current number matrix. Older draws
	// used different ball ranges and are excluded from the statistics.
	RulesSince        time.Time
	SpecialRulesSince time.Time
	DataURL           string
}

const picksPerTicket = 5

// sodaURL is the data.ny.gov SODA endpoint for a dataset, as CSV. The old
// /api/views/<id>/rows.csv export was retired on 2026-12-22 (410 Gone). SODA
// returns 1,000 rows unless told otherwise; both games have fewer than 5,000.
func sodaURL(dataset string) string {
	return "https://data.ny.gov/resource/" + dataset + ".csv?$limit=50000&$order=draw_date%20DESC"
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// mults builds a multiplier table from (factor, balls) pairs out of total balls.
func mults(total float64, pairs ...float64) []Multiplier {
	var out []Multiplier
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, Multiplier{pairs[i], pairs[i+1] / total})
	}
	return out
}

// Prize tables as published by the lotteries (verify before relying on them:
// https://www.powerball.com/powerball-prize-chart,
// https://www.palottery.pa.gov/games/mega-millions/prizes-odds.aspx).
var games = []Game{
	{
		Name:        "Powerball",
		Slug:        "powerball",
		WhiteMax:    69,
		SpecialMax:  26,
		SpecialName: "Powerball",
		TicketPrice: 2,
		Prizes: []Prize{
			{5, true, 0, true},
			{5, false, 1_000_000, false},
			{4, true, 50_000, false},
			{4, false, 100, false},
			{3, true, 100, false},
			{3, false, 7, false},
			{2, true, 7, false},
			{1, true, 4, false},
			{0, true, 4, false},
		},
		PowerPlay: &PowerPlay{
			Price:           1,
			Multipliers:     mults(42, 2, 24, 3, 13, 4, 3, 5, 2),
			MultipliersTenX: mults(43, 2, 24, 3, 13, 4, 3, 5, 2, 10, 1),
			TenXMaxJackpot:  150_000_000,
			Match5Prize:     2_000_000,
		},
		DoublePlay: &DoublePlay{
			Price:   1,
			Amounts: []float64{10_000_000, 500_000, 50_000, 500, 500, 20, 20, 10, 7},
		},
		DrawDays:          []time.Weekday{time.Monday, time.Wednesday, time.Saturday},
		DrawsPerWeek:      3,
		RulesSince:        date(2015, time.October, 7),
		SpecialRulesSince: date(2015, time.October, 7),
		DataURL:           sodaURL("d6yy-54nr"),
	},
	{
		Name:        "Mega Millions",
		Slug:        "megamillions",
		WhiteMax:    70,
		SpecialMax:  24,
		SpecialName: "Mega Ball",
		TicketPrice: 5,
		Prizes: []Prize{
			{5, true, 0, true},
			{5, false, 1_000_000, false},
			{4, true, 10_000, false},
			{4, false, 500, false},
			{3, true, 200, false},
			{3, false, 10, false},
			{2, true, 10, false},
			{1, true, 7, false},
			{0, true, 5, false},
		},
		Multipliers:       mults(32, 2, 15, 3, 10, 4, 4, 5, 2, 10, 1),
		DrawDays:          []time.Weekday{time.Tuesday, time.Friday},
		DrawsPerWeek:      2,
		RulesSince:        date(2017, time.October, 31),
		SpecialRulesSince: date(2025, time.April, 8),
		DataURL:           sodaURL("5xaw-6ayf"),
	},
}

// tierIndex returns the index into g.Prizes for a match, or -1 if it pays nothing.
func (g *Game) tierIndex(white int, special bool) int {
	for i, p := range g.Prizes {
		if p.White == white && p.Special == special {
			return i
		}
	}
	return -1
}

func (g *Game) jackpotTier() int { return g.tierIndex(picksPerTicket, true) }

// Options are the add-ons chosen for every ticket.
type Options struct {
	PowerPlay  bool
	DoublePlay bool
}

func (g *Game) costPerTicket(o Options) float64 {
	c := g.TicketPrice
	if o.PowerPlay && g.PowerPlay != nil {
		c += g.PowerPlay.Price
	}
	if o.DoublePlay && g.DoublePlay != nil {
		c += g.DoublePlay.Price
	}
	return c
}

// salesCutoffHour is a safe Eastern-time hour after which tickets count for the
// following drawing (cutoffs vary by state, usually 1-2 hours before the draw).
const salesCutoffHour = 21

// nextDraw is the date of the drawing a ticket bought at now would be in.
func (g *Game) nextDraw(now time.Time) time.Time {
	if et, err := time.LoadLocation("America/New_York"); err == nil {
		now = now.In(et)
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	for i := 0; i < 8; i++ {
		d := day.AddDate(0, 0, i)
		for _, wd := range g.DrawDays {
			if d.Weekday() == wd && (i > 0 || now.Hour() < salesCutoffHour) {
				return d
			}
		}
	}
	return day
}

// isDrawDay reports whether g has a drawing on d's weekday.
func (g *Game) isDrawDay(d time.Time) bool {
	for _, wd := range g.DrawDays {
		if d.Weekday() == wd {
			return true
		}
	}
	return false
}
