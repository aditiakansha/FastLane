package scoring

import (
	"errors"
	"fmt"
)

// Decay selects the shape of the time-decay curve.
type Decay string

const (
	// Linear: s(u) = 1 - u.
	Linear Decay = "linear"
	// Quadratic: s(u) = 1 - u^2. Small loss early, steep loss late.
	Quadratic Decay = "quadratic"
)

// Limits on configuration values. They keep every intermediate product inside
// 128 bits and reject nonsense early.
const (
	MaxStartPoints = 1_000_000
	MinDurationMS  = 1_000
	MaxDurationMS  = 600_000

	// MaxFractionDen caps the denominator of a correctness Fraction (the number
	// of correct options in a multi-select question).
	MaxFractionDen = 1_000
)

// ErrInvalidConfig is returned (wrapped) by Config.Validate.
var ErrInvalidConfig = errors.New("scoring: invalid config")

// Config is the scoring setup for one question.
//
// With defaults (MinFractionPermille = 0, FullPointsMS = 0) a fully correct
// answer is worth floor(P * s(u)) where u = t/T. See docs/SCORING.md section 2.
type Config struct {
	// StartPoints is P, the value of a fully correct instant answer.
	StartPoints int
	// DurationMS is T, the time allowed.
	DurationMS int
	// Decay is the curve shape.
	Decay Decay
	// MinFractionPermille is the floor f in thousandths (0..999): a correct
	// answer is always worth at least this share of P, until time runs out.
	MinFractionPermille int
	// FullPointsMS is W: answers at or under this many ms count as u = 0.
	FullPointsMS int
}

// Validate reports whether the config is usable.
func (c Config) Validate() error {
	switch {
	case c.StartPoints < 1 || c.StartPoints > MaxStartPoints:
		return fmt.Errorf("%w: StartPoints %d outside 1..%d", ErrInvalidConfig, c.StartPoints, MaxStartPoints)
	case c.DurationMS < MinDurationMS || c.DurationMS > MaxDurationMS:
		return fmt.Errorf("%w: DurationMS %d outside %d..%d", ErrInvalidConfig, c.DurationMS, MinDurationMS, MaxDurationMS)
	case c.Decay != Linear && c.Decay != Quadratic:
		return fmt.Errorf("%w: unknown decay %q", ErrInvalidConfig, c.Decay)
	case c.MinFractionPermille < 0 || c.MinFractionPermille > 999:
		return fmt.Errorf("%w: MinFractionPermille %d outside 0..999", ErrInvalidConfig, c.MinFractionPermille)
	case c.FullPointsMS < 0 || c.FullPointsMS > c.DurationMS:
		return fmt.Errorf("%w: FullPointsMS %d outside 0..DurationMS", ErrInvalidConfig, c.FullPointsMS)
	}
	return nil
}
