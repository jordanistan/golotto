# golotto

Imagine you are able to predict the next lotto number to win a life time of money~!
Well this app is what I am trying to do. Now I understand that the lotto is random numbers and I will never find the true answer being 42. 
For those that can imagine; Please keep your arms and feet in side during this ride.  I know it may get exciting but this is just a app trying to figure out the future.
 
Here is how I am going to go at this project.
Having a script/module download up-to-date Winning numbers.
Generate random numbers with the old winning lotto numbers. This is the cross examination between same numbers. 
Have a menu to choose from Mega Millions or Power Ball
Once You have made your choice X value of numbers will be displayed. These are your hopefully winning numbers.

Think Card Counting
Here is my theory behind how this will work. Just like cards, if you know a King has been played there are only 3 kings left. If one of the kings happens to be in your hand. Here you know you have at least one high pair being kings. Lets think the same with a lotto number(s) that have all ready been in use or a winner. The odds of the same combination coming back up are very unlikely; in fact the Mega Millions and Power Ball have never had it happen. 
In a typical 6/49 game, six numbers are drawn from a range of 49 and if the six numbers on a ticket match the numbers drawn, the ticket holder is a jackpot winner this is true no matter in which order the numbers appear. The probability of this happening is 1 in 13,983,816.

So far we have only seen 1835 combination of winners for the PowerBall and 1359 combinations from Mega Millions. While these numbers are still low we can gather some details from the data to see if there is anything to analyze. One thing I am going to be taking in to considerations is the numbers that show up more then others.  If random , why are numbers showing up more then others? This gives us some advantage in my mind.
 
 
All Possible multi-state Powerball Lottery Number Combinations
All Possible 5/59 Number Combinations for US Powerball
Total Combinations - 5,006,387  
Numbers Selected:	5
Number Range:	1-59
Total Number Combinations:	5,006,387
 
All Possible multi-state Mega Millions Lottery Number Combinations
All Possible 5/75 Number Combinations for US Mega Millions
Total Combinations - 17,259,390
Numbers Selected:	5
Number Range:	1-75
Total Number Combinations:	17,259,390
 
 

## Running it

### 1. Install Go

You need [Go](https://go.dev/dl/) 1.26 or newer (Go downloads the 1.27.5 toolchain it builds with automatically) and an internet connection (the script downloads
the winning numbers and the current jackpot). Check with:

```
go version
```

### 2. Get the code

```
git clone https://github.com/jordanistan/golotto.git
cd golotto
```

There's nothing else to install: the script only uses Go's standard library.

### 3. Run it

```
go run .
```

Pick a game, type how much you want to spend and your state (for taxes). The first run downloads
about 10 years of winning numbers into `data/`.

![Choosing a game and the pattern checks](docs/screenshots/menu.png)

You get your tickets, saved to `combo-list.txt`, along with the exact odds of what they'll pay:

![Generated tickets and their exact odds](docs/screenshots/tickets.png)

...and what you'd need to spend to reach your goal, plus what a year of playing looks like:

![What it takes to win $100, and a year of playing](docs/screenshots/longrun.png)

To skip the questions, pass everything as flags:

```
go run . -game powerball -budget 20 -state NY
go run . -game powerball -budget 20 -powerplay -doubleplay
go run . -game megamillions -budget 20 -target 500 -filing joint -income 120000
```

If you'd rather have a program you can run directly, build it once with `go build` and then use
`./golotto` (or `golotto.exe` on Windows) in place of `go run .`.

### 4. Check your tickets after the drawing

Every run saves your numbers to `combo-list.txt`, along with the game, the drawing they're for
(the next Powerball or Mega Millions drawing) and any add-ons. After the drawing:

```
go run . -check combo-list.txt                 # what did I win?
go run . -check combo-list.txt -state NY       # ...and how much after tax
go run . -check my-tickets.txt -game megamillions -date 2026-10-20   # numbers you typed yourself
```

![Checking tickets against a drawing](docs/screenshots/check.png)

That example uses `examples/sample-tickets.txt`, so you can try it yourself. The checker shows what
each ticket matched and won, including the Power Play multiplier that was drawn and the Double Play
drawing. For Mega Millions it shows a range, because that game's multiplier is printed on each
ticket rather than drawn. If the results aren't posted yet (data.ny.gov usually updates the
morning after), it tells you to try again later. A typed ticket file just needs one line per
ticket, like `03 24 53 57 68 [24]`.

### Options

| Flag | What it does | Default |
|---|---|---|
| `-game` | `powerball` or `megamillions` | asks |
| `-budget` | dollars to spend per drawing | asks |
| `-state` | 2-letter state code for state tax | asks |
| `-target` | the payout you're hoping for | `100` |
| `-strategy` | `unpopular`, `random`, `hot` or `cold` | `unpopular` |
| `-powerplay`, `-doubleplay` | Powerball add-ons (+$1 each per ticket) | off |
| `-filing`, `-income` | federal filing status (`single`/`joint`) and your other income | `single`, `60000` |
| `-local-tax` | city tax rate, e.g. `0.03876` for New York City | `0` |
| `-draws` | drawings for the long-run view | one year |
| `-jackpot`, `-annuity`, `-sales` | override the live jackpot cash value, advertised jackpot and ticket sales | live |
| `-out` | where to save your tickets | `combo-list.txt` |
| `-check`, `-date` | check a ticket file, optionally for a specific drawing | |
| `-refresh` | re-download the winning numbers now | off |
| `-max-tickets` | refuse budgets that buy more tickets than this (analysis slows down a lot) | `2000` |

Run `go run . -h` for the full list.

### Tests

```
go test ./...
```

The tests check every prize's odds against the official published odds, plus the tax math, the
data readers, ticket generation and the checker.

## What it does

1. **History.** Downloads every winning number from the data.ny.gov SODA API (cached in `data/`
   for 12 hours). A download that isn't valid winning-number data never replaces a good cache.
2. **Pattern checks.** Six statistical tests: how often each ball comes up, repeats from the
   previous drawing, odd/even balance, gaps between a number's appearances, and the average
   total. Each one asks whether the machine looks any different from a fair one.
3. **Live jackpot.** Fetches the current advertised and cash jackpot from powerball.com /
   megamillions.com, and estimates ticket sales from how many people won the smallest prizes
   last drawing. The last good copy is cached for when the sites are down.
4. **Tickets.** Generates tickets for your budget. It skips combinations that have already been
   drawn, keeps your tickets from overlapping, and (by default) avoids the 1-31 birthday
   numbers and patterns that crowds play.
5. **Exact odds.** Checks your tickets against every possible drawing (292 million for
   Powerball: a few seconds for a handful of tickets, about 30 seconds for 300). With more than
   300 tickets it samples random drawings instead. Mega Millions drawings where more than 16 of
   your tickets win are scored by sampling their multipliers rather than exactly.
   Includes Power Play, Double Play, and Mega Millions' built-in multiplier.
6. **After-tax amounts.** Uses the 2026 federal brackets on top of your income, plus your
   state's rate. California doesn't tax lottery prizes, but pays its prizes pari-mutuel (as a
   share of a pool).
7. **Jackpot splits.** Estimates how many other winners you'd share a jackpot with, and how much
   unpopular numbers help.
8. **Long run.** Shows what happens if you play the same tickets every drawing for a year.

The prize tables and tax rates are in `games.go` and `tax.go`. Check them against the
official charts if the rules change.

## Reality check

The machine shows no pattern on any of the tests (all p-values 0.14-0.68 on Powerball as of
Oct 2026). Lottery balls go back in the machine after every drawing, so the card-counting idea
doesn't apply. Nothing gets used up, and a past draw can't make a number more or less likely.

What $20 actually buys (exact odds, Oct 2026 rules):

| | Powerball (10 × $2) | Mega Millions (4 × $5) |
|---|---|---|
| Win anything | 39.6% | 17.2% |
| Win $100+ total | 0.098% (1 in ~1,025) | 0.079% (1 in ~1,260) |
| Average take-home, no jackpot (NY / TX taxes) | ~$2.20 | ~$3.70 |
| Spend needed for $100+ back in 90% of drawings | ~640 tickets ($1,280), returns ~$140 | ~178 tickets ($890), returns ~$165 |
| Spend needed for a single $100+ prize, 90% of the time | ~23,600 tickets ($47k) | ~11,700 tickets ($58k) |
| Playing $20 every drawing for a year | spend $3,120, typically get back ~$200 | spend $2,080, typically get back ~$280 |

No ticket-picking method changes these numbers. The only real edge is choosing unpopular
numbers, which doesn't help you win more often but means you'd share a jackpot with fewer
people (about 97% vs 93% kept at a $674M Powerball jackpot).
