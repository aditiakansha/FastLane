package scoring

// StreakRules is the optional streak bonus (docs/SCORING.md section 6). The
// zero value means "off". From a streak of 2 upward the bonus is
// PerLevel*(streak-1), capped at Cap when Cap > 0.
//
// The "first to reach streak L" bonus from the proposal needs room-wide state,
// so it is not part of this pure package; it will live in the game server if
// you decide to keep it.
type StreakRules struct {
	PerLevel int
	Cap      int
}

// Bonus returns the bonus for a player whose current streak is streakAfter.
func (r StreakRules) Bonus(streakAfter int) int {
	if r.PerLevel <= 0 || streakAfter < 2 {
		return 0
	}
	b := r.PerLevel * (streakAfter - 1)
	if r.Cap > 0 && b > r.Cap {
		b = r.Cap
	}
	return b
}

// Stats is one player's running totals. The zero value is a fresh player.
type Stats struct {
	TotalPoints int
	BonusPoints int // the streak-bonus part of TotalPoints

	Answered int // answers that reached Apply, including late ones
	Correct  int // fully correct answers

	CurrentStreak int
	LongestStreak int
	// LongestStreakEndIdx and LongestStreakEndMS describe the moment the longest
	// streak was first reached: the question index it ended on, and the response
	// time on that question. Meaningful only when LongestStreak > 0.
	LongestStreakEndIdx int
	LongestStreakEndMS  int

	// TotalCorrectTimeMS sums response times over fully correct answers.
	TotalCorrectTimeMS int64

	// JoinSeq orders players by when they joined (lower = earlier).
	JoinSeq int64
}

// Result is what Apply computed for one answer.
type Result struct {
	TimePoints  int
	BonusPoints int
	Points      int // TimePoints + BonusPoints
	StreakAfter int
	Late        bool // validated time was past the timer
}

// Apply scores one answer for question questionIdx and updates the stats.
//
//   - usedMS is the validated time (see ClampElapsed). If it is past the
//     timer, the answer is late and scores 0.
//   - Only a fully correct answer extends the streak. A wrong, late or partial
//     answer resets it to 0.
//   - A streak that merely ties the player's longest does not replace it, so
//     "reached it first" stays with the earlier question.
func (s *Stats) Apply(cfg Config, rules StreakRules, questionIdx int, frac Fraction, usedMS int) Result {
	s.Answered++
	res := Result{}

	if !Accept(usedMS, cfg.DurationMS) {
		res.Late = true
		frac = Wrong
	}

	res.TimePoints = cfg.Points(frac, usedMS)

	if frac.Full() {
		s.Correct++
		s.CurrentStreak++
		s.TotalCorrectTimeMS += int64(usedMS)
		if s.CurrentStreak > s.LongestStreak {
			s.LongestStreak = s.CurrentStreak
			s.LongestStreakEndIdx = questionIdx
			s.LongestStreakEndMS = usedMS
		}
		res.BonusPoints = rules.Bonus(s.CurrentStreak)
	} else {
		s.CurrentStreak = 0
	}

	res.Points = res.TimePoints + res.BonusPoints
	res.StreakAfter = s.CurrentStreak
	s.TotalPoints += res.Points
	s.BonusPoints += res.BonusPoints
	return res
}

// Miss records a question the player did not answer in time. It resets the
// current streak.
func (s *Stats) Miss() { s.CurrentStreak = 0 }
