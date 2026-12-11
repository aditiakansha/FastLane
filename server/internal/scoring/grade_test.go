package scoring

import "testing"

func TestGradeSingle(t *testing.T) {
	cases := []struct {
		sel  []int
		want Fraction
	}{
		{[]int{2}, Right},
		{[]int{1}, Wrong},
		{[]int{}, Wrong},
		{nil, Wrong},
		{[]int{2, 2}, Wrong}, // more than one selection is not a valid single answer
		{[]int{1, 2}, Wrong},
	}
	for _, c := range cases {
		if got := GradeSingle(c.sel, 2); got != c.want {
			t.Errorf("GradeSingle(%v) = %v, want %v", c.sel, got, c.want)
		}
	}
}

func TestGradeMulti(t *testing.T) {
	correct := []int{0, 2, 3}
	cases := []struct {
		name string
		sel  []int
		mode PartialMode
		want Fraction
	}{
		{"all-or-nothing exact", []int{3, 0, 2}, AllOrNothing, Right},
		{"all-or-nothing missing one", []int{0, 2}, AllOrNothing, Wrong},
		{"all-or-nothing extra wrong", []int{0, 2, 3, 1}, AllOrNothing, Wrong},
		{"all-or-nothing empty", nil, AllOrNothing, Wrong},
		{"proportional exact", []int{0, 2, 3}, Proportional, Fraction{3, 3}},
		{"proportional two of three", []int{0, 2}, Proportional, Fraction{2, 3}},
		{"proportional one wrong cancels one right", []int{0, 2, 1}, Proportional, Fraction{1, 3}},
		{"proportional more wrong than right floors at 0", []int{0, 1, 4}, Proportional, Wrong},
		{"proportional only wrong", []int{1}, Proportional, Wrong},
		{"duplicates count once", []int{0, 0, 0}, Proportional, Fraction{1, 3}},
		{"out-of-range index is just wrong", []int{0, 2, 3, 99}, Proportional, Fraction{2, 3}},
		{"negative index is wrong", []int{-1}, Proportional, Wrong},
		{"proportional full set via extra duplicates", []int{0, 2, 3, 3, 2}, Proportional, Fraction{3, 3}},
	}
	for _, c := range cases {
		got := GradeMulti(c.sel, correct, c.mode)
		if got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
	// A proportional answer that is complete counts as a full answer (streaks).
	if !GradeMulti([]int{0, 2, 3}, correct, Proportional).Full() {
		t.Error("complete proportional answer should be Full")
	}
	// Question with no correct options is invalid: nobody scores.
	if got := GradeMulti([]int{0}, nil, Proportional); got != Wrong {
		t.Errorf("no-correct question scored %v", got)
	}
	// Duplicate entries in the answer key collapse.
	if got := GradeMulti([]int{1}, []int{1, 1}, AllOrNothing); got != Right {
		t.Errorf("duplicate key entries: got %v", got)
	}
}

func TestParseDecimal(t *testing.T) {
	good := []string{"0", "42", "-3.5", "+7", "0.10", " 12.5 ", "123456789012345678", "0.000000000000000001"}
	for _, s := range good {
		if _, ok := ParseDecimal(s); !ok {
			t.Errorf("rejected %q", s)
		}
	}
	bad := []string{"", " ", "1e3", "1/2", "0x10", "NaN", "Inf", "1.", ".5", "--1", "1,5", "1 2", "abc",
		"1234567890123456789", "1.1234567890123456789", "١٢٣"}
	for _, s := range bad {
		if _, ok := ParseDecimal(s); ok {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestNumericAbs(t *testing.T) {
	k, ok := NewNumericKey("3.14", "0.01", Abs)
	if !ok {
		t.Fatal("key rejected")
	}
	cases := []struct {
		ans  string
		want Fraction
	}{
		{"3.14", Right},
		{"3.15", Right}, // exactly on the boundary: exact arithmetic, no float fuzz
		{"3.13", Right},
		{"3.1500", Right},
		{"3.16", Wrong},
		{"3.12", Wrong},
		{"abc", Wrong},
		{"", Wrong},
		{"1e1", Wrong},
	}
	for _, c := range cases {
		if got := k.Grade(c.ans); got != c.want {
			t.Errorf("Grade(%q) = %v want %v", c.ans, got, c.want)
		}
	}
}

// The classic floating-point trap: 0.1 + 0.2 != 0.3 in binary floats.
func TestNumericExactDecimals(t *testing.T) {
	k, _ := NewNumericKey("0.3", "0", Abs)
	if k.Grade("0.3") != Right || k.Grade("0.30") != Right {
		t.Error("exact match failed")
	}
	k2, _ := NewNumericKey("0.1", "0.2", Abs)
	if k2.Grade("0.3") != Right { // |0.3-0.1| == 0.2 exactly, on the boundary
		t.Error("boundary case failed")
	}
}

func TestNumericPct(t *testing.T) {
	k, ok := NewNumericKey("200", "5", Pct) // within 10 of 200
	if !ok {
		t.Fatal("key rejected")
	}
	cases := []struct {
		ans  string
		want Fraction
	}{
		{"200", Right}, {"210", Right}, {"190", Right}, {"210.01", Wrong}, {"189.99", Wrong},
	}
	for _, c := range cases {
		if got := k.Grade(c.ans); got != c.want {
			t.Errorf("Grade(%q) = %v want %v", c.ans, got, c.want)
		}
	}
	// Negative target: tolerance uses |target|.
	kn, _ := NewNumericKey("-200", "5", Pct)
	if kn.Grade("-209") != Right || kn.Grade("-211") != Wrong {
		t.Error("negative target pct tolerance wrong")
	}
	// Zero target with percent tolerance means exact zero only.
	kz, _ := NewNumericKey("0", "50", Pct)
	if kz.Grade("0") != Right || kz.Grade("0.001") != Wrong {
		t.Error("zero target pct wrong")
	}
}

func TestNumericKeyRejectsBadInput(t *testing.T) {
	if _, ok := NewNumericKey("x", "0", Abs); ok {
		t.Error("bad target accepted")
	}
	if _, ok := NewNumericKey("1", "-1", Abs); ok {
		t.Error("negative tolerance accepted")
	}
	if _, ok := NewNumericKey("1", "0", "weird"); ok {
		t.Error("unknown tolerance kind accepted")
	}
	var zero NumericKey
	if zero.Grade("1") != Wrong {
		t.Error("zero-value key should grade everything wrong")
	}
}
