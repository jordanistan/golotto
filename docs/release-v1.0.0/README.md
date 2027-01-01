# golotto: release readiness report

> Moved here from the repository root after the v1.0.0 release. Evidence paths below are relative to this folder; test logs are unchanged copies from the rehearsal.

- **Rehearsal date:** 2027-01-01
- **Branch:** `release-rehearsal`
- **Baseline:** `fe8af5e` (master)
- **Fix commits:** `693912b`, `aa5263c`, `5358593`, `560e7f6`
- **Evidence:** `evidence/`

## Recommendation: GO (updated 2027-01-01, after your approval)

Initially **CONDITIONAL GO**. You approved all three conditions and every decision in section 8, and they have been carried out: `go.mod` now says `go 1.26` with `toolchain go1.27.5`, release binaries are built with go1.27.5, CI is added, and the branch is merged into `master`. See section 8.

The original assessment:

The rehearsal branch (`560e7f6`) passes every required check I could run:

- 37/37 tests, including under the race detector
- vet and staticcheck
- a clean-clone build
- end-to-end runs against live data
- a security review with 0 Critical and 0 High findings
- three rounds of independent review, the last a clean **ACCEPT**

It is not a full GO, because release depends on conditions only you can satisfy or approve:

1. **Build release binaries with go1.27.5 or later.** The local go1.27.4 has 4 reachable standard-library CVEs; go1.27.5 has none (verified, `14-govulncheck-go1.27.5.txt`).
2. **Decide the `go.mod` go directive** (Sec-1, Medium). The file says `go 1.22`, which is end-of-life, so old toolchains are still allowed.
3. **Approve merging `release-rehearsal` into `master`.**

The baseline `master` (`fe8af5e`) on its own is **NO-GO**: its data source returns 410 Gone, so it doesn't work on a fresh install.

## 1. Executive summary

golotto is a local Go command-line tool with no dependencies beyond the standard library. It downloads Powerball and Mega Millions winning numbers, tests them for patterns, generates tickets, calculates exact odds and after-tax amounts, and checks saved tickets against results.

**The baseline (`master`, `fe8af5e`) is not releasable.** Its tests all pass and `go vet` is clean, but:

- **The app does not run on a fresh install.** data.ny.gov retired the CSV export endpoint the app uses on 2026-12-22. It now returns `410 Gone`, so the first run exits with an error, and `-check` can never see results after October 2026. This was found by the QA agent and independently re-verified: `evidence/07-data-source-410.txt`.
- **One README example never finishes:** `-game megamillions -budget 20 -target 500 ...`. Mega Millions' per-ticket multiplier convolution blows up combinatorially.
- **Several inputs panic or silently give wrong answers:**
  - `-trials 0` and `-sims 0` panic.
  - A corrupt ticket-file date is ignored, so the tickets are checked against the wrong drawing and can report a false JACKPOT.
  - A malformed cache makes `-check` panic.

On the rehearsal branch, 24 defects are fixed (15 from QA and security, 9 from independent review), and each has a regression test that was confirmed to fail before its fix. All 37 tests pass, including under the race detector. End-to-end runs against live data succeed: 2,045 Powerball drawings, latest Wed Dec 30 2026. No Critical or High security findings were found. With the current local toolchain (go1.27.4), four reachable standard-library CVEs remain; building with go1.27.5 clears them (verified).

## 2. What was tested, inferred, and unknown

| Area | Method | Result | Evidence |
|---|---|---|---|
| Unit and integration tests | `go test -v` | Baseline 19/19 pass. After fixes 37/37 pass. | `01-baseline-tests.txt`, `09-…`, `17-…`, `27-full-tests-final.txt` |
| Race conditions | `go test -race` | Pass, both before and after the fixes | `02-race-tests.txt`, `10-…`, `18-…`, `28-race-final.txt` |
| Static analysis | `go vet`, `staticcheck` | Clean | `12-staticcheck-after-fixes.txt` |
| Coverage | `go test -cover` | 54.6% before, 60.1% after. `main()`, `runCheck`, `loadHistory` and the live fetchers are still 0% | `03-coverage.txt`, `13-coverage-after-fixes.txt` |
| Dependency and vulnerability scan | `govulncheck` | No third-party dependencies. 4 stdlib vulns are reachable with go1.27.4; 0 with go1.27.5 | `11-…`, `14-govulncheck-go1.27.5.txt`, `security/` |
| Clean-environment install | Fresh `git clone`, build, vet and test with go1.22.12 (the go.mod minimum) | Pass, on both the baseline and the final `560e7f6`, with go1.22.12 and go1.27.5 | `04-clean-env-go1.22.txt`, `29-clean-env-final.txt` |
| End-to-end, live data | Fresh empty `-data` dir, real downloads, every README workflow | Pass after the fixes | `e2e/run1-5.txt` |
| Negative and boundary testing | QA agent (black box, about 60 runs) plus new unit tests | 18 defects found; see section 4 | `qa/QA_REPORT.md` |
| Error handling and recovery | Corrupt, empty or HTML cache; 410 and HTML responses from a local test server | Fixed: a bad download no longer replaces a good cache, and there are no panics | `TestDownloadKeepsGoodCacheOnBadBody`, QA report |
| Performance | Timed runs | 10 tickets exact: 4.6 s. 300 tickets exact: 32 s. 2,000 tickets (the new cap): 30–50 s. MM `-target 500`: finishes (hung before) | `e2e/run2-4.txt` |
| Security review | Security agent | 0 Critical, 0 High, 1 Medium, 8 Low, 6 Info | `security/SECURITY_REPORT.md` |
| Independent review of fixes | Reviewer agent | Three rounds: 693912b and aa5263c ACCEPT WITH NOTES; 5358593 ACCEPT WITH NOTES; 560e7f6 ACCEPT. 14 review findings: 10 fixed, 4 deferred (Low/Info). | `review/REVIEW_REPORT.md` |
| Accessibility | Inferred only | Plain-text CLI: no colour-only meaning and no TUI, so it works with screen readers and `NO_COLOR`. One non-ASCII glyph (`∞`). No formal assistive-technology test was run. | n/a |

**Not executed:**

- Windows and macOS builds and runs. File rename semantics on Windows are untested.
- Behaviour under data.ny.gov SODA throttling: unauthenticated requests are rate-limited, and the limit is unknown.
- Long-term soak testing.
- Whether the 2026 tax tables and prize tables match the official sources. These are inferred from code comments, not re-verified against the lotteries or the IRS.
- Whether the powerball.com and megamillions.com scrapers will keep working. They worked on 2027-01-01.

## 3. Defects fixed (expected vs. actual, test, evidence)

Red (failing) runs before the fixes: `05-red-tests-D1-D3.txt`, `08-red-tests-batch2.txt`, `15-…` (QA-19), `19-…` (R1–R4), `21-…` (R10/R11) and `25-…` (R12–R14). In the second file, `TestTicketsForTotalBounded` hung until Go's 10-minute test timeout. Green runs after: `06-…`, `09-…`, `16-…`, `20-…`, `22-…` and `26-…`.

| ID | Sev | Expected | Actual (baseline) | Fix | Regression test |
|---|---|---|---|---|---|
| QA-01 | Critical | Winning numbers download | `410 Gone`: data.ny.gov retired `/api/views/<id>/rows.csv` on 2026-12-22 | Switched to the SODA `/resource/<id>.csv?$limit=50000`. The parser accepts both column and date styles. | `TestParseHistorySODAFormat`, plus the live e2e run |
| QA-02 | High | The README's MM `-target 500` example finishes | Ran for more than 590 s; the goroutine dump pointed to `engine.go:226 convolve` | When a drawing has more than 16 winning MM tickets, average over 64 fixed-seed multiplier assignments | `TestTicketsForTotalBounded`, `TestManyWinnerMultiplierSamplingUnbiased` |
| QA-03 | High | An unreachable `-target` is reported | Hung | The search is capped at 4,096 tickets and prints "Even 4,096 tickets … wouldn't" | `TestTicketsForTotalBounded` |
| QA-04 | High | Large budgets fail fast or finish | $10k took 114 s; $1M never finished | `-max-tickets` (default 2000) with a clear error; bitmask overlap checks | e2e `run2.txt` |
| QA-05 | High | A bad header date is an error | Silently checked the latest drawing instead, with a possible false JACKPOT | `loadTickets` returns an error | `TestLoadTicketsBadHeaderDate` |
| QA-06 | Med | A non-draw day is reported as such | "not posted yet, try later" forever | `Game.isDrawDay` check in `runCheck` | `TestIsDrawDay`, e2e |
| QA-08 | Med | Unreadable ticket lines are flagged | Silently dropped, so a winner could be missed | Skipped line numbers are collected and a warning is printed | `TestLoadTicketsReportsSkippedLines` |
| QA-09 | Med | A long line doesn't abort the check | `bufio.Scanner: token too long` | 1 MiB line buffer | same |
| QA-10 | Med | Bad numbers give an error | `-trials 0`, `-trials -3` and `-sims 0` panicked | `validateFlags` | `TestValidateFlags` |
| QA-11 | Med | `-game megamillions` drops Powerball add-ons | Printed "No Double Play results" on an MM check | Add-ons cleared when the game lacks them | `TestLoadTicketsGameOverrideDropsAddOns` |
| QA-12/13 | Med/Low | Nonsense values rejected | Negative or absurd income, tax, quick-pick, bias and target accepted; NaN and Inf budgets too | `validateFlags`; `askFloat` rejects Inf | `TestValidateFlags` |
| D1 (Sec-3) | Low | Empty history is an error | `-check` panicked on `history[0]` | `parseHistory` returns an error when no rows parse | `TestParseHistoryNoValidRows` |
| D2 (Sec-4/5/9) | Low | A bad download keeps the good cache | An HTML 200 page replaced the cache; unbounded read; predictable `.tmp` file | Validate before rename, `LimitReader` 32 MiB, `CreateTemp` plus deferred remove | `TestDownloadKeepsGoodCacheOnBadBody` |
| D3 (Sec-6) | Low | Counts don't wrap | 70,000 tickets counted as 4,464 | `tierCounts` changed from `uint16` to `uint32` | `TestTierCountsNoOverflow` |
| QA-19 (found 2027-01-01 during the user demo run) | Med | When the live jackpot fetch fails, don't show an out-of-date jackpot | Fell back to a saved jackpot of any age: showed October's $674M when the real jackpot was $165M, with only a one-line warning | Use the saved copy only if no drawing has settled since it was fetched (checked against both the history and the draw schedule) and its values and time stamp are sane; otherwise warn why and use the labelled rough defaults | `TestLoadLiveRejectsStaleOrBadCache` (fixed clock; red in `15-…`, green in `16-…`), `e2e/run6-stale-jackpot.txt` (baseline vs fix) |
| R1 (review) | Med | The same `-seed` gives the same odds | Sampled MM multipliers used one RNG inside a random-order map loop: 8 different answers in 10 identical calls | Seed each outcome from a hash of itself | `TestManyWinnerSamplingDeterministic`, `e2e/run7-determinism.txt` |
| R2 (review) | Low | The error advice works | The bad-date error said "use -date", which can't help | The message now points at the `draw=` line | `TestLoadTicketsBadHeaderDateMessage` |
| R3 (review) | Low | A budget buying exactly the cap is allowed | `-budget 4001` (2,000 tickets) was refused | `ticketsForBudget`: floor before the cap check, no int overflow | `TestTicketsForBudget` |
| R4/R12 (review) | Low-Med | Ticket-looking lines warn; dates and prose don't | The first regex missed "Powerball: …" lines and flagged dates. The second missed dash separators and 3-digit typos. | A regex for 5+ separate 1–3 digit numbers with no words between them | `TestLooksLikeTicket` (11 cases) |
| R7 (review) | Low | The bounded-search test can actually fail | Its `n == 0` check was vacuous, and the race limit equalled go test's timeout | Asserts 100 ≤ n ≤ 4,096; race limit 480 s | `TestTicketsForTotalBounded` |
| R10 (review) | Low-Med | A jackpot fetched before tonight's drawing isn't trusted afterwards | Trusted for 2–3 h after the drawing, and the <1 h shortcut skipped fetching | A drawing counts from 26 h after its date (UTC), before the draw | `TestLoadLiveRejectsPreDrawCacheAfterDrawStarts` |
| R11/R13 (review) | Med-Low | Placeholder jackpot figures are labelled | The $200M/$90M/15M defaults printed as if live, and the one-year view used them silently | Labels naming exactly which figures are placeholders, on the average row, the jackpot block and the one-year view | `TestCurrentJackpotMarksRoughDefaults`, `e2e/run6` |
| R14 (review) | Low | The error names the game | The game name was dropped from the budget error | Restored | `TestTicketsForBudget` |
| Sec-8 | Low | Generated output isn't tracked | `combo-list.txt` was tracked, so every run dirtied the tree and `commit -a` would publish the user's picks | Untracked and gitignored (the local file is kept) | n/a |

**Test adjustment (disclosed):** the race run after the fixes failed only on the new test's 60 s wall-clock limit, because `-race` slows the search about 7x. The limit is now 10x when built with `-race` (`race_on_test.go`). No other test was changed, skipped or weakened.

## 4. Open defects and limitations (not fixed; documented)

| ID | Sev | Limitation |
|---|---|---|
| QA-07 | Med | Drawings from before the current rules are checked with today's prize table and ball ranges (MM before April 2025 was a $2 game with 25 Mega Balls). Use `-check` only for current-rule drawings. |
| QA-14 | Low | An unknown state typed at the interactive prompt exits instead of asking again. |
| QA-16 | Low | Cache errors don't name the file or suggest `-refresh`. CSV numbers out of range are accepted into the history. |
| QA-17 | Low | When a ticket hits the jackpot, the summary doesn't total the other prizes. |
| QA-18 | Low | Puerto Rico and the US Virgin Islands are rejected as states. Sampled mode under-represents rare large prizes. Minor wording ("1 tickets"). The 410 warning printed twice (gone now that the source is fixed). |
| Sec-1 | Med | **Resolved:** `go.mod` now says `go 1.26` / `toolchain go1.27.5` (it said `go 1.22`, which is end-of-life). |
| Sec-2 | Low | The local go1.27.4 has 4 reachable stdlib CVEs, fixed in go1.27.5. Release builds must use go1.27.5 or later. |
| Sec-10 | Info | **Resolved:** CI added, and Dependabot now covers `github-actions`. |
| Sec-11/12 | Info | https→http redirects are not refused; User-Agent is only set for powerball.com. |
| Design | Info | MM odds for drawings where more than 16 of your tickets win are now a 64-sample estimate, not exact. Independent review measured: at 100–200 tickets no drawing reaches 17 winners, so sampling never runs; at 300 tickets it covers 0.05% of the probability, with an effect under 1e-5, so the "Exact odds" label stays truthful to the printed digits. |
| R5 | Low | A byte-order mark before a quoted CSV header, and `Z`-suffixed timestamps, aren't parsed. SODA sends neither today. |
| R6 | Low | A history download cut off at exactly 32 MiB is accepted (the real files are about 130 KB). |
| R8 | Info | `-check` re-downloads the history before the weekday check. |
| R9 | Info | `combo-list.txt` in `.gitignore` also matches copies in subfolders. |
| Seeds | Info | Sampled mode seeds one RNG per CPU worker, so `-seed` output differs between machines with different core counts (present in the baseline). |
| Live fetch | Low | A fresh live fetch isn't checked for sales > 0 or cash ≤ annuity (the cache now is). Present in the baseline. |
| External | Risk | All three data sources are third-party and unversioned: SODA (no app token), the powerball.com HTML scrape, and the megamillions.com JSON. One of them already broke this cycle. |

## 5. Security findings by severity

- **Critical:** 0.
- **High:** 0.
- **Medium:** 1.
  - Sec-1, go directive end-of-life: open, needs a decision.
- **Low:** 8.
  - Fixed: Sec-3, 4, 5, 6, 8 and 9.
  - Sec-7: fixed by `validateFlags` and `-max-tickets`.
  - Sec-2: needs go1.27.5.
- **Info:** 6.
  - Secrets: none found in the tree or in the history of 18 commits. Commit metadata contains the author's personal email address, which is normal for git; see the redacted note in the security report.
  - Authentication and authorization: not applicable. This is a local single-user CLI with no server and no privilege boundary.
  - TLS: there is no `InsecureSkipVerify`, all URLs are https, and timeouts are set.
  - Regular expressions use RE2, which runs in linear time.

Full report: `evidence/security/SECURITY_REPORT.md`.

## 6. Independent review

A separate reviewer agent, which wrote none of the fixes, challenged each fix in its own clone. It:

- compared baseline and fix outputs on identical inputs
- brute-forced the jackpot-cache staleness rule over 400,000 random fetch/now pairs in every time zone (0 mismatches)
- benchmarked the `uint32` change (no regression beyond noise)
- ran 41 probe lines against the ticket-line regex
- confirmed each new test fails on the baseline

| Round | Commit | Verdict | New findings |
|---|---|---|---|
| 1 | `693912b` | ACCEPT WITH NOTES | R1 non-deterministic MM sampling (Med), R2–R4 (Low), R5–R9 (Low/Info) |
| 1b | `aa5263c` (QA-19) | ACCEPT WITH NOTES | R10 pre-draw cache (Low-Med), R11 unlabelled placeholder jackpot (Med-Low) |
| 2 | `5358593` | ACCEPT WITH NOTES | R12 regex regression (Low-Med), R13 label over-claims (Low), R14 (Low) |
| 3 | `560e7f6` | **ACCEPT** | None. Info-level regex edges only; a wrong warning is harmless. |

No agent approved its own fix: every fix was written in the main session and reviewed by the reviewer agent, and the QA and security agents found the original defects. The remaining review nits, which are cosmetic, are in `evidence/review/REVIEW_REPORT.md` (Addendum 3):

- the with-jackpot row says "placeholder jackpot" even when only ticket sales is a placeholder
- one note line is 105 characters wide
- a few regex edge cases

## 7. Files and configuration changed (`git diff --stat fe8af5e 560e7f6`)

15 files, +775 / −46.

- **Code:** `check.go`, `engine.go`, `games.go`, `history.go`, `live.go`, `main.go`, `odds.go`, `picks.go`, and the new `flags.go`.
- **Tests:** `regression_test.go` (at the repo root; originally `rehearsal_test.go`), `race_on_test.go`, `race_off_test.go` (all new).
- **Configuration and docs:** `.gitignore` (adds `combo-list.txt`), `README.md` (data source, `-max-tickets`, timings), and `combo-list.txt` (removed from tracking).
- **New CLI flag:** `-max-tickets` (default 2000).
- **Behaviour change:** budgets that buy more than 2,000 tickets are refused.

## 8. Decisions requiring human approval (all approved 2027-01-01)

| # | Decision | Outcome |
|---|---|---|
| 1 | Merge `release-rehearsal` into `master` | Approved; merged with `--no-ff` |
| 2 | Go version policy | `go.mod` raised to `go 1.26` + `toolchain go1.27.5`; README updated. govulncheck is clean (`30-…`). |
| 3 | Release toolchain | Binaries built with go1.27.5 |
| 4 | `-max-tickets 2000` default | Kept |
| 5 | Approximate MM multipliers for drawings with more than 16 winners | Kept (independent review measured the effect as under 1e-5) |
| 6 | Untrack `combo-list.txt` | Kept |
| 7 | Add CI | `.github/workflows/ci.yml`: vet, race tests, staticcheck v0.8.2, govulncheck v1.11.0, actions pinned by SHA, read-only permissions. Dependabot now also watches `github-actions`. Steps verified locally (`31-…`). |
| 8 | Data-source dependency (SODA app token, fallback) | Not acted on; it needs a data.ny.gov account. Still an open risk. |
| 9 | Push and tag a release | Approved: push `master` and the branch, tag `v1.0.0` (the repo had no tags) |
| 10 | Fallback jackpot behaviour | Kept: labelled placeholders |

## 9. Rollback

- **Nothing reached `master`, so nothing needs rolling back there.** The baseline is untouched at `fe8af5e`, and no deploy or push happened.
- **Discard the rehearsal:** `git switch master && git branch -D release-rehearsal`.
- **If the branch is merged later and needs reverting:** `git revert <merge-commit> -m 1`, or revert the four fix commits newest first (`560e7f6`, `5358593`, `aa5263c`, `693912b`), each by itself.
- **Partial rollback:** each fix is isolated by file.
  - Data source: `games.go` `sodaURL` and `history.go` `parseHistory`/`parseDrawDate`.
  - Multiplier sampling: the `engine.go` gross() branch and its constants.
  - Ticket cap: `main.go` `-max-tickets`.
  - Checker changes: `check.go`.

  Note that reverting the data-source change brings back the 410 failure.
- **Restore tracking of `combo-list.txt`:** `git checkout fe8af5e -- combo-list.txt .gitignore`.
- **Data:** the app's cache lives in `data/`, which is gitignored. Delete it to force a fresh download. The old-format cache files still parse.

## 10. Local demonstration

```
git switch release-rehearsal
go build -o golotto .
./golotto -game powerball -budget 20 -state NY -data /tmp/golotto-demo   # fresh download from the live API
./golotto -check examples/sample-tickets.txt -game megamillions -date 2026-10-20 -data /tmp/golotto-demo
./golotto -game megamillions -budget 20 -target 500 -filing joint -income 120000 -data /tmp/golotto-demo   # used to hang
```

Recorded output is in `evidence/e2e/`. `run5.txt` is a synthetic winning-ticket check against the real 2026-12-30 drawing: 3+PB × 3X Power Play = $300, and Double Play 3+PB = $500.

## 11. Recommended next step

**Approve merging `release-rehearsal` into `master` and decide the go directive.** I recommend raising `go.mod` to `go 1.26` with `toolchain go1.27.5`. Then cut the release build with go1.27.5 or later. I can make the `go.mod` change, open a pull request, and add a minimal CI workflow (vet, race tests, staticcheck, govulncheck) once you say so.
