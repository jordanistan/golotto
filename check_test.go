package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCheckTicket(t *testing.T) {
	pb := game(t, "powerball")
	draw := Draw{
		White: [5]int{1, 21, 44, 50, 57}, Special: 5, Multiplier: 2,
		DoublePlay: &Ticket{White: [5]int{7, 23, 31, 45, 59}, Special: 8},
	}
	pp := Options{PowerPlay: true, DoublePlay: true}
	cases := []struct {
		t      Ticket
		opts   Options
		amount float64
		dp     float64
	}{
		{Ticket{[5]int{1, 12, 21, 44, 50}, 5}, pp, 100_000, 0},       // 4 + PB, 2X
		{Ticket{[5]int{1, 12, 21, 44, 50}, 5}, Options{}, 50_000, 0}, // no Power Play
		{Ticket{[5]int{1, 21, 44, 50, 57}, 9}, pp, 2_000_000, 0},     // Match 5 with Power Play is fixed
		{Ticket{[5]int{2, 7, 23, 31, 45}, 8}, pp, 0, 50_000},         // Double Play 4 + PB
		{Ticket{[5]int{10, 11, 12, 13, 14}, 5}, pp, 8, 0},            // PB only, 2X
		{Ticket{[5]int{60, 61, 62, 63, 64}, 1}, pp, 0, 0},            // nothing
	}
	for _, c := range cases {
		r := checkTicket(pb, c.t, draw, c.opts)
		if r.Min != c.amount || r.Max != c.amount || r.DP != c.dp {
			t.Errorf("%s: got $%v-$%v, DP $%v; want $%v, DP $%v", c.t, r.Min, r.Max, r.DP, c.amount, c.dp)
		}
	}
	if r := checkTicket(pb, Ticket{draw.White, 5}, draw, pp); !r.Jackpot {
		t.Errorf("jackpot not detected")
	}

	mm := game(t, "megamillions")
	r := checkTicket(mm, Ticket{[5]int{2, 3, 13, 28, 33}, 3}, Draw{White: [5]int{13, 28, 33, 35, 48}, Special: 3}, Options{})
	if r.Min != 400 || r.Max != 2_000 {
		t.Errorf("mega millions 3 + MB = $%v-$%v, want $400-$2,000", r.Min, r.Max)
	}
}

func TestTicketFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "combo-list.txt")
	g := game(t, "powerball")
	want := TicketFile{Game: g, Draw: date(2026, time.October, 24), Options: Options{PowerPlay: true},
		Tickets: []Ticket{{[5]int{3, 24, 53, 57, 68}, 24}, {[5]int{5, 7, 37, 58, 65}, 23}}}
	if err := saveTickets(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := loadTickets(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Game != g || !got.Draw.Equal(want.Draw) || got.Options != want.Options || len(got.Tickets) != 2 || got.Tickets[1] != want.Tickets[1] {
		t.Errorf("round trip = %+v", got)
	}
}

func TestNextDraw(t *testing.T) {
	et, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no time zone data")
	}
	pb, mm := game(t, "powerball"), game(t, "megamillions")
	friNoon := time.Date(2026, time.October, 23, 12, 0, 0, 0, et)
	friLate := time.Date(2026, time.October, 23, 22, 30, 0, 0, et)
	for _, c := range []struct {
		g    *Game
		now  time.Time
		want time.Time
	}{
		{pb, friNoon, date(2026, time.October, 24)},
		{mm, friNoon, date(2026, time.October, 23)},
		{mm, friLate, date(2026, time.October, 27)},
	} {
		if got := c.g.nextDraw(c.now); !got.Equal(c.want) {
			t.Errorf("%s at %v: next draw %v, want %v", c.g.Name, c.now, got, c.want)
		}
	}
}
