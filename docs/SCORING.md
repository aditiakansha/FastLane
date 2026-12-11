# FastLane scoring

This is the full definition of how points, partial marks and rankings work. The README has the short version. Where a rule is still a proposal, it is marked **[Open]**.

## 1. Notation

| Symbol | Meaning |
|--------|---------|
| `P` | Starting points for the question (organizer-set, default 1000) |
| `T` | Time allowed, in milliseconds |
| `t` | Response time in milliseconds, measured by the phone from the question's **scheduled start instant**, then clamped by the server (see §1.1) |
| `u` | `t / T`, clamped to `[0, 1]` |
| `c` | Correctness fraction in `[0, 1]` (see §3) |
| `f` | Optional floor fraction `min_fraction`, default 0 |
| `W` | Optional full-points window `full_points_ms`, default 0 |

### 1.1 How `t` is measured and validated

1. The server sends each question to every phone **a few seconds early** (`prepare_lead_ms`, default 3 s) so text and images preload while hidden. It also announces a **scheduled start instant** in server time.
2. Each phone has estimated its offset from the server clock (a few ping/pong rounds at join, refreshed during the quiz). At the start instant the question appears on every phone at once, and `t = 0` for everyone. Because the start was announced in advance, network delay and slow image loading do not cost anyone time.
3. When a student answers, the phone reports its elapsed time. The server also knows its own elapsed time (`server_elapsed` = when the answer arrived minus the start instant). The answer necessarily spent some time travelling to the server, so the server **clamps the phone's claim**:

```
credit  = that player's measured one-way delay + a small margin, capped (default cap 1000 ms)
t_used  = clamp( t_claimed,  server_elapsed − credit,  server_elapsed )
```

   The phone can never claim more than the real elapsed time, and can never claim to have been faster than the real elapsed time minus its own network delay. A cheater could shave off at most a fraction of a second, and an honest student on a slow connection is not penalized for the delay.
4. The answer is **accepted if `t_used ≤ T`**, otherwise it is stored as `late` with 0 points.
5. The server does all the grading. **The correct answer is never sent to a phone before the reveal**, so nothing in the browser can be read to find it.

## 2. Time-decay curves

Define a decay shape `s(u)` that runs from 1 (instant) down to 0 (last moment):

- **Linear:** `s(u) = 1 − u`
- **Quadratic (default):** `s(u) = 1 − u²`

Then, for an answer with `t > W` (answers with `t ≤ W` use `u = 0`):

```
base   = P × ( f + (1 − f) × s(u) )
points = floor( base × c )
```

With the defaults (`f = 0`, `W = 0`), this reduces to the formulas in the README.

### Why the quadratic curve gives a "penalty delay"

The rate of loss is the slope of the curve:

- Linear: `−P / T`, constant.
- Quadratic: `−2·P·u / T`, which **grows in proportion to how late you are**.

Averaged over the whole timer the two curves lose points at the same rate, but the quadratic curve loses very little early and a lot late. In a 1000-point question, the first 10% of the timer costs 10 points and the last 10% costs 190 points. That is the late-answer penalty you asked for.

### A consequence to be aware of

Under the quadratic curve, the points barely differ among students who answer in the first third of the timer. Two students answering at 5% and 10% of a 20-second question get 997 and 990 points. For a *selection* quiz that has two effects:

1. **Accuracy and streaks decide more of the ranking**, because the fast tail is compressed.
2. **Ties become more likely among fast, correct students.** The tie-breaks in §5 exist for exactly this case.

If you later want the speed race at the top to matter more, the opposite curve `s(u) = (1 − u)²` is a one-line addition to the engine. It decays fast early and flattens at the end, so it would not give a late penalty. We are not building it unless you ask.

## 3. Question types and correctness fraction `c`

| Type | How `c` is computed |
|------|---------------------|
| **Single choice** | 1 if the chosen option is correct, otherwise 0 |
| **Multi-select, all-or-nothing** | 1 only if the selected set equals the correct set, otherwise 0 |
| **Multi-select, proportional** | `c = max(0, correctPicked − wrongPicked) / totalCorrect` |
| **Numeric, absolute tolerance** | 1 if `|answer − target| ≤ tol`, otherwise 0 |
| **Numeric, percent tolerance** | 1 if `|answer − target| ≤ target × tol%`, otherwise 0 |

The organizer chooses the multi-select mode and the numeric tolerance per question. A wrong answer is always 0. There is no negative marking.

## 4. Rounding rule (implementation note for Phase 3)

Floating-point maths can turn an exact `190` into `189.99999…` and floor it to 189. The engine will therefore compute with **integer arithmetic** (milliseconds and integer points), and the test suite will include exact-boundary cases such as `u = 0.9`. The table in the README uses the exact values.

## 5. Ranking and tie-breaks

Players are ordered by, in priority:

1. **Total points**, descending.
2. **Longest streak** of consecutive correct answers, descending.
3. **Who reached that longest streak first.** The one whose streak *ended* at an earlier question ranks higher. If it is the same question, the one with the smaller response time on that question ranks higher.
4. **Lower total response time** across correct answers.
5. **Earlier join time.**

A streak counts consecutive questions the player *answered correctly*. A wrong answer, a skipped question or an unanswered question resets it to 0. Partial credit on a multi-select question scores points but does **not** extend a streak, and it **resets** the streak to 0, since a streak needs consecutive fully correct answers. Late answers also reset it. Total response time (tie-break 4) sums only fully correct answers.

## 6. Streak bonus points [Open]

You asked that the person who gets a streak first be awarded more points. The tie-break in §5.3 covers "who got there first" for ranking. For *extra points*, here is a proposal, **off by default**, that you can accept, change or drop at the Phase 2 review:

- **Streak bonus:** from a streak of 2 upward, add `B × (streak − 1)` points, capped at `C`. For example `B = 50`, `C = 250`.
- **First-to-streak bonus:** for each configured milestone `L` (for example 3, 5, 10), the first `N` players to reach a streak of `L` receive an extra `X` points, with the first getting the most. This rewards reaching a streak early, not merely having it.

Both bonuses are stored separately from time-decay points in the database, so reports can show how many points came from speed and how many from streaks.

## 7. What other platforms do, and what we took

| Source | What they do | Our take |
|--------|--------------|----------|
| **Kahoot** | Points scale linearly with response time, but only down to **half** the points. A correct answer under 0.5 s bypasses the formula and gets full points. Streak bonuses appeared as an experiment (extra points that grew with the streak and were capped). It also has an accuracy mode where speed doesn't matter. | We adopted both the *floor* (`min_fraction`) and the *instant-full-points window* (`full_points_ms`) as **optional** knobs, off by default. Our default decays to 0, so speed matters more than in Kahoot. |
| **Sendsteps** | Splits a bonus pool between speed and streaks. The stated principle is that more correct answers should beat faster answers with fewer correct. | Informs the choice of `min_fraction`: a positive floor makes accuracy beat speed. We recommend you decide this at review (see Open question Q2). |
| **KlickerUZH, AhaSlides** | Speed bonus is measured relative to the *first correct answer*. | **Not adopted.** One very fast outlier (or a script) would shift everyone else's score. Measuring against the timer is predictable and matches your spec. |
| **FlexiQuiz, Mentimeter** | An optional time bonus on top of base points. | Equivalent to our floor: a base amount for being correct plus a decaying part. |

### Sources

- Kahoot support, "How points work": https://support.kahoot.com/hc/articles/115002303908
- Inside Kahoot, Answer Streak Bonus: https://medium.com/inside-kahoot/experimenting-with-answer-streaks-to-help-make-learning-awesome-3b3357e42595
- Sendsteps, how quiz scores are calculated: https://support.sendsteps.com/portal/en/kb/articles/how-are-the-scores-calculated-when-playing-a-quiz
- KlickerUZH grading logic: https://www.klicker.uzh.ch/gamification/grading_logic/
- AhaSlides quiz scoring: https://docs2.ahaslides.com/slides/quiz.md
- FlexiQuiz live scoring: https://flexiquiz.com/help/create/scoring-your-live-quiz

## 8. Decisions pending (proposed defaults)

| ID | Question | Default until you say otherwise |
|----|----------|--------------------------------|
| Q1 | Streak bonus (§6): want it, and with what numbers? | **Off.** Only the tie-break (§5.3) applies. |
| Q2 | Should a correct answer be worth a minimum share of `P`? | **No floor** (`min_fraction = 0`). A correct answer at the very last moment is worth about 0. |
| Q3 | Fixed timer per quiz, or varied per question? | The schema supports both. The editor will default to one quiz-wide timer, with a per-question override. |
