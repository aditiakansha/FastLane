package scoring

import "testing"

var testCfg = Config{StartPoints: 1000, DurationMS: 20000, Decay: Quadratic}

func TestStreakBonusRules(t *testing.T) {
	off := StreakRules{}
	for s := 0; s < 10; s++ {
		if off.Bonus(s) != 0 {
			t.Fatalf("zero-value rules gave a bonus at streak %d", s)
		}
	}
	r := StreakRules{PerLevel: 50, Cap: 250}
	want := []int{0, 0, 50, 100, 150, 200, 250, 250, 250}
	for s, w := range want {
		if got := r.Bonus(s); got != w {
			t.Errorf("Bonus(%d) = %d want %d", s, got, w)
		}
	}
	uncapped := StreakRules{PerLevel: 100}
	if uncapped.Bonus(5) != 400 {
		t.Errorf("uncapped Bonus(5) = %d", uncapped.Bonus(5))
	}
}

func TestApplyStreakLifecycle(t *testing.T) {
	var s Stats
	rules := StreakRules{} // off

	// Q0, Q1, Q2 correct; Q3 wrong; Q4 correct.
	for idx := 0; idx < 3; idx++ {
		s.Apply(testCfg, rules, idx, Right, 1000)
	}
	if s.CurrentStreak != 3 || s.LongestStreak != 3 || s.LongestStreakEndIdx != 2 || s.LongestStreakEndMS != 1000 {
		t.Fatalf("after 3 correct: %+v", s)
	}
	s.Apply(testCfg, rules, 3, Wrong, 1000)
	if s.CurrentStreak != 0 || s.LongestStreak != 3 {
		t.Fatalf("after a wrong answer: %+v", s)
	}
	s.Apply(testCfg, rules, 4, Right, 500)
	if s.CurrentStreak != 1 || s.LongestStreak != 3 || s.LongestStreakEndIdx != 2 {
		t.Fatalf("a new short streak must not replace the longest: %+v", s)
	}
	if s.Answered != 5 || s.Correct != 4 {
		t.Fatalf("counts wrong: %+v", s)
	}
}

// Tying your own longest streak later does not move "when you reached it".
func TestTiedStreakKeepsEarlierMoment(t *testing.T) {
	var s Stats
	for idx := 0; idx < 2; idx++ { // streak of 2 ending at Q1
		s.Apply(testCfg, StreakRules{}, idx, Right, 3000)
	}
	s.Apply(testCfg, StreakRules{}, 2, Wrong, 0)
	for idx := 3; idx < 5; idx++ { // another streak of 2, ending at Q4
		s.Apply(testCfg, StreakRules{}, idx, Right, 100)
	}
	if s.LongestStreak != 2 || s.LongestStreakEndIdx != 1 || s.LongestStreakEndMS != 3000 {
		t.Fatalf("tie replaced the earlier streak: %+v", s)
	}
}

func TestPartialAndLateBreakStreak(t *testing.T) {
	var s Stats
	s.Apply(testCfg, StreakRules{}, 0, Right, 1000)
	r := s.Apply(testCfg, StreakRules{}, 1, Fraction{2, 3}, 1000)
	if r.Points == 0 || r.StreakAfter != 0 || s.CurrentStreak != 0 {
		t.Fatalf("partial answer should score but reset the streak: %+v %+v", r, s)
	}
	s.Apply(testCfg, StreakRules{}, 2, Right, 1000)
	r = s.Apply(testCfg, StreakRules{}, 3, Right, 20001) // late
	if !r.Late || r.Points != 0 || s.CurrentStreak != 0 {
		t.Fatalf("late answer: %+v %+v", r, s)
	}
	if s.TotalCorrectTimeMS != 2000 { // the late answer's time is not counted
		t.Fatalf("TotalCorrectTimeMS = %d", s.TotalCorrectTimeMS)
	}
}

func TestMissResetsStreak(t *testing.T) {
	var s Stats
	s.Apply(testCfg, StreakRules{}, 0, Right, 100)
	s.Apply(testCfg, StreakRules{}, 1, Right, 100)
	s.Miss()
	if s.CurrentStreak != 0 || s.LongestStreak != 2 {
		t.Fatalf("%+v", s)
	}
}

func TestApplyPointsAndBonusAccounting(t *testing.T) {
	var s Stats
	rules := StreakRules{PerLevel: 50, Cap: 100}
	r1 := s.Apply(testCfg, rules, 0, Right, 0) // 1000, streak 1, no bonus
	r2 := s.Apply(testCfg, rules, 1, Right, 0) // 1000 + 50
	r3 := s.Apply(testCfg, rules, 2, Right, 0) // 1000 + 100
	r4 := s.Apply(testCfg, rules, 3, Right, 0) // 1000 + 100 (capped)
	if r1.BonusPoints != 0 || r2.BonusPoints != 50 || r3.BonusPoints != 100 || r4.BonusPoints != 100 {
		t.Fatalf("bonuses: %d %d %d %d", r1.BonusPoints, r2.BonusPoints, r3.BonusPoints, r4.BonusPoints)
	}
	if s.TotalPoints != 4000+250 || s.BonusPoints != 250 {
		t.Fatalf("totals: %+v", s)
	}
	if r2.Points != r2.TimePoints+r2.BonusPoints {
		t.Fatal("Points != TimePoints + BonusPoints")
	}
	// A wrong answer earns no bonus even mid-streak.
	r := s.Apply(testCfg, rules, 4, Wrong, 0)
	if r.Points != 0 || r.BonusPoints != 0 {
		t.Fatalf("wrong answer earned %+v", r)
	}
}

// Scores of two different players agree with hand-computed values.
func TestRealisticScoring(t *testing.T) {
	cfg := Config{StartPoints: 1000, DurationMS: 20000, Decay: Quadratic}
	var fast, slow Stats
	// Q0: fast answers at 2 s -> 990; slow at 18 s -> 1000*(1-0.81) = 190
	fast.Apply(cfg, StreakRules{}, 0, Right, 2000)
	slow.Apply(cfg, StreakRules{}, 0, Right, 18000)
	if fast.TotalPoints != 990 || slow.TotalPoints != 190 {
		t.Fatalf("fast=%d slow=%d", fast.TotalPoints, slow.TotalPoints)
	}
}
