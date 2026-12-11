package scoring

import "math/bits"

// Fraction is an exact correctness fraction Num/Den in [0, 1]. Den is never 0
// for values produced by this package.
type Fraction struct{ Num, Den uint64 }

var (
	// Wrong is 0/1.
	Wrong = Fraction{0, 1}
	// Right is 1/1.
	Right = Fraction{1, 1}
)

// Full reports whether the answer was entirely correct. Only a full answer
// extends a streak.
func (f Fraction) Full() bool { return f.Den > 0 && f.Num == f.Den }

// None reports whether the answer earned nothing.
func (f Fraction) None() bool { return f.Num == 0 || f.Den == 0 }

// TenThousandths returns the fraction rounded to 4 decimal places as an
// integer (6667 for 2/3), matching the numeric(5,4) column answers.correct_fraction.
func (f Fraction) TenThousandths() int {
	if f.Den == 0 {
		return 0
	}
	return int((f.Num*10_000 + f.Den/2) / f.Den)
}

// mulDiv returns floor(a*b/c) using a 128-bit intermediate. The caller
// guarantees a*b/c fits in 64 bits (it is at most StartPoints here).
func mulDiv(a, b, c uint64) uint64 {
	hi, lo := bits.Mul64(a, b)
	q, _ := bits.Div64(hi, lo, c)
	return q
}

// Points returns the points for an answer with correctness f and elapsed time
// elapsedMS (already validated, see ClampElapsed):
//
//	points = floor( P * ( f0 + (1 - f0) * s(u) ) * c )
//
// where u = t/T, s is the decay shape, f0 the floor and c the correctness
// fraction. It returns 0 for a wrong answer, and for t > T (a late answer).
// The whole expression is evaluated exactly and floored once.
//
// Points assumes cfg.Validate() == nil and f.Den <= MaxFractionDen.
func (c Config) Points(f Fraction, elapsedMS int) int {
	if f.None() || f.Den > MaxFractionDen || elapsedMS > c.DurationMS {
		return 0
	}
	t := uint64(0)
	if elapsedMS > c.FullPointsMS && elapsedMS > 0 {
		t = uint64(elapsedMS)
	}
	T := uint64(c.DurationMS)
	floor := uint64(c.MinFractionPermille) // f0 * 1000

	// remaining / scale = s(u) as an exact ratio.
	var remaining, scale uint64
	switch c.Decay {
	case Quadratic:
		scale = T * T
		remaining = scale - t*t
	default: // Linear
		scale = T
		remaining = scale - t
	}

	// base/P = f0 + (1-f0)*s = ( floor*scale + (1000-floor)*remaining ) / (1000*scale)
	k := floor*scale + (1000-floor)*remaining
	den := 1000 * scale

	return int(mulDiv(uint64(c.StartPoints)*f.Num, k, den*f.Den))
}

// TimePoints is Points for a fully correct answer.
func (c Config) TimePoints(elapsedMS int) int { return c.Points(Right, elapsedMS) }
