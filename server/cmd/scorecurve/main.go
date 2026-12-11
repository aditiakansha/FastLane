// Command scorecurve prints how many points a fully correct answer earns at
// each point of the timer, so an organizer can see what a configuration means.
//
//	go run ./cmd/scorecurve -p 1000 -t 20000 -decay quadratic
//	go run ./cmd/scorecurve -compare
package main

import (
	"flag"
	"fmt"
	"os"

	"fastlane/internal/scoring"
)

func main() {
	p := flag.Int("p", 1000, "starting points P")
	t := flag.Int("t", 20000, "time allowed T, in milliseconds")
	decay := flag.String("decay", "quadratic", "linear or quadratic")
	minPermille := flag.Int("min", 0, "floor in thousandths of P (500 = Kahoot-like half)")
	window := flag.Int("w", 0, "full-points window in milliseconds")
	step := flag.Int("step", 10, "percent of the timer between rows")
	compare := flag.Bool("compare", false, "print linear and quadratic side by side")
	flag.Parse()

	if *step < 1 || *step > 100 {
		fmt.Fprintln(os.Stderr, "step must be 1..100")
		os.Exit(2)
	}
	mk := func(d scoring.Decay) scoring.Config {
		return scoring.Config{StartPoints: *p, DurationMS: *t, Decay: d, MinFractionPermille: *minPermille, FullPointsMS: *window}
	}
	if *compare {
		lin, quad := mk(scoring.Linear), mk(scoring.Quadratic)
		for _, c := range []scoring.Config{lin, quad} {
			if err := c.Validate(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
		}
		fmt.Printf("P=%d  T=%dms  floor=%d/1000  window=%dms\n\n", *p, *t, *minPermille, *window)
		fmt.Printf("%8s %10s %10s %10s\n", "timer %", "time (ms)", "linear", "quadratic")
		for pct := 0; ; pct += *step {
			if pct > 100 {
				pct = 100
			}
			ms := *t * pct / 100
			fmt.Printf("%8d %10d %10d %10d\n", pct, ms, lin.TimePoints(ms), quad.TimePoints(ms))
			if pct == 100 {
				break
			}
		}
		return
	}

	cfg := mk(scoring.Decay(*decay))
	if err := cfg.Validate(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Printf("P=%d  T=%dms  decay=%s  floor=%d/1000  window=%dms\n\n", *p, *t, *decay, *minPermille, *window)
	fmt.Printf("%8s %10s %8s\n", "timer %", "time (ms)", "points")
	for pct := 0; ; pct += *step {
		if pct > 100 {
			pct = 100
		}
		ms := *t * pct / 100
		fmt.Printf("%8d %10d %8d\n", pct, ms, cfg.TimePoints(ms))
		if pct == 100 {
			break
		}
	}
}
