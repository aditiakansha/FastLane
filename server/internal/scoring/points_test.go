package scoring

import (
	"math/big"
	"math/rand"
	"testing"
)

// oracle recomputes the documented formula with exact rational arithmetic
// (math/big), completely independently of the integer implementation.
func oracle(c Config, f Fraction, elapsedMS int) int {
	if f.None() || elapsedMS > c.DurationMS {
		return 0
	}
	t := elapsedMS
	if t <= c.FullPointsMS || t < 0 {
		t = 0
	}
	u := big.NewRat(int64(t), int64(c.DurationMS))
	one := big.NewRat(1, 1)
	var shape *big.Rat
	if c.Decay == Quadratic {
		shape = new(big.Rat).Sub(one, new(big.Rat).Mul(u, u))
	} else {
		shape = new(big.Rat).Sub(one, u)
	}
	f0 := big.NewRat(int64(c.MinFractionPermille), 1000)
	// f0 + (1-f0)*shape
	base := new(big.Rat).Add(f0, new(big.Rat).Mul(new(big.Rat).Sub(one, f0), shape))
	base.Mul(base, big.NewRat(int64(c.StartPoints), 1))
	base.Mul(base, big.NewRat(int64(f.Num), int64(f.Den)))
	// floor
	q := new(big.Int).Quo(base.Num(), base.Denom())
	return int(q.Int64())
}

func TestConfigValidate(t *testing.T) {
	good := Config{StartPoints: 1000, DurationMS: 20000, Decay: Quadratic}
	if err := good.Validate(); err != nil {
		t.Fatalf("good config rejected: %v", err)
	}
	bad := []Config{
		{StartPoints: 0, DurationMS: 20000, Decay: Linear},
		{StartPoints: MaxStartPoints + 1, DurationMS: 20000, Decay: Linear},
		{StartPoints: 1000, DurationMS: 999, Decay: Linear},
		{StartPoints: 1000, DurationMS: MaxDurationMS + 1, Decay: Linear},
		{StartPoints: 1000, DurationMS: 20000, Decay: "cubic"},
		{StartPoints: 1000, DurationMS: 20000, Decay: Linear, MinFractionPermille: 1000},
		{StartPoints: 1000, DurationMS: 20000, Decay: Linear, MinFractionPermille: -1},
		{StartPoints: 1000, DurationMS: 20000, Decay: Linear, FullPointsMS: 20001},
		{StartPoints: 1000, DurationMS: 20000, Decay: Linear, FullPointsMS: -1},
	}
	for i, c := range bad {
		if err := c.Validate(); err == nil {
			t.Errorf("bad config %d accepted: %+v", i, c)
		}
	}
}

// The values documented in README.md and docs/SCORING.md (P = 1000).
func TestDocumentedTable(t *testing.T) {
	const T = 20000
	quad := Config{StartPoints: 1000, DurationMS: T, Decay: Quadratic}
	lin := Config{StartPoints: 1000, DurationMS: T, Decay: Linear}
	cases := []struct {
		pct        int // percent of timer used
		quad, line int
	}{
		{0, 1000, 1000},
		{10, 990, 900},
		{25, 937, 750}, // 937.5 floors to 937
		{50, 750, 500},
		{75, 437, 250}, // 437.5 floors to 437
		{90, 190, 100}, // the float-rounding trap: must be exactly 190 and 100
		{100, 0, 0},
	}
	for _, c := range cases {
		ms := T * c.pct / 100
		if got := quad.TimePoints(ms); got != c.quad {
			t.Errorf("quadratic %d%%: got %d want %d", c.pct, got, c.quad)
		}
		if got := lin.TimePoints(ms); got != c.line {
			t.Errorf("linear %d%%: got %d want %d", c.pct, got, c.line)
		}
	}
}

// The compression example from SCORING.md section 2: 5% and 10% of 20 s.
func TestQuadraticFastTailCompression(t *testing.T) {
	q := Config{StartPoints: 1000, DurationMS: 20000, Decay: Quadratic}
	if a, b := q.TimePoints(1000), q.TimePoints(2000); a != 997 || b != 990 {
		t.Fatalf("got %d and %d, want 997 and 990", a, b)
	}
}

func TestLateAndEdges(t *testing.T) {
	q := Config{StartPoints: 1000, DurationMS: 20000, Decay: Quadratic}
	if got := q.TimePoints(20001); got != 0 {
		t.Errorf("late answer scored %d", got)
	}
	if got := q.TimePoints(-5); got != 1000 {
		t.Errorf("negative elapsed should count as instant, got %d", got)
	}
	if got := q.Points(Wrong, 0); got != 0 {
		t.Errorf("wrong answer scored %d", got)
	}
	if got := q.Points(Fraction{0, 0}, 0); got != 0 {
		t.Errorf("zero-denominator fraction scored %d", got)
	}
}

func TestMinFractionFloor(t *testing.T) {
	// 50% floor, linear: Kahoot-like. u=0 -> 1000, u=1 -> 500, u=.5 -> 750.
	c := Config{StartPoints: 1000, DurationMS: 20000, Decay: Linear, MinFractionPermille: 500}
	for _, tc := range []struct{ ms, want int }{{0, 1000}, {10000, 750}, {20000, 500}} {
		if got := c.TimePoints(tc.ms); got != tc.want {
			t.Errorf("t=%d got %d want %d", tc.ms, got, tc.want)
		}
	}
	// Past the timer is still late, floor or not.
	if got := c.TimePoints(20001); got != 0 {
		t.Errorf("late with floor scored %d", got)
	}
}

func TestFullPointsWindow(t *testing.T) {
	c := Config{StartPoints: 1000, DurationMS: 20000, Decay: Linear, FullPointsMS: 500}
	if got := c.TimePoints(500); got != 1000 {
		t.Errorf("inside window got %d", got)
	}
	// Just outside the window, the curve resumes from the true elapsed time.
	if got, want := c.TimePoints(501), oracle(c, Right, 501); got != want || got >= 1000 {
		t.Errorf("t=501 got %d want %d", got, want)
	}
}

func TestPartialMarksArithmetic(t *testing.T) {
	c := Config{StartPoints: 1000, DurationMS: 20000, Decay: Linear}
	// 2 of 3 correct at u=0 -> floor(1000 * 2/3) = 666 (single floor, not 1000 then *2/3 twice)
	if got := c.Points(Fraction{2, 3}, 0); got != 666 {
		t.Errorf("got %d want 666", got)
	}
	// At u=.5: 500 * 1/3 = 166.66 -> 166
	if got := c.Points(Fraction{1, 3}, 10000); got != 166 {
		t.Errorf("got %d want 166", got)
	}
}

// Differential test: the integer engine must equal the exact rational oracle
// for random configs, fractions and times, including the exact boundaries.
func TestMatchesExactOracle(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	decays := []Decay{Linear, Quadratic}
	for i := 0; i < 300_000; i++ {
		c := Config{
			StartPoints:         1 + rng.Intn(MaxStartPoints),
			DurationMS:          MinDurationMS + rng.Intn(MaxDurationMS-MinDurationMS+1),
			Decay:               decays[rng.Intn(2)],
			MinFractionPermille: rng.Intn(1000),
		}
		if rng.Intn(3) == 0 {
			c.FullPointsMS = rng.Intn(c.DurationMS + 1)
		}
		if i%7 == 0 { // exercise the common "nice" setup too
			c.StartPoints, c.DurationMS = 1000, 20000
		}
		den := uint64(1 + rng.Intn(20))
		f := Fraction{uint64(rng.Intn(int(den) + 1)), den}

		var ms int
		switch rng.Intn(4) {
		case 0:
			ms = c.DurationMS // exact end
		case 1:
			ms = rng.Intn(c.DurationMS + 2) // includes just-late
		case 2:
			ms = c.DurationMS * (1 + rng.Intn(9)) / 10 // exact tenths: the trap zone
		default:
			ms = rng.Intn(c.DurationMS + 1)
		}
		if got, want := c.Points(f, ms), oracle(c, f, ms); got != want {
			t.Fatalf("mismatch cfg=%+v f=%v ms=%d got=%d want=%d", c, f, ms, got, want)
		}
	}
}

// Properties: bounded, never increases as time passes, never decreases as the
// fraction grows.
func TestProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	decays := []Decay{Linear, Quadratic}
	for i := 0; i < 50_000; i++ {
		c := Config{
			StartPoints:         1 + rng.Intn(100_000),
			DurationMS:          MinDurationMS + rng.Intn(60_000),
			Decay:               decays[rng.Intn(2)],
			MinFractionPermille: rng.Intn(1000),
		}
		if err := c.Validate(); err != nil {
			t.Fatal(err)
		}
		t1 := rng.Intn(c.DurationMS + 1)
		t2 := t1 + rng.Intn(c.DurationMS+1-t1)
		p1, p2 := c.TimePoints(t1), c.TimePoints(t2)
		if p1 < 0 || p1 > c.StartPoints || p2 < 0 || p2 > c.StartPoints {
			t.Fatalf("out of bounds: %d %d (P=%d)", p1, p2, c.StartPoints)
		}
		if p2 > p1 {
			t.Fatalf("points rose with time: t1=%d->%d t2=%d->%d cfg=%+v", t1, p1, t2, p2, c)
		}
		if a, b := c.Points(Fraction{1, 3}, t1), c.Points(Fraction{2, 3}, t1); b < a {
			t.Fatalf("points fell as fraction rose: %d %d", a, b)
		}
		if c.Points(Fraction{1, 2}, t1) > p1 {
			t.Fatalf("partial credit exceeded full credit")
		}
	}
}

func TestFractionHelpers(t *testing.T) {
	if !Right.Full() || Wrong.Full() || (Fraction{2, 3}).Full() {
		t.Error("Full wrong")
	}
	if !Wrong.None() || Right.None() {
		t.Error("None wrong")
	}
	if got := (Fraction{2, 3}).TenThousandths(); got != 6667 {
		t.Errorf("2/3 -> %d", got)
	}
	if got := Right.TenThousandths(); got != 10000 {
		t.Errorf("1 -> %d", got)
	}
}

func BenchmarkPoints(b *testing.B) {
	c := Config{StartPoints: 1000, DurationMS: 20000, Decay: Quadratic}
	for i := 0; i < b.N; i++ {
		_ = c.Points(Right, i%20000)
	}
}
