package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Draw is one historical drawing.
type Draw struct {
	Date    time.Time
	White   [picksPerTicket]int // sorted ascending
	Special int
	// Multiplier is the Power Play drawn (Powerball only; 0 if not published).
	Multiplier int
	// DoublePlay is the Double Play drawing, when there was one.
	DoublePlay *Ticket
}

const cacheMaxAge = 12 * time.Hour

// loadHistory returns every drawing for g, newest first, downloading a fresh
// copy from data.ny.gov when the local cache is missing or stale.
func loadHistory(g *Game, dataDir string, refresh bool) ([]Draw, error) {
	path := filepath.Join(dataDir, g.Slug+".csv")
	info, err := os.Stat(path)
	if refresh || err != nil || time.Since(info.ModTime()) > cacheMaxAge {
		if err := download(g.DataURL, path); err != nil {
			if info == nil {
				return nil, err
			}
			fmt.Fprintf(os.Stderr, "warning: %v; using cached data from %s\n", err, info.ModTime().Format("2006-01-02"))
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseHistory(f)
}

func download(url, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("downloading winning numbers: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("downloading winning numbers: %s", resp.Status)
	}
	tmp := path + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, resp.Body); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// parseHistory reads the data.ny.gov CSV format. Powerball puts all six numbers
// in "Winning Numbers"; Mega Millions has a separate "Mega Ball" column.
func parseHistory(r io.Reader) ([]Draw, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1 // tolerate rows with missing trailing columns
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("history file is empty")
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[strings.TrimSpace(h)] = i
	}
	dateCol, ok1 := col["Draw Date"]
	numCol, ok2 := col["Winning Numbers"]
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("unexpected history format: %v", rows[0])
	}
	specialCol, hasSpecial := col["Mega Ball"]
	multCol, hasMult := col["Multiplier"]
	dpCol, hasDP := col["double_play_winning_numbers"]

	var draws []Draw
	for _, row := range rows[1:] {
		if dateCol >= len(row) || numCol >= len(row) || (hasSpecial && specialCol >= len(row)) {
			continue
		}
		d, err := time.Parse("01/02/2006", row[dateCol])
		if err != nil {
			continue
		}
		fields := strings.Fields(row[numCol])
		if hasSpecial {
			fields = append(fields, row[specialCol])
		}
		if len(fields) != picksPerTicket+1 {
			continue
		}
		t, ok := parseNumbers(fields)
		if !ok {
			continue
		}
		draw := Draw{Date: d, White: t.White, Special: t.Special}
		if hasMult && multCol < len(row) {
			draw.Multiplier, _ = strconv.Atoi(strings.TrimSpace(row[multCol]))
		}
		if hasDP && dpCol < len(row) {
			if dp, ok := parseNumbers(strings.Fields(row[dpCol])); ok {
				draw.DoublePlay = &dp
			}
		}
		draws = append(draws, draw)
	}
	sort.Slice(draws, func(i, j int) bool { return draws[i].Date.After(draws[j].Date) })
	return draws, nil
}

// parseNumbers reads five white numbers followed by the special ball.
func parseNumbers(fields []string) (Ticket, bool) {
	var t Ticket
	if len(fields) != picksPerTicket+1 {
		return t, false
	}
	for i, f := range fields {
		n, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil {
			return t, false
		}
		if i < picksPerTicket {
			t.White[i] = n
		} else {
			t.Special = n
		}
	}
	sort.Ints(t.White[:])
	return t, true
}
