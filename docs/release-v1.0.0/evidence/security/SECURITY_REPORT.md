# golotto: Security Review (release rehearsal)

- Repo: /home/jordan/Work/golotto, branch `release-rehearsal`, HEAD fe8af5e
- Date: 2027-01-01
- Reviewer role: Security Engineer (report only, nothing fixed)
- Repo state: not modified. All probes ran in a `git archive HEAD` copy at `sec/work/`.

## Threat model

golotto is a local, single-user CLI. It uses only the standard library and runs no server, so it has no listener, accounts, sessions or privilege boundary. **Authentication and authorization do not apply**: there is no remote principal to identify and no resource to protect between users.

The untrusted inputs are:

- HTTPS responses from data.ny.gov (CSV), powerball.com (HTML) and megamillions.com (JSON)
- the local cache files in `-data`
- ticket files given to `-check`
- CLI flags and stdin

Under this model, "exploitation" means one of two things: a compromised or MITM'd upstream (hard because of TLS), or a user handing the program a bad file. The worst realistic result is a crash, a hang or memory exhaustion of the user's own process, or wrong numbers on screen. No code execution path exists.

## Summary

| # | Severity | Finding | Status |
|---|---|---|---|
| 1 | Medium | go.mod `go 1.22` allows builds on an EOL toolchain: 49 reachable stdlib vulns (net/http, crypto/tls, crypto/x509) | Verified (simulated scan) |
| 2 | Low | Local toolchain go1.27.4: 4 reachable stdlib vulns, fixed in go1.27.5 | Verified (govulncheck) |
| 3 | Low | `-check` panics with index out of range when the cached history parses to zero draws | Verified (end-to-end) |
| 4 | Low | `download()` replaces a good cache with any HTTP 200 body, and leaves a `.tmp` behind on failure | Verified (httptest) |
| 5 | Low | Unbounded reads of remote bodies (`io.ReadAll`, `io.Copy`), with transparent gzip | Verified by code reading; impact inferred |
| 6 | Low | `tierCounts` is uint16 and wraps above 65,535 tickets in one tier, giving wrong odds | Verified (unit probe) |
| 7 | Low | `int(budget/cost)` overflows for huge `-budget`; big but finite values exhaust memory | Verified (overflow); OOM inferred |
| 8 | Low | Default output `combo-list.txt` is a tracked file, so normal use dirties git and risks committing personal picks | Verified |
| 9 | Low | Predictable `path+".tmp"` name created with `os.Create` follows symlinks (only matters if `-data` points at a shared writable directory) | Inferred |
| 10 | Info | No CI at all. Dependabot covers only `gomod`, which has no dependencies | Verified |
| 11 | Info | Redirects, including https to http downgrades, are followed by the default policy | Verified (httptest) |
| 12 | Info | User-Agent is set for powerball.com only; data.ny.gov and megamillions.com get Go's default | Verified |
| 13 | Info | Secrets and PII: none in tree or history. Author email is in commit metadata | Verified |
| 14 | Info | Build artifacts: the `golotto` binary and `data/` are ignored. `release-evidence/` is untracked and not ignored | Verified |
| 15 | Info | TLS: default client, no `InsecureSkipVerify`, timeouts set. Regex is RE2 (linear time). `encoding/csv` has no reachable vulns | Verified |

No Critical or High findings.

## Tool results (raw output in this directory)

- `govulncheck.txt` and `govulncheck-verbose.txt`: source scan with go1.27.4. Exit code 3, 4 reachable vulns:
  - GO-2026-7052 (http2 trailers CPU)
  - GO-2026-7051 (IDNA CPU in net/http)
  - GO-2026-7049 (HTTPS proxy HTTP/2 connection pooling)
  - GO-2026-7038 (encoding/json error memory)
  - All four are fixed in go1.27.5. Two more are imported but not called: GO-2026-7039 and GO-2026-7037.
- `govulncheck-simulated-go1.22.0.txt`: the probe binary with its embedded Go version rewritten to `go1.22.0`, scanned with `-mode binary`. This is an approximation: the code was compiled by 1.27.4 and only the version string was changed. Result: 49 reachable stdlib vulns:

  | Package | Reachable vulns |
  |---|---|
  | net/http | 19 |
  | crypto/x509 | 10 |
  | crypto/tls | 7 |
  | net/url | 3 |
  | others | the rest |

  Fixes range from go1.24.x to go1.26.12. **None are in encoding/csv or regexp.**
- `staticcheck.txt`: clean.
- `govet.txt`: clean.
- `probe-tests.txt`, `probe-check-panic.txt`, `probe-budget.txt`: evidence for findings 3, 4, 6, 7 and 11.
- `git-history.patch` and `git-authors.txt`: the full history used for the secrets scan. It contains an author email, so do not publish it.

## Findings

### 1. Medium: minimum toolchain `go 1.22` is end-of-life

- **Where:** `go.mod:3` (`go 1.22`, no `toolchain` line). `README.md:40` says "Go 1.22 or newer".
- **Evidence:** the simulated go1.22.0 scan reports 49 reachable stdlib vulns. Reachable paths include `history.go:55` (`client.Get`), `live.go:80` and `live.go:224` (`httpClient.Do`), plus crypto/x509 and crypto/tls during HTTPS verification. Go 1.22 stopped receiving security fixes in early 2025.
- **Exploitability:** low to moderate. An attacker would have to be a malicious or compromised upstream, or an on-path attacker. TLS still protects the connection unless a crypto/x509 or tls bug is the one being exploited. Most of these are DoS bugs in the client or TLS handshake.
- **Fix:** raise the directive to a supported release (e.g. `go 1.26`, or whatever is current). Optionally add `toolchain go1.27.5` so GOTOOLCHAIN auto-upgrades. Update the README to match.

### 2. Low: local toolchain go1.27.4 has 4 reachable stdlib vulns

- **Evidence:** `govulncheck.txt`.
  - The net/http and http2 traces start at `history.go:55` and `live.go:224`.
  - The encoding/json traces start at `live.go:38` and `live.go:49`.
- **Fix:** build releases with go1.27.5 or later.

### 3. Low: panic on empty history in `-check`

- **Where:**
  - `history.go:80-132`: `parseHistory` returns `([]Draw{}, nil)` when the header is valid but no row parses.
  - `check.go:173`, `check.go:181`, `check.go:192`: index `history[0]` with no length check.
- **Evidence:** `probe-check-panic.txt`:

  ```
  panic: runtime error: index out of range [0] with length 0
  main.runCheck(...) check.go:173
  ```

  Reproduced with a cache file `Draw Date,Winning Numbers\nbad,row\n`. The main path is safe: `printHistory` checks the length (`main.go:226`) before `main.go:107` uses `history[0]`. `analyze` also tolerates an empty slice.
- **Exploitability:** a bad cache file or an upstream format change makes the program crash with a stack trace. No security impact beyond that.
- **Fix:** have `parseHistory` return an error when `len(draws) == 0`. Use that single guard rather than checks at each call site.

### 4. Low: download can replace a good cache and leaves a temp file

- **Where:** `history.go:50-76`.
- **Evidence (`probe-tests.txt`):**
  - A server answering 200 with `<html>maintenance</html>` overwrote a valid cache. The next parse failed with "history file is empty". The fallback at `history.go:36-40` only protects against errors from `download()`, not from a bad body.
  - A connection that dropped mid-body returned `unexpected EOF` and left `powerball.csv.tmp` behind.
- **Exploitability:** availability only. A captive portal, CDN error page or outage replaces the user's working cache, and the tool then stops working offline.
- **Fix:**
  - Parse or validate the temp file (header plus at least one draw) before `os.Rename`.
  - Check `Content-Type` if practical.
  - `os.Remove(tmp)` on every error path.

### 5. Low: unbounded reads of remote bodies

- **Where:**
  - `live.go:87` (`io.ReadAll`, powerball.com HTML)
  - `live.go:232` (`io.ReadAll`, megamillions.com JSON)
  - `history.go:68` (`io.Copy` to disk, CSV)
  - `history.go:83` (`csv.ReadAll` loads the whole file into memory)
- **Notes:** Go's transport decompresses gzip transparently, so a small compressed body can expand a lot. The client timeouts (30 s at `live.go:25`, 60 s at `history.go:54`) cap how long a download can run, but not how large it gets.
- **Exploitability:** needs a malicious or compromised upstream. Impact is memory or disk exhaustion of the user's own process. This is inferred; no PoC was run against the real hosts.
- **Fix:** wrap bodies in `io.LimitReader`, e.g. 10 MiB for HTML/JSON and about 50 MiB for the CSV (current CSVs are 65-78 KB), and fail when the limit is reached.

### 6. Low (correctness): `tierCounts` uint16 overflow

- **Where:** `engine.go:14` (`type tierCounts [numTiers]uint16`), incremented at `engine.go:69` and `engine.go:79`.
- **Evidence:** the probe put 70,000 identical tickets through `matcher.add` and got a tier count of 4,464, which is 70000 mod 65536.
- **Reachability:** from the CLI, needs more than 65,535 tickets in a single tier, i.e. `-budget` of at least $131,072 on a very skewed set. The ticket generator spreads numbers out, so in practice this needs extremely large budgets.
- **Impact:** wrong odds and payouts shown. No memory-safety issue.
- **Fix:** use uint32, or reject `n > 65535` when parsing flags.

### 7. Low: budget integer overflow and unbounded resource flags

- **Where:** `main.go:88` (`n := int(*budget / cost)`).
- **Evidence:** `-budget 1e300` converts to a negative int on amd64 and prints a misleading "doesn't buy a $2 ticket" (`probe-budget.txt`). NaN and Inf take the same path. Finite large values such as `-budget 2e9` would try to generate 10^9 tickets (`picks.go:53-106`) and exhaust memory. That case is inferred and was not run.
- **Related flags:** `-trials`, `-sims`, `-draws` and `-exact-max` have no upper bounds either.
- **Impact:** self-inflicted DoS only.
- **Fix:**
  - Reject non-finite values and cap the budget, e.g. 1e6 tickets, with a clear error message.
  - Add sane maximums for `-trials`, `-sims` and `-draws`.

### 8. Low: generated output overwrites a tracked file

- **Where:** `main.go:46` (default `-out combo-list.txt`), `check.go:35` (`os.WriteFile 0644`).
- **Evidence:**
  - `combo-list.txt` is tracked (added in a0799f0) and still holds the legacy format ("Hello Beautiful: Here are you numbers: ...").
  - Every normal `go run .` in the repo rewrites it, so `git status` shows it as modified. `git commit -a` would publish the user's current picks.
  - Saved files also embed a personal greeting (`check.go:29`).
- **Fix:**
  - `git rm --cached combo-list.txt` and add it to `.gitignore`.
  - Optionally change the default to a path outside the repo, e.g. under `os.UserCacheDir`, or only write when `-out` is given.

### 9. Low (inferred): predictable temp file name follows symlinks

- **Where:** `history.go:63-64` (`tmp := path + ".tmp"; os.Create(tmp)`).
- **Risk:** only if `-data` points at a directory another local user can write to, e.g. `/tmp/x`. That user could plant `powerball.csv.tmp` as a symlink to one of the victim's files, and the victim would then overwrite that file. The default `data/` is user-owned, so this is not reachable by default.
- **Fix:** `os.CreateTemp(filepath.Dir(path), "*.tmp")`, then rename it.

### 10. Info: no CI, and Dependabot does nothing useful

- **Evidence:**
  - `.github/` contains only `dependabot.yml`; there is no `workflows/`.
  - Dependabot's only ecosystem is `gomod`, and `go.mod` has no requirements, so it has nothing to update. There is no `github-actions` ecosystem, which is consistent with having no actions.
  - Older history used `golang.org/x/net/html` (crawler.go and combo-reader.go, since deleted), which is probably why Dependabot was added.
- **Recommendation (not created):** a minimal `.github/workflows/ci.yml`:
  - Trigger on `push` and `pull_request`, with `permissions: contents: read`.
  - Pin `actions/checkout` and `actions/setup-go` by commit SHA.
  - Set `go-version: stable`.
  - Steps: `go vet ./...`, `go test -race ./...`, `staticcheck ./...`, and `govulncheck ./...`, optionally on a weekly schedule as well.
  - Add `package-ecosystem: github-actions` to `dependabot.yml` once workflows exist.

### 11. Info: redirects

- **Evidence:** the default `CheckRedirect` follows up to 10 redirects and allows https-to-http downgrades (httptest probe).
- **Impact:** all configured URLs are https. A downgrade would need the upstream itself to redirect to http.
- **Optional hardening:** add a `CheckRedirect` that rejects non-https targets.

### 12. Info: User-Agent

- `live.go:78` sets `golotto (+https://github.com/jordanistan/golotto)`.
- `history.go:55` (data.ny.gov) and `live.go:219` (megamillions.com) send Go's default UA.
- No privacy issue. For consistency, use one UA everywhere.

### 13. Info: secrets and PII

**Working tree:**
- No tokens, keys, passwords or private keys.
- `main.go:3` names the author ("Jordan Robison"); this is intentional attribution.
- `examples/sample-tickets.txt` contains sample data only.
- `data/` is ignored; it holds public draw data and live JSON with jackpot figures only.

**Git history (`git log -p --all`, 18 commits, 84 objects):**
- The pattern scan (api keys, tokens, `BEGIN ... PRIVATE`, AKIA, ghp_, github_pat_, xox*, sk-, bearer, authorization) matched nothing. The only hits were `html.Token` identifiers in deleted crawler code.
- No IP addresses or phone numbers, apart from the intentional 1-800-GAMBLER helpline.
- Commit metadata exposes a personal address `j***@gmail.com` (20 occurrences) alongside the GitHub noreply address. That is normal for git and already public if the repo is pushed. If it matters, set `user.email` to the noreply address for future commits; rewriting history is not recommended.

**Screenshots (`docs/screenshots/*.png`):**
- Viewed all four. They show only `$ go run .` output, with no username, hostname, paths or tax details beyond the example NY and $60,000 defaults.
- The PNG tEXt chunks hold only create/modify timestamps.

### 14. Info: build artifacts

- `/golotto` (a 10.6 MB binary in the worktree) and `data/` are ignored by `.gitignore`, and the binary has never been committed.
- `release-evidence/` is untracked and not ignored. Add it to `.gitignore` or commit it deliberately.
- `golotto` is the only ignored binary name. Consider also ignoring `*.exe`, `/dist/` and `*.tmp` (the leftovers from finding 4).

### 15. Info: things checked and found fine

- **TLS:** default `http.Client` with system roots. `InsecureSkipVerify` appears nowhere, and all URLs are https (`games.go:111`, `games.go:136`, `live.go:162`, `live.go:169`, `live.go:219`).
- **Timeouts:** whole-request timeouts of 30 s and 60 s. The worst-case hang is about 4 retries x 2 requests x 30 s in `loadLive` (`live.go:44`).
- **Regexes** (`live.go:91-98`, `check.go:21-22`): Go RE2 runs in linear time, so there is no ReDoS. `tags.ReplaceAllString` over a whole page is O(n).
- **Ticket files** (`check.go:40-99`): strict regex, one- or two-digit numbers, `validTicket` range and duplicate checks. bufio.Scanner's 64 KB line limit surfaces as `sc.Err()`.
- **CSV numbers:** these are not range-checked in `parseNumbers` (`history.go:139`), but every consumer bounds-checks (`analysis.go:46`, `analysis.go:55`). Bitmasks are built only from validated tickets, so there is no out-of-range `bit(n)` from remote data.
- **Live cache JSON** (`live.go:38`): malformed JSON is ignored. Values are not range-checked, but only feed displayed estimates. `parseMegaMillions` rejects values at or below 0.
- **Permissions:** 0644 files and 0755 dirs for public data and ticket picks is acceptable. Use 0600 if ticket files are considered private.
- **Paths** (`-out`, `-data`, `-check`): user-supplied paths on the user's own machine, used as given. No traversal concern, since no remote input chooses a path.
- **staticcheck and go vet:** clean.

## Release recommendation

Nothing blocks release from a security standpoint. Before tagging:

1. Build with go1.27.5 or later.
2. Raise the `go` directive from 1.22 to a supported version.
3. Stop tracking `combo-list.txt`.

Findings 3, 4 and 5 are small robustness fixes worth bundling. Add CI when convenient.
