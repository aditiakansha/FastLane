// Package scoring is FastLane's scoring engine: pure functions with no I/O,
// no clocks and no global state. It implements docs/SCORING.md.
//
// Everything that decides points is done in integer arithmetic (milliseconds,
// permille and 128-bit multiply/divide), so results are exact. There is no
// floating point anywhere in the scoring path, which means no 189.99999 -> 189
// surprises at boundaries such as 90% of the timer.
//
// The pieces:
//
//   - Config and Config.Points: time-decay curves (linear, quadratic), the
//     optional floor (MinFractionPermille) and full-points window (FullPointsMS).
//   - ClampElapsed, DelayCredit, Accept: validating the time a phone reports.
//   - GradeSingle, GradeMulti, NumericKey.Grade: correctness as an exact Fraction.
//   - Stats.Apply, StreakRules: running totals, streaks and the optional streak bonus.
//   - Compare, Sort: the leaderboard order and its tie-breaks.
package scoring
