# golotto QA report (release rehearsal)

- Build under test: HEAD fe8af5e on `release-rehearsal`, built from a clean tree at the start of the session. Someone else later edited `engine.go` and `history.go` in the working tree (uint32 tier counts, a download that validates before replacing the cache). Those edits were NOT in the binary tested.
- Binary: /tmp/claude-1000/s/008022898862/scratchpad/qa/golotto. Work dir: /tmp/claude-1000/s/008022898862/scratchpad/qa. Date on the test machine: 2027-01-01.
- All commands run from the qa dir. `D=-data ./data` is a copy of the repo's cached data/ (latest draws: PB 2026-10-21, MM 2026-10-20). `O=-jackpot 68e6 -annuity 165e6 -sales 18e6` where live values weren't needed.

## Defects

### QA-01 CRITICAL: data.ny.gov download returns 410 Gone, so the first run fails
- Repro: `printf '1\n20\nNY\n' | ./golotto -data ./fresh-empty-dir -out ./o.txt -seed 1`
- Expected: the history downloads and the run finishes.
- Actual: `error: downloading winning numbers: 410 Gone`, exit 1. Both DataURLs (games.go:124, games.go:149) return 410 with `{"code":"feature_deprecated", ... "sunsetAt":1797897600}` plus `Sunset: Tue, 22 Dec 2026` headers. The Socrata `/api/views/<id>/rows.csv` export was retired.
- Impact: a new user can't run the app at all. An existing user gets results from frozen data (the latest draw stays Oct 21, 2026). With a fresh-mtime cache there's no warning at all.
- `-check` can never find results for a new drawing. It says `Results for the Powerball Sat Jan 2 drawing aren't posted yet (latest is Wed Oct 21) ... Try again later.`, which is misleading forever (see QA-06).
- The live sales estimate is also taken from the stale `history[0].Date` (live.go fetchPowerball), so it reports the Oct 21 winners table.

### QA-02 HIGH: a documented README example doesn't finish (MM `-target 500`)
- Repro: `timeout 120 ./golotto $D -out ./o.txt -seed 2 -game megamillions -budget 20 -target 500 -filing joint -income 120000`
- Expected: it finishes in seconds, like the Powerball examples.
- Actual: killed by the 120 s timeout after printing the jackpot section. Without the 120 s limit it still hadn't finished after 590 s (rc=124).
- Cause: `ticketsForTotal` (odds.go ~L110) regenerates tickets and re-samples at n = 1, 2, 4, ... up to 65,536. `generateTickets` is O(n²) because of `maxOverlap`, so each doubling gets much slower. It also runs the MM multiplier convolution.

### QA-03 HIGH: an unreachable `-target` hangs the app
- Repro: `timeout 150 ./golotto $D $O -game powerball -budget 4 -trials 200 -target 1e12 -out ./o.txt`
- Expected: it quickly says the target is out of reach (ticketsNeeded already returns Inf).
- Actual: rc=124 after 150 s, stuck inside ticketsForTotal. The search only gives up after generating 65,536-ticket sets. Same root cause as QA-02.

### QA-04 HIGH: huge budgets hang or exhaust resources with no upfront check
- Repro: `./golotto $D $O -game powerball -state TX -trials 200 -budget 1e6` (and 1e12), run with `timeout 120` and `ulimit -v 8000000`
- Results: 600 gives 300 tickets, exact check, 39 s. 1000 gives 500 tickets, sampled, 20 s. 10000 gives 5000 tickets, 114 s. 1e6 and 1e12 are killed at 120 s (rc=124) while still stuck at `Starting Calculation..` with no tickets printed.
- Expected: a cap or warning (e.g. "at most N tickets"), or a fast path.
- Cause: `generateTickets` is O(n²). At 1e12 the app tries to build 5e11 tickets.

### QA-05 HIGH: an invalid draw date in the ticket header is silently replaced by the latest drawing
- Repro: a file with `# golotto game=powerball draw=2026-13-45 ...` and `01 21 44 50 57  [05]`, then `./golotto $D -check t/baddate.txt`
- Expected: `invalid draw date 2026-13-45` (the `-date` flag already validates dates this way).
- Actual: `No drawing date in t/baddate.txt; checking the latest drawing.` followed by `*** JACKPOT! ***`, checked against a different drawing than the one on the ticket. The header parse error is dropped at check.go:62 (`tf.Draw, _ = time.Parse(...)`).

### QA-06 MEDIUM: a date with no drawing, if after the latest cached draw, is reported as "not posted yet"
- Repro 1: `./golotto $D -check t/future.txt` (draw=2027-06-01, a Tuesday, which isn't a Powerball day)
- Repro 2 (README sample, no -date): `./golotto $D -check sample-tickets.txt -game megamillions`
- Actual: `Results for the Mega Millions Wed Oct 21 drawing aren't posted yet ... Try again later.` Mega Millions never draws on a Wednesday, and Oct 21 is in the past.
- Expected: `there was no Mega Millions drawing on Wed Oct 21, 2026`, which is what you get for dates before the latest draw. check.go runCheck should check `g.DrawDays` before choosing the "not posted yet" branch.

### QA-07 MEDIUM: drawings under older rules are checked with today's rules, prices and prize tables
- Repro A: `printf '11 28 35 37 69 [25]\n' > t/mm-old.txt; ./golotto $D -check t/mm-old.txt -game megamillions -date 2025-04-04`
  - Actual: `error: ticket 11 28 35 37 69  [25] isn't valid for Mega Millions (Mega Ball is 1-24)`. That is the actual winning combination of that drawing (MB 1-25 until Apr 2025).
- Repro B: `./golotto $D -check t/mm-old2.txt -game megamillions -date 2025-03-28`
  - Actual: 4+MB `$20,000-$100,000`, 0+MB `$10-$50`, `Spent $10` for 2 tickets.
  - Under the old $2 game that's $10,000 (Megaplier optional), $2, and $4.
- Repro C: draw=2012-01-04 for Powerball is accepted and priced at today's $2 with the 69/26 matrix.
- Expected: refuse dates before `RulesSince`/`SpecialRulesSince` (or support the old tables).

### QA-08 MEDIUM: ticket lines that don't parse are silently dropped
- Repro: `./golotto $D -check t/formats.txt` (7 ticket-like lines)
- Actual: 3 tickets are checked and there's no warning. These are dropped without notice: `01 21 44 50 57 05` (no brackets), `01 21 44 50 57 [05 ]`, `01,21,44,50,57,[05]`, `001 21 44 50 57 [05]`.
- A user who typed their tickets could miss a winner. check.go ticketLine regex: non-matching lines are ignored (L67).
- Related: trailing junk is accepted (`01 21 44 50 57 [05] 99`).

### QA-09 MEDIUM: one line over 64 KB aborts the whole check with a cryptic error
- Repro: `./golotto $D -check t/longline.txt` (valid tickets around one 100,000-char line)
- Actual: `error: bufio.Scanner: token too long`. The file isn't named and the valid tickets aren't checked (check.go L55, default Scanner buffer).

### QA-10 MEDIUM: invalid long-run parameters crash the app with a Go panic
- `./golotto $D $O -game powerball -budget 4 -trials 0` gives `panic: runtime error: index out of range [0] with length 0` in main.playSeason (odds.go, `totals[trials/10]`), rc=2.
- `-trials -3` gives `panic: runtime error: makeslice: len out of range`, rc=2.
- `-sims 0 -exact-max 0` prints "from 0 sampled drawings", then all odds `<0.0001%`, then `panic: runtime error: index out of range [-1]` in Outcomes.median (the histogram is empty, total=0, giving NaN).
- Expected: validate these flags (>=1) with an `error:` message.

### QA-11 MEDIUM: Mega Millions check shows Powerball add-on text
- Repro (README example): `./golotto $D -check sample-tickets.txt -game megamillions -date 2026-10-20`
- Actual: `No Double Play results were published for this drawing.` on a Mega Millions check. The sample file's header has powerplay=true and doubleplay=true, and `-game` overrides the game without clearing Powerball-only options (check.go loadTickets L78-80, runCheck L154).
- The documented example output is therefore wrong.
- Related: if a file has several `# golotto` headers, the last one wins, and Powerball tickets get checked as Mega Millions (t/dup-header.txt).

### QA-12 MEDIUM: nonsensical tax and model inputs are accepted and give misleading numbers
- `-local-tax -1` isn't shown in the Taxes line (it only prints when >0) but raises take-home: average no-jackpot goes from $0.52 to $1.16.
- `-local-tax 2` gives `local 200.000%` and negative take-home (`$-0.76`, `Total take-home, typical: $-60`).
- `-income -50000` prints `on top of $-50,000 income`.
- `-quickpick 5` (share > 1) gives a negative lambda, so the birthday ticket keeps `100.0%` of the jackpot. `-quickpick -1` and `-birthday-bias -2` give similar nonsense (51.8% share).
- `-target 0` / `-target -100`: `Win a $-100+ prize at least once: 100.0%`.
- Expected: reject these with an error (tax rates 0-1, income >= 0, quickpick 0-1, bias > 0, target > 0).

### QA-13 LOW: negative or zero numeric overrides are silently replaced or re-prompted
- `-budget 0` / `-budget -5` / `-budget -Inf` passed as flags drop into the interactive prompt; with no stdin you get `error: no input`. Expected: `-budget must be > 0`.
- `-budget NaN` / `Inf` gives `$NaN doesn't buy a $2 Powerball ticket` / `$+Inf doesn't buy ...`. That's safe but the message is wrong. Interactively, `inf` is accepted by askFloat and fails the same way.
- `-draws -5` silently becomes one year. `-jackpot -1` / `-sales -5` silently fall back to live values.

### QA-14 LOW: interactive prompts re-ask with no explanation, and a bad state exits instead of re-asking
- Repro: `printf '3\nfoo\n\n1\nabc\n0\n-1\n$4\nny\n' | ./golotto ...` re-prints the menu and budget prompt with no "please enter ..." message.
- `printf '1\n4\nXX\n' | ./golotto ...` gives `error: unknown state "XX"` and exits, losing the earlier answers.

### QA-15 LOW: cached live-jackpot JSON is trusted without validation
- `{"Annuity":0,"Cash":-5000000,"Sales":0,"Fetched":<now>}` gives `Jackpot: $0 advertised, $-5,000,000 cash; about 0 tickets sold` and `or $-5,000,000 after tax.`
- A `Fetched` time in the future (clock skew) is treated as fresh forever (live.go L38: `time.Since` < 1h is true for negative durations).
- Garbage or wrong-type JSON is handled correctly: it re-fetches and overwrites.

### QA-16 LOW: corrupted history cache gives errors without a path or recovery hint, and values aren't validated
- No panics in any case.
- Empty file and header-only file: `error: history file is empty`. Random bytes: `parse error on line 3, column 28: bare " in non-quoted-field`. HTML: `unexpected history format: [<html>...]`. The 410 JSON body saved as CSV: `parse error ... bare "`.
- None of these name the file or suggest `-refresh`, and a poisoned fresh cache is used for 12 h.
- Out-of-range rows are accepted: `Latest draw Wed Oct 21 2026: 01 21 44 50 99  [85]`.
- With a 1-row history, four of the six pattern tests are silently skipped but the app still says "Everything looks exactly like a fair, random machine".

### QA-17 LOW: jackpot check hides every other prize total
- Repro: `./golotto $D -check t/pb-exact.txt`
- When any ticket hits the jackpot, the summary prints only "You hit the jackpot". The other wins ($2,000,000 Match 5 PP, $10,000,000 DP, $500,000 DP, $200,000) are never totalled or shown after tax.

### QA-18 LOW: miscellaneous
- `-check` doesn't apply the CA rule: `-state CA` with a doubleplay=true file is accepted, but the generator rejects CA+DP.
- `-check <directory>` says "doesn't say which game it's for" instead of reporting the read error.
- A `game=powerbal` typo gets the same misleading "doesn't say which game" message. An empty file says "doesn't say which game" rather than "empty".
- Puerto Rico and the US Virgin Islands (they sell Powerball) are rejected as `unknown state "PR"`.
- Sampled mode percentages are shown with false precision. With `-trials 200`: "Finish ahead ... 0.5000% (about 1 in 200)". `-exact-max 0` sampled EV is $0.41 vs exact $0.52 for the same 2 tickets (high-tier prizes are rarely sampled).
- Wording: "1 tickets", "1 drawings".
- README says the exact check takes "about 2 seconds". Observed 8.2 s for 10 tickets and 31 s for 300 tickets on this machine.
- `-check` prints the 410 warning twice (loadHistory, then a forced refresh).

## Passed
- `-h` lists every flag, with defaults.
- README menu workflow `printf '1\n20\nNY\n'` works with a cache: 10 tickets, odds match the README table (39.6%, 1 in 1,025, $2.23). The ticket file is saved with header `game=powerball draw=2027-01-02`.
- README flag examples 1 and 2 (PB NY; PB -powerplay -doubleplay: 5 tickets at $4, Double Play note shown) work.
- EOF handling: EOF at the game, budget or state prompt exits with `error: no input` (rc=1), no hang. A final line without a newline is accepted. Blank state skips state tax.
- Validation that works: unknown game (`keno`), case-insensitive game (`PowerBall`, `mega millions`), unknown strategy, unknown state `XX`, lowercase `ny`, no-lottery state `AL`, filing `married` rejected, `JOINT` accepted, MM with -powerplay/-doubleplay rejected, CA with Power Play/Double Play rejected, budget 1 and 1.99 rejected cleanly.
- `-trials 1`, `-draws 1`, `-exact-max 0` (sampling path) all work. Budget 600 (300 tickets, exact, 39 s) and 1000 (500 tickets, sampled, 20 s) complete.
- Strategies random, hot and cold produce valid tickets.
- `-out` to a missing dir gives a warning and the run continues. `-out ""` skips saving.
- Checker correctness (PB 2026-10-19 PP 4X; 2026-10-21 PP 2X; 2026-03-23 PP 10X):
  - Jackpot detected. Match 5 with PP = $2,000,000; without PP = $1,000,000.
  - 4+PB x4 = $200,000 and x10 = $500,000. 3+PB x10 = $1,000. 3 white x2 = $14. PB-only x2 = $8.
  - Double Play 5+PB $10M, 5 white $500k, 4+PB $50k. Sample file total $150,022 and "Spent $20" are correct.
  - MM 2026-10-20: jackpot, Match 5 $2M-$10M, 4+MB $20k-$100k, MB-only $10-$50 ranges are correct.
- Checker rejects: duplicates (adjacent and non-adjacent, since numbers are sorted first), white 70 / 0, PB 27 / 0, missing file, empty file, header-less file without -game, `-date 10/21/2026`, a past date with no drawing ("there was no Powerball drawing on Tue Oct 20, 2026").
- Checker accepts: CRLF line endings (header flags parsed correctly), header-less file with `-game`, `1)`-prefixed lines.
- Corrupted caches (empty, garbage, header-only, header with no valid rows, HTML, quoted junk): a clean `error:` and no panic. Garbage or wrong-type live JSON: re-fetched.
- Stale cache plus 410: warning, then falls back to cache.
- `go vet` clean. `go test ./...` passes (on the working tree as it was when run).
