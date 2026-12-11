package scoring

import (
	"math/rand"
	"testing"
)

func ids(es []Entry) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.ID
	}
	return out
}

func equalIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRankingTieBreakOrder(t *testing.T) {
	base := Stats{TotalPoints: 5000, LongestStreak: 3, LongestStreakEndIdx: 4, LongestStreakEndMS: 2000, TotalCorrectTimeMS: 30000, JoinSeq: 10}

	with := func(f func(s *Stats)) Stats { s := base; f(&s); return s }

	cases := []struct {
		name         string
		better, less Stats
	}{
		{"1: more points", with(func(s *Stats) { s.TotalPoints = 5001 }), base},
		{"1 beats 2: points outrank streak", with(func(s *Stats) { s.TotalPoints = 5001; s.LongestStreak = 1 }), base},
		{"2: longer streak", with(func(s *Stats) { s.LongestStreak = 4 }), base},
		{"3a: reached the streak on an earlier question", with(func(s *Stats) { s.LongestStreakEndIdx = 3 }), base},
		{"3b: same question, faster", with(func(s *Stats) { s.LongestStreakEndMS = 1999 }), base},
		{"4: lower total correct time", with(func(s *Stats) { s.TotalCorrectTimeMS = 29999 }), base},
		{"5: joined earlier", with(func(s *Stats) { s.JoinSeq = 9 }), base},
	}
	for _, c := range cases {
		if Compare(c.better, c.less) >= 0 {
			t.Errorf("%s: better did not rank above", c.name)
		}
		if Compare(c.less, c.better) <= 0 {
			t.Errorf("%s: comparator not antisymmetric", c.name)
		}
	}
	if Compare(base, base) != 0 {
		t.Error("equal stats should compare equal")
	}
}

// With no streak at all, the end-of-streak fields are ignored (they are junk).
func TestStreakEndIgnoredWhenNoStreak(t *testing.T) {
	a := Stats{TotalPoints: 100, LongestStreak: 0, LongestStreakEndIdx: 9, LongestStreakEndMS: 9999, TotalCorrectTimeMS: 5, JoinSeq: 1}
	b := Stats{TotalPoints: 100, LongestStreak: 0, LongestStreakEndIdx: 0, LongestStreakEndMS: 0, TotalCorrectTimeMS: 5, JoinSeq: 2}
	if Compare(a, b) >= 0 {
		t.Error("garbage streak-end fields must not influence ranking")
	}
}

func TestSortOrdersAndIsDeterministic(t *testing.T) {
	es := []Entry{
		{"low", Stats{TotalPoints: 100, JoinSeq: 1}},
		{"streaky", Stats{TotalPoints: 500, LongestStreak: 5, LongestStreakEndIdx: 6, JoinSeq: 3}},
		{"quick", Stats{TotalPoints: 500, LongestStreak: 3, LongestStreakEndIdx: 2, JoinSeq: 2}},
		{"top", Stats{TotalPoints: 900, JoinSeq: 4}},
		{"clone-b", Stats{TotalPoints: 50, JoinSeq: 7}},
		{"clone-a", Stats{TotalPoints: 50, JoinSeq: 7}}, // identical stats: ID decides
	}
	want := []string{"top", "streaky", "quick", "low", "clone-a", "clone-b"}
	Sort(es)
	if got := ids(es); !equalIDs(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	// Shuffling the input never changes the output.
	rng := rand.New(rand.NewSource(3))
	for i := 0; i < 200; i++ {
		rng.Shuffle(len(es), func(a, b int) { es[a], es[b] = es[b], es[a] })
		Sort(es)
		if got := ids(es); !equalIDs(got, want) {
			t.Fatalf("shuffle %d: got %v", i, got)
		}
	}
}

// Compare must be a strict total preorder: transitive, so sorting is well defined.
func TestCompareTransitive(t *testing.T) {
	rng := rand.New(rand.NewSource(4))
	gen := func() Stats {
		s := Stats{
			TotalPoints:        rng.Intn(3),
			LongestStreak:      rng.Intn(3),
			TotalCorrectTimeMS: int64(rng.Intn(3)),
			JoinSeq:            int64(rng.Intn(3)),
		}
		if s.LongestStreak > 0 {
			s.LongestStreakEndIdx = rng.Intn(3)
			s.LongestStreakEndMS = rng.Intn(3)
		}
		return s
	}
	for i := 0; i < 200_000; i++ {
		a, b, c := gen(), gen(), gen()
		if Compare(a, b) <= 0 && Compare(b, c) <= 0 && Compare(a, c) > 0 {
			t.Fatalf("not transitive: %+v %+v %+v", a, b, c)
		}
		if (Compare(a, b) < 0) != (Compare(b, a) > 0) {
			t.Fatalf("not antisymmetric: %+v %+v", a, b)
		}
	}
}

func TestSortFiveThousand(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	es := make([]Entry, 5000)
	for i := range es {
		es[i] = Entry{ID: string(rune('a'+i%26)) + string(rune('0'+i%10)), Stats: Stats{
			TotalPoints: rng.Intn(20000), LongestStreak: rng.Intn(8), JoinSeq: int64(i),
		}}
	}
	Sort(es)
	for i := 1; i < len(es); i++ {
		if Compare(es[i-1].Stats, es[i].Stats) > 0 {
			t.Fatalf("out of order at %d", i)
		}
	}
}

func BenchmarkSort5000(b *testing.B) {
	rng := rand.New(rand.NewSource(6))
	src := make([]Entry, 5000)
	for i := range src {
		src[i] = Entry{ID: string(rune(i)), Stats: Stats{TotalPoints: rng.Intn(20000), LongestStreak: rng.Intn(8), JoinSeq: int64(i)}}
	}
	es := make([]Entry, len(src))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		copy(es, src)
		Sort(es)
	}
}
