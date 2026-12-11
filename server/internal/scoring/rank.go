package scoring

import (
	"cmp"
	"slices"
)

// Entry is one player on the leaderboard.
type Entry struct {
	ID    string
	Stats Stats
}

// Compare orders two players for the leaderboard. It returns a negative number
// if a ranks above b, positive if b ranks above a. The order (docs/SCORING.md
// section 5):
//
//  1. total points, higher first
//  2. longest streak, longer first
//  3. who reached that longest streak first: the earlier question, then the
//     smaller response time on it
//  4. lower total response time across fully correct answers
//  5. earlier join
func Compare(a, b Stats) int {
	if c := cmp.Compare(b.TotalPoints, a.TotalPoints); c != 0 {
		return c
	}
	if c := cmp.Compare(b.LongestStreak, a.LongestStreak); c != 0 {
		return c
	}
	if a.LongestStreak > 0 { // equal here, so b's is too
		if c := cmp.Compare(a.LongestStreakEndIdx, b.LongestStreakEndIdx); c != 0 {
			return c
		}
		if c := cmp.Compare(a.LongestStreakEndMS, b.LongestStreakEndMS); c != 0 {
			return c
		}
	}
	if c := cmp.Compare(a.TotalCorrectTimeMS, b.TotalCorrectTimeMS); c != 0 {
		return c
	}
	return cmp.Compare(a.JoinSeq, b.JoinSeq)
}

// Sort orders entries best-first, in place. Ties on every Stats field are
// broken by ID so the result is fully deterministic. A player's rank is their
// index + 1.
func Sort(entries []Entry) {
	slices.SortFunc(entries, func(a, b Entry) int {
		if c := Compare(a.Stats, b.Stats); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
}
