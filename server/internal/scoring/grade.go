package scoring

import (
	"math/big"
	"regexp"
	"strings"
)

// PartialMode controls multi-select grading.
type PartialMode string

const (
	// AllOrNothing: full marks only for exactly the correct set.
	AllOrNothing PartialMode = "all_or_nothing"
	// Proportional: max(0, correctPicked - wrongPicked) / totalCorrect.
	Proportional PartialMode = "proportional"
)

// GradeSingle grades a single-choice question. Exactly one option must be
// selected, and it must be the correct one.
func GradeSingle(selected []int, correct int) Fraction {
	if len(selected) == 1 && selected[0] == correct {
		return Right
	}
	return Wrong
}

// GradeMulti grades a multi-select question. Duplicate selections count once.
// Any selected index that is not in correct counts as a wrong pick.
func GradeMulti(selected, correct []int, mode PartialMode) Fraction {
	correctSet := make(map[int]struct{}, len(correct))
	for _, c := range correct {
		correctSet[c] = struct{}{}
	}
	total := len(correctSet)
	if total == 0 || total > MaxFractionDen {
		return Wrong
	}

	seen := make(map[int]struct{}, len(selected))
	right, wrong := 0, 0
	for _, s := range selected {
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		if _, ok := correctSet[s]; ok {
			right++
		} else {
			wrong++
		}
	}

	if mode == Proportional {
		net := right - wrong
		if net <= 0 {
			return Wrong
		}
		return Fraction{uint64(net), uint64(total)}
	}
	// AllOrNothing (and any unknown mode, to be strict).
	if wrong == 0 && right == total {
		return Right
	}
	return Wrong
}

// TolKind says how a numeric tolerance is interpreted.
type TolKind string

const (
	// Abs: |answer - target| <= tol.
	Abs TolKind = "abs"
	// Pct: |answer - target| <= |target| * tol / 100.
	Pct TolKind = "pct"
)

// decimalRE accepts plain decimals only: optional sign, digits, optional
// fractional part. No exponents, fractions, hex, NaN or Inf, and bounded length.
var decimalRE = regexp.MustCompile(`^[+-]?[0-9]{1,18}(\.[0-9]{1,18})?$`)

// ParseDecimal parses a plain decimal string exactly (so "0.1" is exactly one
// tenth, not a binary approximation).
func ParseDecimal(s string) (*big.Rat, bool) {
	s = strings.TrimSpace(s)
	if !decimalRE.MatchString(s) {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(s)
	return r, ok
}

// NumericKey is a numeric answer key, parsed once per question.
type NumericKey struct {
	target *big.Rat
	limit  *big.Rat // maximum allowed absolute difference
}

// NewNumericKey parses the target and tolerance (decimal strings). tol must be
// non-negative.
func NewNumericKey(target, tol string, kind TolKind) (NumericKey, bool) {
	t, ok := ParseDecimal(target)
	if !ok {
		return NumericKey{}, false
	}
	tl, ok := ParseDecimal(tol)
	if !ok || tl.Sign() < 0 {
		return NumericKey{}, false
	}
	limit := new(big.Rat).Set(tl)
	switch kind {
	case Abs:
	case Pct:
		limit.Mul(new(big.Rat).Abs(t), tl)
		limit.Quo(limit, big.NewRat(100, 1))
	default:
		return NumericKey{}, false
	}
	return NumericKey{target: t, limit: limit}, true
}

// Grade grades a student's numeric answer. Unparseable input is simply wrong.
func (k NumericKey) Grade(answer string) Fraction {
	if k.target == nil {
		return Wrong
	}
	a, ok := ParseDecimal(answer)
	if !ok {
		return Wrong
	}
	diff := new(big.Rat).Sub(a, k.target)
	diff.Abs(diff)
	if diff.Cmp(k.limit) <= 0 {
		return Right
	}
	return Wrong
}
