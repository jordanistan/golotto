package main

// Regression tests for defects found in the release rehearsal (RELEASE_READINESS.md).

import (
	"encoding/json"
	"errors"
	"math"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// D1: a history file with a valid header but no usable rows must be an error,
// not an empty slice (callers index history[0]).
func TestParseHistoryNoValidRows(t *testing.T) {
	for name, in := range map[string]string{
		"header only":  "Draw Date,Winning Numbers,Multiplier\n",
		"no good rows": "Draw Date,Winning Numbers,Multiplier\nbad,1 2 3,1\n01/01/2026,x y z,2\n",
	} {
		draws, err := parseHistory(strings.NewReader(in))
		if err == nil {
			t.Errorf("%s: got %d draws and no error", name, len(draws))
		}
	}
}

// D2: an HTTP 200 that isn't winning-number CSV (e.g. a maintenance page) must
// not replace a good cache, and no temp file may be left behind.
func TestDownloadKeepsGoodCacheOnBadBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<html><body>Down for maintenance</body></html>"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	path := filepath.Join(dir, "powerball.csv")
	good := "Draw Date,Winning Numbers,Multiplier\n10/19/2026,08 31 32 42 48 23,4\n"
	if err := os.WriteFile(path, []byte(good), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := download(srv.URL, path); err == nil {
		t.Error("download accepted a non-CSV body")
	}
	if b, _ := os.ReadFile(path); string(b) != good {
		t.Errorf("cache was overwritten with %q", b)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp*")); len(left) > 0 {
		t.Errorf("temp files left behind: %v", left)
	}
}

// D3: per-tier ticket counts must not wrap around for very large ticket sets.
func TestTierCountsNoOverflow(t *testing.T) {
	g := findGame("powerball")
	const n = 70_000
	tickets := make([]Ticket, n)
	for i := range tickets {
		tickets[i] = Ticket{White: [5]int{1, 2, 3, 4, 5}, Special: 1}
	}
	m := newMatcher(g, tickets)
	hist := map[tierCounts]float64{}
	m.add(whiteMask([5]int{1, 2, 3, 4, 5}), make([]int, n), hist)
	jt := g.jackpotTier()
	found := false
	for k := range hist {
		if int(k[jt]) == n {
			found = true
		}
	}
	if !found {
		t.Errorf("no outcome counts %d jackpot tickets: %v", n, hist)
	}
}

// QA-01: data.ny.gov retired /api/views/<id>/rows.csv (410 Gone, sunset
// 2026-12-22). The SODA /resource/ endpoint serves snake_case columns and ISO dates.
func TestParseHistorySODAFormat(t *testing.T) {
	pb := `"draw_date","winning_numbers","multiplier","double_play_winning_numbers"` + "\n" +
		`"2026-12-30T00:00:00.000","08 11 22 30 58 10","3","05 23 27 46 54 19"` + "\n" +
		`"2026-12-28T00:00:00.000","12 39 40 43 53 18","2",` + "\n"
	draws, err := parseHistory(strings.NewReader(pb))
	if err != nil || len(draws) != 2 {
		t.Fatalf("powerball: %v, %d draws", err, len(draws))
	}
	if !draws[0].Date.Equal(date(2026, time.December, 30)) || draws[0].Special != 10 || draws[0].Multiplier != 3 ||
		draws[0].DoublePlay == nil || draws[0].DoublePlay.Special != 19 {
		t.Errorf("newest = %+v", draws[0])
	}
	mm := `"draw_date","winning_numbers","mega_ball","multiplier"` + "\n" +
		`"2026-12-29T00:00:00.000","02 08 28 52 55","05",` + "\n"
	draws, err = parseHistory(strings.NewReader(mm))
	if err != nil || len(draws) != 1 || draws[0].Special != 5 || draws[0].White != [5]int{2, 8, 28, 52, 55} {
		t.Fatalf("mega millions: %v %+v", err, draws)
	}
	for _, g := range games {
		if strings.Contains(g.DataURL, "/api/views/") || !strings.Contains(g.DataURL, "$limit=") {
			t.Errorf("%s DataURL uses the retired endpoint or the 1,000-row default: %s", g.Name, g.DataURL)
		}
	}
}

// QA-05: an unreadable draw date in a ticket file must be an error, not a
// silent switch to "the latest drawing".
func TestLoadTicketsBadHeaderDate(t *testing.T) {
	path := writeFile(t, "# golotto game=powerball draw=2026-13-45 powerplay=false doubleplay=false\n01 02 03 04 05  [06]\n")
	if _, err := loadTickets(path, ""); err == nil {
		t.Error("bad draw date accepted")
	}
}

// QA-11: -game megamillions on a Powerball file must drop Powerball-only add-ons.
func TestLoadTicketsGameOverrideDropsAddOns(t *testing.T) {
	path := writeFile(t, "# golotto game=powerball draw=2026-10-24 powerplay=true doubleplay=true\n03 24 53 57 68  [24]\n")
	tf, err := loadTickets(path, "megamillions")
	if err != nil {
		t.Fatal(err)
	}
	if tf.Options.PowerPlay || tf.Options.DoublePlay {
		t.Errorf("Mega Millions kept Powerball add-ons: %+v", tf.Options)
	}
}

// QA-08 / QA-09: lines that look like tickets but don't parse are reported,
// and one very long line doesn't stop the whole file being read.
func TestLoadTicketsReportsSkippedLines(t *testing.T) {
	long := strings.Repeat("x", 100_000)
	path := writeFile(t, "# golotto game=powerball\n03 24 53 57 68  [24]\n01 21 44 50 57 05\n"+long+"\n05 07 37 58 65  [23]\n")
	tf, err := loadTickets(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(tf.Tickets) != 2 {
		t.Errorf("got %d tickets, want 2", len(tf.Tickets))
	}
	if len(tf.Skipped) != 1 || tf.Skipped[0] != 3 {
		t.Errorf("skipped lines = %v, want [3]", tf.Skipped)
	}
}

// QA-06: a date that isn't one of the game's draw days never had a drawing.
func TestIsDrawDay(t *testing.T) {
	mm := findGame("megamillions")
	if mm.isDrawDay(date(2026, time.October, 21)) { // a Wednesday
		t.Error("Mega Millions doesn't draw on Wednesdays")
	}
	if !mm.isDrawDay(date(2026, time.October, 20)) { // a Tuesday
		t.Error("Mega Millions draws on Tuesdays")
	}
}

// QA-10 / QA-12 / QA-13: out-of-range numbers are rejected up front instead of
// panicking or printing misleading results.
func TestValidateFlags(t *testing.T) {
	ok := flagValues{Budget: 20, Target: 100, Income: 60_000, LocalTax: 0.03876, QuickPick: 0.7, Bias: 2,
		Draws: 0, Trials: 20_000, Sims: 2_000_000, ExactMax: 300, MaxTickets: 1000}
	if err := validateFlags(ok); err != nil {
		t.Fatalf("valid flags rejected: %v", err)
	}
	nan := math.NaN()
	for name, mod := range map[string]func(*flagValues){
		"trials 0":      func(f *flagValues) { f.Trials = 0 },
		"trials -3":     func(f *flagValues) { f.Trials = -3 },
		"sims 0":        func(f *flagValues) { f.Sims = 0 },
		"draws -5":      func(f *flagValues) { f.Draws = -5 },
		"exact-max -1":  func(f *flagValues) { f.ExactMax = -1 },
		"budget -5":     func(f *flagValues) { f.Budget = -5 },
		"budget NaN":    func(f *flagValues) { f.Budget = nan },
		"budget Inf":    func(f *flagValues) { f.Budget = math.Inf(1) },
		"target 0":      func(f *flagValues) { f.Target = 0 },
		"income -1":     func(f *flagValues) { f.Income = -1 },
		"local-tax -1":  func(f *flagValues) { f.LocalTax = -1 },
		"local-tax 2":   func(f *flagValues) { f.LocalTax = 2 },
		"quickpick 5":   func(f *flagValues) { f.QuickPick = 5 },
		"bias -2":       func(f *flagValues) { f.Bias = -2 },
		"jackpot -1":    func(f *flagValues) { f.Cash = -1 },
		"sales -5":      func(f *flagValues) { f.Sales = -5 },
		"max-tickets 0": func(f *flagValues) { f.MaxTickets = 0 },
	} {
		f := ok
		mod(&f)
		if err := validateFlags(f); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// QA-02 / QA-03: the "how many tickets for a $X total" search must finish
// promptly, and report an unreachable target instead of hanging.
func TestTicketsForTotalBounded(t *testing.T) {
	g := findGame("megamillions")
	st := analyze(g, nil)
	rng := rand.New(rand.NewPCG(1, 2))
	start := time.Now()
	if n := ticketsForTotal(g, st, "unpopular", 1e12, 0.9, rng); n != -1 {
		t.Errorf("unreachable target returned %d", n)
	}
	if n := ticketsForTotal(g, st, "unpopular", 500, 0.9, rng); n == 0 {
		t.Errorf("README example target $500 returned 0")
	}
	limit := 60 * time.Second
	if raceEnabled {
		limit *= 10 // the race detector slows this CPU-bound search ~7x
	}
	if d := time.Since(start); d > limit {
		t.Errorf("search took %v", d)
	}
}

func writeFile(t *testing.T, content string) string {
	path := filepath.Join(t.TempDir(), "tickets.txt")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// QA-02 fix check: drawings with many winning Mega Millions tickets are scored
// by sampling multipliers; the average must still match the exact expectation.
func TestManyWinnerMultiplierSamplingUnbiased(t *testing.T) {
	g := findGame("megamillions")
	var k tierCounts
	mbOnly := g.tierIndex(0, true)
	k[mbOnly] = 40 // well past exactMultiplierWinners
	ev := 0.0
	for _, m := range g.Multipliers {
		ev += m.Factor * m.Prob
	}
	o := newOutcomes(newPayout(g, Options{}, 0, 0).gross(map[tierCounts]float64{k: 1}), Taxes{Filing: "single"})
	near(t, "40 Mega Ball-only winners", o.mean(false), 40*g.Prizes[mbOnly].Amount*ev, 0.05)
}

// QA-19 / QA-15: when the live fetch fails, a cached jackpot may only be used
// if no drawing has happened since it was fetched (the jackpot changes every
// drawing). Future-dated or nonsensical caches are never trusted.
func TestLoadLiveRejectsStaleOrBadCache(t *testing.T) {
	g := findGame("powerball")
	fetchErr := errors.New("powerball.com layout changed: no next drawing")
	calls := 0
	defer func(f func(*Game, time.Time) (Live, error), d time.Duration, n func() time.Time) {
		fetchLiveFn, liveRetryDelay, liveNow = f, d, n
	}(fetchLiveFn, liveRetryDelay, liveNow)
	fetchLiveFn = func(*Game, time.Time) (Live, error) { calls++; return Live{}, fetchErr }
	liveRetryDelay = 0
	// Fixed clock: Thu Dec 31 2026, 18:00 UTC. The latest drawing was Wed Dec 30
	// (settled 06:00 UTC Dec 31); the next is Sat Jan 2.
	now := time.Date(2026, time.December, 31, 18, 0, 0, 0, time.UTC)
	liveNow = func() time.Time { return now }
	latest := date(2026, time.December, 30)
	good := Live{Annuity: 165e6, Cash: 68.4e6, Sales: 11.6e6}
	for _, c := range []struct {
		name    string
		live    Live
		fetched time.Time
		wantOK  bool
		lag     bool // history is a week behind: only the draw schedule can tell
	}{
		{"fetched 70 days ago, before the latest drawing", Live{Annuity: 674e6, Cash: 289.1e6, Sales: 18e6}, now.AddDate(0, 0, -70), false, false},
		{"fetched the day before the latest drawing", good, latest.Add(-12 * time.Hour), false, false},
		{"fetched after the latest drawing, none scheduled since", good, now.Add(-90 * time.Minute), true, false},
		{"fetched just after the latest drawing settled", good, latest.Add(drawSettled + time.Minute), true, false},
		{"fetch time in the future", good, now.Add(48 * time.Hour), false, false},
		{"history lags, but a scheduled drawing happened since", good, now.AddDate(0, 0, -4), false, true},
		{"negative cash value", Live{Annuity: 165e6, Cash: -5e6, Sales: 11.6e6}, now.Add(-10 * time.Minute), false, false},
	} {
		dir := t.TempDir()
		b, _ := json.Marshal(cachedLive{c.live, c.fetched})
		if err := os.WriteFile(filepath.Join(dir, "powerball-live.json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
		calls = 0
		hist := latest
		if c.lag {
			hist = latest.AddDate(0, 0, -7)
		}
		l, err := loadLive(g, hist, dir)
		if c.wantOK && (err != nil || l != c.live) {
			t.Errorf("%s: got %+v, %v; want the cached value", c.name, l, err)
		}
		if !c.wantOK && err == nil {
			t.Errorf("%s: used the cache %+v instead of reporting the failure", c.name, l)
		}
		if calls == 0 {
			t.Errorf("%s: never tried a live fetch", c.name)
		}
	}
}
