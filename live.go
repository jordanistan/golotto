package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Live is the current jackpot plus an estimate of how many tickets a drawing sells.
type Live struct {
	Annuity float64 // advertised jackpot
	Cash    float64 // lump-sum cash value
	// Sales is estimated from the number of low-tier winners in the latest
	// drawing: winners / P(tier) ≈ tickets sold.
	Sales float64
	// Rough is set when Annuity/Cash/Sales are placeholder defaults, not real data.
	Rough       bool   `json:"-"`
	Placeholder string `json:"-"` // which figures are placeholders, e.g. "ticket sales"
}

var httpClient = &http.Client{Timeout: 30 * time.Second}

// fetchLiveFn and liveRetryDelay are variables so tests can run offline.
var (
	fetchLiveFn    = fetchLive
	liveRetryDelay = time.Second
	liveNow        = time.Now
)

// cachedLive is the last successful fetch, kept for when the lottery site is down.
type cachedLive struct {
	Live
	Fetched time.Time
}

// loadLive fetches live data (retrying, since powerball.com intermittently serves
// a page without the numbers) and falls back to the last good copy on disk, but
// only if that copy is still current: see cacheUsable.
func loadLive(g *Game, latest time.Time, dataDir string) (Live, error) {
	path := filepath.Join(dataDir, g.Slug+"-live.json")
	now := liveNow()
	var cached cachedLive
	haveCache := false
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &cached) == nil {
		haveCache = true
		if cacheUsable(g, cached, latest, now) == nil && now.Sub(cached.Fetched) < time.Hour {
			return cached.Live, nil
		}
	}
	var l Live
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * liveRetryDelay)
		}
		if l, err = fetchLiveFn(g, latest); err == nil {
			if b, err := json.Marshal(cachedLive{l, liveNow()}); err == nil {
				_ = os.MkdirAll(dataDir, 0o755)
				_ = os.WriteFile(path, b, 0o644)
			}
			return l, nil
		}
	}
	if haveCache {
		if why := cacheUsable(g, cached, latest, now); why != nil {
			return Live{}, fmt.Errorf("%v; the saved copy wasn't used because %v", err, why)
		}
		fmt.Fprintf(os.Stderr, "warning: %v; using jackpot data from %s (no drawing since)\n", err, cached.Fetched.Format("Jan 2 15:04"))
		return cached.Live, nil
	}
	return l, err
}

// Times after a drawing's date (midnight UTC). Drawings are at ~11 pm Eastern
// (03:59 or 04:59 UTC the next day). drawStarts is safely before that: from then
// on a jackpot fetched earlier may be out of date. drawSettled is when the
// roll-over can be assumed to show.
const (
	drawStarts  = 26 * time.Hour
	drawSettled = 30 * time.Hour
)

// cacheUsable says why a saved jackpot can't stand in for a live one, or nil.
// The jackpot changes with every drawing, so a copy fetched before the most
// recent drawing settled is out of date.
func cacheUsable(g *Game, c cachedLive, latest, now time.Time) error {
	switch {
	case c.Annuity <= 0 || c.Cash <= 0 || c.Sales <= 0 || c.Cash > c.Annuity:
		return fmt.Errorf("it holds impossible values")
	case c.Fetched.After(now.Add(5 * time.Minute)):
		return fmt.Errorf("its time stamp (%s) is in the future", c.Fetched.Format("Jan 2 2006 15:04"))
	case c.Fetched.Before(latest.Add(drawSettled)):
		return fmt.Errorf("it is from %s, before the %s drawing", c.Fetched.Format("Jan 2 2006"), latest.Format("Jan 2"))
	}
	// The winning-number history can lag a day, so also check the schedule.
	day := time.Date(c.Fetched.Year(), c.Fetched.Month(), c.Fetched.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1)
	for ; !day.Add(drawStarts).After(now); day = day.AddDate(0, 0, 1) {
		if g.isDrawDay(day) && day.Add(drawSettled).After(c.Fetched) {
			return fmt.Errorf("it is from %s, before the %s drawing", c.Fetched.Format("Jan 2 2006"), day.Format("Jan 2"))
		}
	}
	return nil
}

func fetchLive(g *Game, latest time.Time) (Live, error) {
	switch g.Slug {
	case "powerball":
		return fetchPowerball(g, latest)
	case "megamillions":
		return fetchMegaMillions(g)
	}
	return Live{}, fmt.Errorf("no live data source for %s", g.Name)
}

func get(url string) (string, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "golotto (+https://github.com/jordanistan/golotto)")
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", url, resp.Status)
	}
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

var (
	jackpotNumber = regexp.MustCompile(`game-jackpot-number[^>]*>\s*([^<]+?)\s*<`)
	money         = regexp.MustCompile(`\$\s*([\d.,]+)\s*(Million|Billion)?`)
	tags          = regexp.MustCompile(`<[^>]+>`)
	spaces        = regexp.MustCompile(`\s+`)
	// One prize row on powerball.com's results page:
	// winners $prize power-play-winners $power-play-prize
	winnerRow = regexp.MustCompile(`([\d,]+) \$[\d,]+ ([\d,]+) \$[\d,]+`)
)

func parseMoney(s string) (float64, error) {
	m := money.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("no dollar amount in %q", s)
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64)
	switch m[2] {
	case "Million":
		v *= 1e6
	case "Billion":
		v *= 1e9
	}
	return v, err
}

func atoiCommas(s string) float64 {
	v, _ := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
	return v
}

// parsePowerballHome reads the "Next Drawing" card: estimated jackpot then cash value.
func parsePowerballHome(page string) (annuity, cash float64, err error) {
	i := strings.Index(page, `id="next-drawing"`)
	if i < 0 {
		return 0, 0, fmt.Errorf("powerball.com layout changed: no next drawing")
	}
	m := jackpotNumber.FindAllStringSubmatch(page[i:], 2)
	if len(m) < 2 {
		return 0, 0, fmt.Errorf("powerball.com layout changed: no jackpot")
	}
	if annuity, err = parseMoney(m[0][1]); err != nil {
		return
	}
	cash, err = parseMoney(m[1][1])
	return
}

// parsePowerballWinners returns the winner counts (base + Power Play) of the two
// lowest prize tiers: Match 1 + Powerball and Powerball only.
func parsePowerballWinners(page string) (match1PB, pbOnly float64, err error) {
	text := spaces.ReplaceAllString(tags.ReplaceAllString(page, " "), " ")
	i := strings.Index(text, "Power Play Prize")
	if i < 0 {
		return 0, 0, fmt.Errorf("powerball.com layout changed: no prize table")
	}
	rows := winnerRow.FindAllStringSubmatch(text[i:], -1)
	if len(rows) < 2 {
		return 0, 0, fmt.Errorf("powerball.com layout changed: prize table too short")
	}
	a, b := rows[len(rows)-2], rows[len(rows)-1]
	return atoiCommas(a[1]) + atoiCommas(a[2]), atoiCommas(b[1]) + atoiCommas(b[2]), nil
}

// salesFrom estimates tickets sold from the winner counts of the two lowest tiers.
func salesFrom(g *Game, w1, w0 float64) float64 {
	p := tierProb(g, 1, true) + tierProb(g, 0, true)
	return (w1 + w0) / p
}

func fetchPowerball(g *Game, latest time.Time) (Live, error) {
	var l Live
	home, err := get("https://www.powerball.com/")
	if err != nil {
		return l, err
	}
	if l.Annuity, l.Cash, err = parsePowerballHome(home); err != nil {
		return l, err
	}
	res, err := get("https://www.powerball.com/draw-result?gc=powerball&date=" + latest.Format("2006-01-02"))
	if err != nil {
		return l, err
	}
	w1, w0, err := parsePowerballWinners(res)
	if err != nil {
		return l, err
	}
	l.Sales = salesFrom(g, w1, w0)
	return l, nil
}

type mmLatest struct {
	Jackpot struct {
		NextPrizePool float64
		NextCashValue float64
	}
	PrizeTiers []struct {
		Tier    int
		Winners float64
	}
}

func parseMegaMillions(g *Game, body string) (Live, error) {
	var outer struct{ D string }
	var d mmLatest
	if err := json.Unmarshal([]byte(body), &outer); err != nil {
		return Live{}, fmt.Errorf("megamillions.com: %w", err)
	}
	if err := json.Unmarshal([]byte(outer.D), &d); err != nil {
		return Live{}, fmt.Errorf("megamillions.com: %w", err)
	}
	// Tier numbers follow the prize chart order: 7 = 1 + Mega Ball, 8 = Mega Ball only.
	var w1, w0 float64
	for _, t := range d.PrizeTiers {
		switch t.Tier {
		case 7:
			w1 += t.Winners
		case 8:
			w0 += t.Winners
		}
	}
	l := Live{Annuity: d.Jackpot.NextPrizePool, Cash: d.Jackpot.NextCashValue, Sales: salesFrom(g, w1, w0)}
	if l.Annuity <= 0 || l.Cash <= 0 || l.Sales <= 0 {
		return l, fmt.Errorf("megamillions.com returned incomplete data")
	}
	return l, nil
}

func fetchMegaMillions(g *Game) (Live, error) {
	req, err := http.NewRequest("POST", "https://www.megamillions.com/cmspages/utilservice.asmx/GetLatestDrawData", strings.NewReader("{}"))
	if err != nil {
		return Live{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return Live{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Live{}, fmt.Errorf("megamillions.com: %s", resp.Status)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return Live{}, err
	}
	return parseMegaMillions(g, string(b))
}
