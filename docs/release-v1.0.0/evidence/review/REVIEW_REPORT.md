# Independent review: golotto commit 693912b (parent fe8af5e)

Reviewer workspace: /tmp/claude-1000/s/008022898862/scratchpad/review/
- `repo/` = clone at 693912b (plus my scratch tests zreview_test.go, zsample_test.go, zdet_test.go, zbench_test.go)
- `base/` = clone at fe8af5e with rehearsal tests copied in (+ stubs_test.go, one-line `Skipped []int` field in check.go)
- `data/` (SODA format, copied from e2e cache), `basedata/` (same rows converted to the old "Draw Date"/MM-DD-YYYY format so the baseline can read them)
- `runs/` = side-by-side app runs, `golotto-fix` and `golotto-base` binaries

Nothing in /home/jordan/Work/golotto was touched.

## Overall

**ACCEPT WITH NOTES.** The commit is a real improvement: every claimed fix works, and on identical inputs its output matches the baseline to the printed digit. I found no blocker. I found one medium-severity defect that the commit adds (non-deterministic Mega Millions results despite a "fixed seed" comment), one low-medium misleading error message, and several low items. List at the end.

## Static checks and tests (fix clone)

```
go vet ./...                       -> clean
staticcheck ./...                  -> clean
go test -count=1 ./...             -> ok  29.4s (all 30 tests PASS; TestTicketsForTotalBounded 25.3s on 4 cores)
```

### Do the new tests fail on the baseline?

I copied rehearsal_test.go and race_*_test.go into `base/`. I added only what the test file needs to compile: `flagValues` plus a `validateFlags` that returns nil, an `isDrawDay` that returns true, and the `TicketFile.Skipped` field, which nothing fills in.

| Test | Baseline result |
|---|---|
| TestParseHistoryNoValidRows | FAIL "no good rows: got 0 draws and no error" |
| TestDownloadKeepsGoodCacheOnBadBody | FAIL "download accepted a non-CSV body", cache overwritten |
| TestTierCountsNoOverflow | FAIL counts wrapped to 4464 (= 70000 mod 65536) |
| TestParseHistorySODAFormat | FAIL "unexpected history format: [draw_date ...]" |
| TestLoadTicketsBadHeaderDate | FAIL "bad draw date accepted" |
| TestLoadTicketsGameOverrideDropsAddOns | FAIL {PowerPlay:true DoublePlay:true} |
| TestLoadTicketsReportsSkippedLines | FAIL "bufio.Scanner: token too long" |
| TestIsDrawDay | FAIL (only against the stub; the function is new) |
| TestValidateFlags | FAIL (only against the stub; the function is new) |
| TestTicketsForTotalBounded | HANG: killed by `timeout 600` after 10 min, no result |
| TestManyWinnerMultiplierSamplingUnbiased | **PASSES on baseline**: it guards the new sampling path rather than reproducing a defect (fine, but it isn't a regression test) |

## Per-fix verdicts

### QA-01 SODA data source + dual-format parseHistory: ACCEPT WITH NOTES
Evidence:
- Old endpoint: `curl .../api/views/d6yy-54nr/rows.csv` returns **410**. New endpoint returns 200, 2,045 Powerball rows (2010-02-03 to 2026-12-30) and 2,570 Mega Millions rows (2002-05-17 to 2026-12-29). `$limit=50000` is far above the need. Without it SODA would cap at 1,000 rows.
- Go's `http.Client` sends `$limit`/`$order` unchanged. A fresh `-data fdata -check` run downloaded both files and found the 2026-12-29 MM and the 2010-02-03 PB drawings.
- Dates: parseDrawDate returns UTC midnight. `time.Parse("2006-01-02")` for the header and `-date`, and `nextDraw` (ET day turned into a UTC-midnight date), produce the same value. The `Equal` match works end to end (the 2026-12-30 check found its drawing).
- Weekdays in the live data: PB is Mon 280 / Wed 883 / Sat 882; MM is Tue 1285 / Fri 1285. No drawings on special dates.
- Format probes (zreview_test.go): CRLF ok. Missing multiplier column ok. Old MM rows (`05/17/2002,...,30,`) ok. A BOM before an unquoted header ok. HTML and SODA JSON error bodies are rejected.

Notes:
- (Low) **The BOM handling is dead code for the format SODA actually sends.** A BOM before a *quoted* header (`﻿"draw_date",...`) makes encoding/csv fail first with `parse error on line 1, column 4: bare " in non-quoted-field`. SODA doesn't send a BOM today, so this is latent. Fix: strip the BOM from the reader before csv (e.g. a bufio.Reader peek) and set `LazyQuotes`.
- (Low) ISO timestamps with a zone (`2026-12-30T00:00:00.000Z`) are rejected: "no readable drawings". SODA's CSV uses floating timestamps, so this is latent too.
- (Info) History starts 2010 (PB) / 2002 (MM). Checking an earlier date prints "there was no Powerball drawing on Wed Jan 5, 2005", which is false (the data just doesn't go back that far). This was already in the baseline.

### D1 parseHistory errors on zero readable rows: ACCEPT
Returns "history file has no readable drawings". The baseline returned an empty slice, and callers index `history[0]`.

### D2 download(): ACCEPT WITH NOTES
The temp file is unique (CreateTemp), the deferred Remove cleans up on every error path, the file is parsed before the rename, and it's chmod 0644. The test confirms the good cache survives an HTML body and no `*.tmp*` file is left behind.

Notes:
- (Low) **A body cut off at exactly 32 MiB is accepted silently.** `io.LimitReader` gives no sign that it truncated. If the cut lands between rows, parseHistory succeeds with fewer rows. Because the data is sorted newest first, only the oldest rows are lost, and the real files are about 130 KB, so this is practically harmless. It is still not "rejected". Fix: copy `maxDownload+1` bytes and fail if `n > maxDownload`.
- (Low) The error text inlines `parseHistory`'s message, which for HTML includes `%v` of the whole first row. A one-line minified HTML page would be dumped into the terminal. Truncate it.
- (Info) Windows: Go's `os.Rename` uses MoveFileEx(REPLACE_EXISTING), so replacing the cache works unless another process has the file open, which is the same as the baseline. Chmod on Windows only toggles read-only. No regression.
- (Info) No test covers the success path (valid body gets renamed, mode 0644).

### D3 tierCounts uint16 -> uint32: ACCEPT
The test shows the baseline wrapped 70,000 to 4,464. No other narrow integer conversions remain (`grep uint16`: none). Exact-mode Powerball timing (zbench_test.go, the same test in both trees, 4 cores, machine noisy):

| tickets | baseline | fix |
|---|---|---|
| 5 | 1.89 / 2.29 / 2.68 s | 2.51 / 2.76 / 2.24 s |
| 100 | 12.6 s | 11.7 s |
| 300 | 23.0 / 36.3 / 50.5 s | 31.1 / 48.6 / 37.8 s |

The two ranges overlap: no measurable regression beyond roughly ±30% run-to-run noise. The README's new "about 30 seconds for 300" is accurate. The old "about 2 seconds" was only true for a handful of tickets.

### QA-02/03 MM multiplier sampling + ticketsForTotal cap 4096: ACCEPT WITH NOTES
Evidence, baseline vs fix, MM, `-seed 42 -jackpot 1e8 -annuity 2e8 -sales 5e6 -state NY`:
- budget 20 / 100 / 500 / 1500 (4 / 20 / 100 / 300 tickets, all exact): **output identical** except the elapsed-time line. Tickets are identical too, so the undeclared picks.go change (maxOverlapMask) is behavior-preserving. Wall time at 1500: base 98.9 s, fix 94.4 s.
- budget 10000 (2000 tickets, sampled, the new cap): fix finishes in 62 s.
- Bias and variance at the exact/sampled boundary (zsample_test.go, exact histogram, reference = exact convolution for ≤16 winners and 20,000 samples per key above that):
  - 100 tickets: max 8 winners per key, 0 keys sampled.
  - 200 tickets: max 15 winners, 0 keys sampled.
  - 300 tickets: max 20 winners, 341 of 2,614 keys sampled, **sampled mass 0.05%**. Across 4 calls, mean 335.5415 to 335.5436 (ref 335.5425), P(≥500) 0.02928 to 0.02929 (ref 0.02928), P(≥$1500) / P(≥$1000) / median identical to the reference.

  So exact mode (≤300 tickets) is, for all practical purposes, still exact: the effect is below the printed precision. The "Exact odds" label is still truthful to the digits shown. Strictly it is no longer exact above 16 winners per key, and the label doesn't say so; the README does.
- A key with more than 16 winners has a minimum payout of 17 × $5 × 2 = $170. So `atLeast(target ≤ $170)` is never affected by sampling; only higher thresholds are.
- The baseline hang was in ticketsForTotal. Its search up to 65,536 tickets took more than 10 minutes in the test. The fix bounds it at 4,096 and prints "Even 4,096 tickets ($20,480) wouldn't win $X+…". That text is truthful but less informative than an answer for targets the old search could reach.

Notes:
- **(Medium, new defect) The sampled path is not deterministic.** `mrng` is seeded 1,2, but it is consumed while ranging over `hist`, a Go map, and Go randomizes map iteration order. Each key gets different draws on every run, so the same tickets and `-seed` give different percentages. The code comment "fixed seed: the same tickets always give the same odds" is false.

  Reproduction (repo/zdet_test.go): 20 keys with 17 to 36 winners, gross() called 10 times on the same hist gives **8 distinct values** of P(≥$400), from 0.5469 to 0.5672. In real runs this affects every sampled-mode run with ≥~300 MM tickets, and ticketsForTotal, where hi/lo decisions near the 0.9 threshold can flip and change the reported ticket count from run to run.

  Fix: iterate the keys in sorted order, or derive a per-key RNG from a hash of the key.
- (Low) 64 samples per key is coarse for thresholds when one key holds most of the probability. It is fine today: the test above shows ≤1e-5 effect at 300 tickets, and sampled mode already carries Monte-Carlo error.
- (Low) The TestTicketsForTotalBounded assertion `n == 0` can never fire: ticketsForTotal returns ≥1 or -1. The "$500 target" half of the test checks nothing. It should assert `n > 0`.

### QA-04 -max-tickets (default 2000) + validateFlags: ACCEPT WITH NOTES
Evidence: every invalid value in the test table is rejected with a clear message (`-target -5`, `-local-tax 1`, `-max-tickets 0`, NaN, Inf, ...). The interactive path works: `-budget 0` with input `100000` gets "$100,000 buys more than 2,000 tickets…", because the check runs after askFloat. Input `inf` and `1e999` are re-prompted, then `2` is accepted. `-budget 10000` MM = exactly 2,000 tickets, accepted.

Notes:
- (Low) **Off-by-a-fraction boundary with a false message.** The check uses `*budget/cost > maxTickets`, but the purchase uses `n = int(*budget/cost)`. `-game powerball -budget 4001` (buys 2,000 tickets) and `-game megamillions -budget 10004` (buys 2,000) are rejected with "$4,001 buys more than 2,000 tickets". That's not true. Use `n > *maxTickets`.
- (Info) `commas()` rounds the budget in that message ($10,000.40 shows as "$10,000").
- (Info) `-budget 1e400` is rejected by the flag package itself (parse error), which is fine.

### QA-05 header draw date error: ACCEPT WITH NOTES
The bad date is now an error instead of silently checking the latest drawing.
- **(Low-Medium) The advice in the error can't be followed.** The message says "fix it or use -date", but loadTickets fails before runCheck applies `-date`.

  Reproduction:
  ```
  printf '# golotto game=powerball draw=2026-13-45 powerplay=false doubleplay=false\n08 11 22 30 58  [10]\n' > bad.txt
  golotto -data data -check bad.txt -date 2026-12-30
  error: bad.txt: drawing date "2026-13-45" in the header isn't a real date; fix it or use -date
  ```
  Fix: pass dateOverride into loadTickets, or defer the header error until after the override. An empty `draw=` now errors too (it used to mean "latest"). That's acceptable.

### QA-06 isDrawDay: ACCEPT WITH NOTES
- Tue for PB: "Powerball doesn't draw on Tuesdays (Dec 29, 2026); check the date". Wed for MM: same message. A future Monday for PB: "aren't posted yet". All correct.
- Historical: a PB Monday before Aug 23, 2021 (e.g. 2020-06-01) passes isDrawDay, because DrawDays is today's schedule. It then falls through to "there was no Powerball drawing on Mon Jun 1, 2020", which is correct. So the function doesn't wrongly reject anything, because the schedule only ever gained days. It does accept days that had no drawing back then, but the message the user gets is still right.
- The data has no off-schedule (special-date) drawings, so the new weekday rejection can't block a real historical drawing.
- (Info) For a future non-draw day, runCheck still forces a `-refresh` download before it reaches the weekday check (the check sits after loadHistory). That's wasted network; move the check before the refresh.

### QA-08/09 skipped-line warnings + 1 MiB scanner buffer: ACCEPT WITH NOTES
- The generated file's own lines ("Hello Beautiful:", "Here are your … numbers for the Mon Jan 2, 2006 drawing:", "Check them after the drawing with: go run . -check …") do **not** match. Checking a generated combo.txt prints no warnings.
- True positives: `PB 03 24 53 57 68 24`, `03,24,53,57,68,24`, `3 24 53 57 68 (24)`, `- 03 …`, `A) 03 …`, tab-separated, a 3-digit number.
- (Low) False positives: `\d+` can split one digit run, so any line starting with five or more digits matches. `2026-10-24`, `12345`, and `# 2026-10-24 bought at 7-11` each produce "looks like a ticket… NOT checked". It's only a warning, but a noisy one.
- (Low) False negatives: hand-typed lines with a prefix longer than 3 characters, such as `Powerball: 03 24 53 57 68 [24]` or `Ticket 1: 03 24 53 57 68 [24]`, are still dropped **silently**. That is exactly the case the warning exists for. Consider matching "five or more 1-2 digit tokens anywhere" (`(?:\b\d{1,2}\b\D+){5,}`) instead of anchoring at the start.
- The scanner now takes 1 MiB lines. Longer lines give a real error instead of silent truncation.

### QA-11 game override drops add-ons: ACCEPT
An unknown `-game` value now errors. PowerPlay/DoublePlay are cleared when the chosen game doesn't offer them (tested).

### combo-list.txt untracked and gitignored: ACCEPT WITH NOTES
`git ls-files` has no combo-list.txt, and `git check-ignore` confirms it's ignored. (Info) The pattern has no leading slash, so it also ignores `examples/combo-list.txt` and any subdirectory copy. `/combo-list.txt` would match the style of `/golotto`.

### TestTicketsForTotalBounded wall-clock limit, 10x under -race: ACCEPT WITH NOTES (weak test)
On the baseline it hangs, and the package-level test timeout is what catches it, not the 60 s assertion. Under `-race` the 600 s limit equals go test's default 10 m timeout, so the assertion is effectively dead there. It is not a weakening of the fix, but it is a weak test: wall-clock, 25 s of runtime in the unit suite, and a vacuous second assertion.

Better: assert the structural bound directly, e.g. a counter of the largest `n` passed to `reaches`, or `maxTotalSearch <= 1<<12`. Also assert `n > 0` for the reachable target. Keep at most a coarse timeout.

### Undeclared change: picks.go maxOverlapMask: ACCEPT
It's equivalent because the white balls on a ticket are distinct, so the popcount of the mask AND equals the overlap count. The early exit at 5 is safe because 5 is the maximum. Tickets are byte-identical between base and fix for the same seed (runs/mm-*).

## Defects found (summary)

| # | Severity | Area | Defect | Repro |
|---|---|---|---|---|
| R1 | Medium | engine.go gross() | Sampled MM path isn't deterministic (the fixed-seed RNG is consumed in random map order), so the same `-seed` gives different odds, and ticketsForTotal can differ run to run | repo/zdet_test.go: 8 distinct P(≥$400) in 10 calls |
| R2 | Low-Med | check.go | Bad header date error says "use -date", but `-date` can't override it | bad.txt + `-date 2026-12-30`, same error |
| R3 | Low | main.go | `-budget 4001` (PB) / `10004` (MM) rejected as "more than 2,000 tickets" though they buy exactly 2,000 | run with `-budget 4001` |
| R4 | Low | check.go looksLikeTicket | False positives on digit runs and dates; silent false negatives on `Powerball: …` / `Ticket 1: …` | zreview_test.go TestZReviewLooksLike |
| R5 | Low | history.go | BOM before a quoted header not handled (csv errors first); `Z`-suffixed timestamps rejected | zreview_test.go TestZReviewParse |
| R6 | Low | history.go download | 32 MiB truncation accepted silently; whole first row dumped into the error text | by inspection |
| R7 | Low | rehearsal_test.go | `n == 0` assertion can never fail; wall-clock bound is dead under -race | by inspection |
| R8 | Info | check.go | Non-draw-day check runs after a forced refresh download | by inspection |
| R10 | Low-Med | live.go (aa5263c) | Pre-draw cached jackpot used for 2-3h after a drawing (before 'settle'), with no fetch at all via the <1h bypass | repo/zlive_test.go TestZLiveFreshAfterDraw |
| R11 | Med-Low | main.go currentJackpot | Fallback $200M/$90M defaults are printed on stdout as if live; only stderr warns | release-evidence/e2e/run6 |
| R9 | Info | .gitignore | `combo-list.txt` also ignores subdirectory copies | `git check-ignore examples/combo-list.txt` |

None of these blocks release except possibly R1, if reproducible `-seed` output is a product promise. R1 and R2 are one-line fixes, and I recommend making them before tagging.

## Addendum: aa5263c (QA-19 stale cached jackpot): ACCEPT WITH NOTES

I re-fetched the clone and checked out aa5263c. `go vet` and `staticcheck` are clean, and `go test -count=1 ./...` passes (62s, with the machine loaded). The red/green evidence in release-evidence/15, 16 and e2e/run6 matches the code. In run6, the Oct 23 $674M cache is now refused and the reason is given.

**Schedule loop (challenge 2).** I brute-forced it in repo/zlive_test.go, TestZLiveBrute. The test asks whether any draw day d satisfies fetched < d+30h <= now, for both games. It ran 400k random fetch/now pairs with Fetched in UTC, -6, -10, -12 and +14 zones (the cache stores local-time stamps). **0 mismatches.** Starting at "fetch's local date minus 1" is enough for every real UTC offset. `!day.Add(drawSettled).After(now)` counts a drawing that settles exactly at `now`, which is correct.

**drawSettled = 30h vs real draw times (challenge 1).**
- PB draws at 10:59 pm ET: date+27:59 UTC in EST and date+26:59 in EDT, so the margin is 2h01m in winter and 3h01m in summer (TestZLiveFreshAfterDraw). MM (11:00 pm ET) is the same.
- That is enough for a normal night. It is not enough when a drawing is delayed; Powerball's Nov 7, 2022 drawing ran about 10h late. It is also not enough when the site is slow to post the next jackpot after a jackpot win. In those cases a pre-draw cache fetched 30h+ after the draw date would be trusted again later.
- (Low.) Consider 36-48h, which only makes the check more conservative.

**Fetch between the drawing and its settle time (challenges 3 and 6).**
- (a) **Low-Medium, residual part of QA-19.** A cache fetched *before* a drawing stays usable for the 2-3h after the drawing until it settles. Because of the <1h bypass, no live fetch is even tried in that window.
  - Repro: fetch at 10:39 pm ET, run again at 11:29 pm ET. You get the pre-draw jackpot without a network call (TestZLiveFreshAfterDraw: "pre-draw cache usable 30m after the draw: true").
  - The tickets being generated are for the *next* drawing, because nextDraw switches after 9 pm. If the jackpot was just won, the analysis uses e.g. $1B instead of about $20M.
  - Fix: in the bypass, treat a drawing whose *start* time (about date+26.5h) lies between Fetched and now as invalidating. Or skip the bypass between 9 pm and settle time.
- (b) Conservative case, fine. A *correct* post-draw cache fetched before settle (e.g. 1h after the drawing, with the history already showing that drawing) is rejected ("post-draw cache … usable=false"). If the live fetch then fails, the user gets the rough defaults instead of the right value.

**Mega Millions path (challenge 4).** It takes the same code path: isDrawDay Tue/Fri, and `latest` comes from MM history. parseMegaMillions already rejects values of zero or below, so caches it writes pass the sanity check. There's no MM-specific defect. TestLoadLiveRejectsStaleOrBadCache only covers Powerball; an MM case (a Tuesday/Friday schedule lag) would be cheap to add. (Info.) fetchPowerball does *not* check Sales > 0 or Cash <= Annuity on a fresh fetch, so a bad live value is used directly, while the same value would later be refused from the cache. This was already in the baseline.

**Rough defaults $200M/$90M (challenge 5): still misleading. Medium-Low, was already in the baseline, and this fix makes that path more common.**
- The only sign is the stderr warning. Stdout prints "Jackpot: $200,000,000 advertised, $90,000,000 cash; about 15,000,000 tickets sold per drawing" and "or $55,482,702 after tax" as if they were live values (run6). Those figures drive "Average take-home, with jackpot", the split model and the long-run season.
- Now that stale caches are refused, users will land on this path more often.
- Suggestion: mark the stdout line "(rough default; live jackpot unavailable)", or stop and ask for `-jackpot/-annuity`.

**Messages (Info).** The refusal names the *first* missed drawing ("before the Oct 24 drawing") even when it is 70 days stale; "N drawings ago" or the latest missed date would be clearer. The warning stacks two causes in one long line; that is readable but long.

**Test quality.** The fixed clock and injected fetch make it deterministic, and it covers the stale, future, impossible and schedule-lag cases. It has no case for a drawing between fetch and settle, and none for MM.

**Verdict QA-19: ACCEPT WITH NOTES.** The reported defect (Oct's $674M cache used on Jan 1) is fixed, and the schedule logic is correct. The remaining issues: (a) a 2-3h post-draw window where a pre-draw cache is used, even without fetching; (b) the 30h settle has no margin for delayed drawings; (c) the rough-default jackpot is still presented as fact on stdout.

## Addendum 2: 5358593 (fixes for R1-R4, R7, R10, R11): overall ACCEPT WITH NOTES

At 5358593 (without my scratch tests), `go vet` and staticcheck are clean and `go test -count=1 ./...` passes in 23.3s. The red evidence in release-evidence/19 shows each new test failing on the old logic.

| Item | Verdict | Evidence / notes |
|---|---|---|
| R1 keySeed per outcome | **ACCEPT** | My repo/zdet_test.go now gives **1 distinct value** of P(≥$400) in 10 calls (it was 8). FNV-1a over the counts is deterministic; a hash collision would only give two outcomes the same sample stream, which is harmless. (Info, was already in the baseline: sampled mode seeds one RNG per worker and runtime.NumCPU sets the worker count, so `-seed` output still differs between machines with different core counts.) |
| R2 message | **ACCEPT** | `error: bad.txt: the header's draw=2026-13-45 isn't a real date (expected draw=2026-10-24); fix that line` |
| R3 ticketsForBudget | **ACCEPT WITH NOTE** | `-game powerball -budget 4001` now buys 2,000 tickets; 4002 is refused. Floor is applied before the int conversion, so 1e300 can't overflow. (Low) The "doesn't buy a $2 ticket" message dropped the game name ("$2 Powerball ticket"). |
| R4 looksLikeTicket | **ACCEPT WITH NOTES (Low-Med regression)** | Now fixed: `Powerball: …`, `Ticket 1: …`, dates, `12345`. **New false negatives, silently dropped, all flagged by the previous regex:** `03-24-53-57-68-24` (dash-separated, because `-` was excluded as a separator), `03 24 53 57 168 [24]` and `03 24 53 57 068 [24]` (a 3-digit typo breaks the run of 1-2 digit numbers). A typo'd number is exactly the case QA-08's warning exists for. New false positive (warning only): prose with five small numbers, e.g. "I bought 5 tickets for 2 draws at 3 stores on 4 days with 1 friend". Suggested fix: allow `-` between numbers when there is no 4-digit run (date-like), and accept `\d{1,3}` numbers so out-of-range typos warn. Add these cases to TestLooksLikeTicket. |
| R7 test | **ACCEPT** | The check is now `100 <= n <= maxTotalSearch`, not vacuous. The race limit is 8×60s = 480s, under go test's 10m default, so the assertion can fire under -race. |
| R10 drawStarts=26h | **ACCEPT** | With my brute-force oracle updated to the new rule (stale if fetched < d+30h and d+26h <= now), repo/zlive_test.go gives **0 mismatches** on 400k cases across zones. TestZLiveFreshAfterDraw: a pre-draw cache 30 min after the drawing is now refused in both EST and EDT, and the <1h bypass no longer skips the fetch. **Summer question:** 26h = 02:00 UTC = 10:00 pm EDT / 9:00 pm EST, so a cache from earlier that evening is refused 59 min (EDT) or 1h59m (EST) before the drawing. That is overly cautious but acceptable. The cost is one re-fetch, and on failure the placeholder, which is now labeled. It also fits salesCutoffHour=21 ET: from 9 pm ET nextDraw points at the *following* drawing, whose jackpot depends on tonight's result, so the pre-draw value is already the wrong jackpot for the tickets being generated. If anything, 25h (9 pm EDT) would line up with the cutoff in both seasons. |
| R11 Rough flag | **ACCEPT WITH NOTE** | Network blocked, no cache: stdout shows "[placeholder jackpot, see below]" on the with-jackpot row and "(ROUGH PLACEHOLDER: the live jackpot couldn't be fetched. Jackpot figures below are not real; …)". User-supplied values are not marked rough (tested). (Low) Partial overrides are mislabelled: with `-jackpot 5e7 -annuity 1e8` and only sales defaulted, the output shows the user's real $100M/$50M and still says "Jackpot figures below are not real". It should name the placeholder fields (here only "tickets sold"). (Info) The long-run season block ("Finish ahead…") also uses the placeholder and isn't labeled. |
| R5, R6, R8, R9 | Deferred | I agree these are acceptable as documented limitations; all are Low/Info. |

New items from this round:
- **R12 (Low-Med):** looksLikeTicket regression. Dash-separated tickets and tickets with a 3-digit typo are silently dropped again.
- **R13 (Low):** the Rough label over-claims when only some values are placeholders.
- **R14 (Low):** the game name is missing from the budget-too-small error.

**Overall: ACCEPT WITH NOTES.** R1, R2, R3, R7 and R10 are fixed correctly, and R11 is fixed except for the partial-override wording (R13). I recommend fixing R12 before release because it partly undoes QA-08; it's a regex tweak plus test cases. Nothing else blocks.

## Addendum 3: 560e7f6 (fixes for R12-R14): overall ACCEPT

At 560e7f6 (without my scratch tests), `go vet` and staticcheck are clean and `go test -count=1 ./...` passes in 21.8s (37 tests).

| Item | Verdict | Evidence / notes |
|---|---|---|
| R12 looksLikeTicket | **ACCEPT** | I ran 41 probe lines (repo/zreview_test.go TestZReviewLooksLike3). **Flagged correctly:** `03-24-53-57-68-24`, `… 168 [24]`, `… 068 [24]`, `Powerball: …`, `Ticket 1: …`, `PB 03 …`, `… PB 24`, `PB24`, comma/dot/tab/`(24)` separators, `03a …`, 4 whites + `[24]`. **Not flagged, as intended:** every line of the app's own generated file, including the header and a `-check` line with a long /tmp path or `picks/2026/12/30/1/x.txt`; `2026-10-24`; `10/24/2026`; `Dec 30, 2026 and Jan 2, 2027`; `$1,000,000`; `$1,000,000 or $50,000`; `Match 5 + Powerball`; `Match 5 + Powerball: $1,000,000; Match 4 + PB: $50,000`; `10:59 pm`; `192.168.1.1`; `1-800-426-4253`; the "I bought 5 tickets…" prose. **Remaining edges (Info, warning-only or contrived):** false positives on `10/24/26 10/28/26 10/31/26` (2-digit-year date lists), `Prizes: $4, $4, $7, $100, $50,000`, and `$2.00 + $1.00 = $3.00 x 5`; false negative on `03 24 53 57 68pb` (only 4 numbers before the letter-joined one). None affects real ticket files. |
| R13 Placeholder names | **ACCEPT** | Network blocked, default run: "ROUGH PLACEHOLDER for the advertised jackpot, cash value, ticket sales", plus the new one-year line "(includes the placeholder …)". `-jackpot 5e7 -annuity 1e8` names only "ticket sales". `-sales 9e6` names only "advertised jackpot, cash value". All three overrides give no label. (Nit) The with-jackpot row still says "[placeholder jackpot, see below]" even when only ticket sales is a placeholder; "[placeholder figures, see below]" would be exact. (Nit) The first note line is about 105 characters wide. |
| R14 game name | **ACCEPT** | `-game megamillions -budget 3` gives `error: $3.00 doesn't buy a $5 Mega Millions ticket`. |

**Overall: ACCEPT.** Every finding from rounds 1-3 is fixed or deliberately deferred (R5, R6, R8, R9 documented), and nothing new blocks release. The only open items are the Info/nit ones above.
