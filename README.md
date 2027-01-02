# golotto

Pick Powerball or Mega Millions numbers, see your real odds, and check your tickets after the drawing.

golotto downloads every past winning number and checks whether the drawings show any pattern. Then it picks tickets for your budget and tells you what they're likely to pay after taxes. (Spoiler: the machine is fair and the odds are bad. But now you'll know exactly how bad.)

![Choosing a game](docs/screenshots/menu.png)

## Run it

### Option 1: download it (no install)

1. Go to the [latest release](https://github.com/jordanistan/golotto/releases/latest) and download the file for your computer:

   | Computer | File |
   |---|---|
   | Windows | `golotto-…-windows-amd64.exe` |
   | Mac with Apple chip (M1 or newer) | `golotto-…-darwin-arm64` |
   | Mac with Intel chip | `golotto-…-darwin-amd64` |
   | Linux | `golotto-…-linux-amd64` |

2. Rename it to `golotto` (`golotto.exe` on Windows).
3. Open a terminal in the folder you saved it to, then run:

   | Computer | Command |
   |---|---|
   | Mac or Linux | `chmod +x golotto && ./golotto` |
   | Windows (PowerShell) | `.\golotto.exe` |

   On a Mac, if it says the app "can't be opened", run `xattr -d com.apple.quarantine golotto` once and try again.

### Option 2: with Go

If you have [Go](https://go.dev/dl/) installed, this single command downloads and runs it:

```
go run github.com/jordanistan/golotto@latest
```

## Use it

golotto asks three questions:

```
Choose a game: 1                          ← 1 = Powerball, 2 = Mega Millions
How much do you want to spend? $20
Your state for taxes (2 letters, blank to skip): TX
```

Then it prints:

1. **Pattern check:** does the machine favour any numbers? (It never has.)
2. **Your tickets:** saved to `combo-list.txt`, ready to play.
3. **Your odds:** your chance of winning anything, what you'd take home after tax, and what a year of playing looks like.

![Your tickets and their odds](docs/screenshots/tickets.png)

### Check your tickets after the drawing

Results are usually posted the morning after the drawing. Then run:

```
./golotto -check combo-list.txt -state TX
```

It shows what each ticket matched and won. The command to use is also printed when your tickets are saved, so you can copy it from there.

Powerball and Mega Millions are drawn once for every state that sells them, so the winning numbers are the same in Texas, New York and everywhere else. golotto reads them from New York's free public copy ([data.ny.gov](https://data.ny.gov)). Your state only changes the tax, which is why it asks for `-state`.

![Checking tickets](docs/screenshots/check.png)

To check numbers you bought yourself, put one ticket per line in a text file, like `03 24 53 57 68 [24]`. Then say which game and which drawing:

```
./golotto -check my-tickets.txt -game powerball -date 2026-12-30
```

### Skip the questions

```
./golotto -game powerball -budget 20 -state TX
./golotto -game megamillions -budget 10 -state TX
./golotto -game powerball -budget 20 -state TX -powerplay
```

| Option | What it does |
|---|---|
| `-game` | `powerball` or `megamillions` |
| `-budget` | dollars to spend |
| `-state` | your state, for state tax (e.g. `TX`, `NY`) |
| `-powerplay`, `-doubleplay` | Powerball add-ons, +$1 per ticket each |
| `-target` | the prize you're hoping for (default $100) |
| `-check`, `-date` | check a ticket file against a drawing |

`./golotto -h` lists the rest: tax filing status, income, strategy and more.

golotto keeps its downloaded data in a `data` folder and your tickets in `combo-list.txt`, both in the folder you run it from.

## The honest part

- **Every drawing is independent.** The balls go back in the machine every time, so no number is ever "due" and past results can't predict the next one. golotto's pattern tests confirm the machine looks perfectly fair.
- **No way of picking numbers wins more often.** The one small edge: by default golotto avoids birthday numbers (1–31) and common patterns. That doesn't help you win, but if you do hit the jackpot you'd share it with fewer people.

What $20 actually buys, with exact odds under the Oct 2026 rules:

| | Powerball (10 × $2) | Mega Millions (4 × $5) |
|---|---|---|
| Win anything | 39.6% | 17.2% |
| Win $100 or more | 1 in ~1,025 | 1 in ~1,260 |
| Average take-home, not counting the jackpot | ~$2.20 | ~$3.70 |
| $20 every drawing for a year | spend $3,120, get back ~$200 | spend $2,080, get back ~$280 |

Play only what you're happy to lose. Problem gambling help: **1-800-GAMBLER**.

## Why I made this

Imagine being able to predict the next lotto numbers. My idea was to treat the lottery like card counting. If you know a king has been played, there are only three kings left, so maybe numbers that have already come up are less (or more) likely next time.

This app was my way of testing that: download all the winning numbers, look for patterns, and pick tickets from what I found. It turns out the card-counting idea doesn't work, because lottery balls aren't used up. But the app is honest about what your money buys, which makes it more useful than I expected.

## For developers

```
git clone https://github.com/jordanistan/golotto.git
cd golotto
go test ./...     # checks every prize's odds against the official published odds, the tax math, and the ticket checker
go run .          # run from source
go build          # makes ./golotto
```

- **Requirements:** Go 1.26 or newer. It builds with the go1.27.5 toolchain and downloads it automatically.
- **Dependencies:** none beyond Go's standard library.
- **Where things live:**
  - The prize tables are in `games.go` and the tax rates in `tax.go`. Check them against the official charts when the rules change.
  - Winning numbers come from the [data.ny.gov](https://data.ny.gov) SODA API. They're the national results, identical in every state; New York just publishes them as open data.
  - The current jackpot comes from powerball.com and megamillions.com.
- **Release history:** how v1.0.0 was tested is in [docs/release-v1.0.0](docs/release-v1.0.0/README.md).
