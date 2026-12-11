# FastLane implementation plan

Ten phases. Each ends with a **review gate**: nothing in the next phase starts until you approve the current one. You push to git yourself. Claude never does.

| # | Phase | Status |
|--:|-------|--------|
| 1 | Repo setup | **Done** |
| 2 | Review user flows and Neon DB schema | **Next, awaiting your review** |
| 3 | Scoring engine | Planned |
| 4 | Game server core and protocol | Planned |
| 5 | Player resilience | Planned |
| 6 | Leaderboard and live updates | Planned |
| 7 | Persistence to Neon and crash recovery | Planned |
| 8 | Organizer tools and CSV import | Planned |
| 9 | Frontend | Planned (needs your design info) |
| 10 | Reports, load test, deployment, dry run | Planned |

---

## Phase 1: Repo setup (done)

**Delivered:** folder structure with no code, `README.md` (scoring maths, hosting options, layout), `.gitignore`, `.env.example` (names only), and the docs in `docs/`. No Docker, no CI, no application code.

**Gate:** you push it to git.

## Phase 2: Review user flows and Neon DB schema

**Goal:** agree on *what we're building* and *how data is stored* before any code exists.

- You review [USER_FLOWS.md](USER_FLOWS.md) (admin, host, student) and answer F1–F4.
- You review [DB_SCHEMA.md](DB_SCHEMA.md) and answer S1–S6.
- You review [SCORING.md](SCORING.md) and answer Q1–Q3.
- You create the Neon project and tell me the **region**. Do not paste the connection string into chat. It goes only into your local `.env`.
- Outcome: a final schema, which becomes `db/migrations/0001_init.sql`.

**Gate:** you approve flows, schema and scoring rules.

## Phase 3: Scoring engine

**Goal:** the part that must never be wrong, built and proven first, as a pure library with no I/O.

- `server/internal/scoring`: linear and quadratic decay, `min_fraction`, `full_points_ms`, integer-only arithmetic (no float rounding surprises).
- Grading for single, multi-select (both partial modes) and numeric (absolute and percent tolerance).
- Streak tracking, optional streak bonus, and the ranking comparator (points → longest streak → who reached it first → total time → join time).
- Table-driven tests plus property tests (never negative, never increases with time, never above `P`, exact boundary values such as 90% of the timer).
- A small tool that prints a curve for chosen settings, so an organizer can see what they configured.

**Gate:** you review the curves and edge-case tests.

## Phase 4: Game server core and protocol

**Goal:** one room plays a whole quiz end to end with simulated clients.

- WebSocket server. One goroutine owns each room's state, so there are no locks on the hot path.
- Session state machine: `lobby → question → locked → reveal → leaderboard → … → finished`, driven by the host.
- Versioned JSON message protocol, documented in `docs/PROTOCOL.md`.
- Clock-sync handshake, and server-side validation of reported response times.

**Gate:** a test client plays a 10-question quiz and the scores match the scoring engine's expectations.

## Phase 5: Player resilience

**Goal:** students can join, drop and come back without losing anything.

- Join by code and QR. Display-name rules and duplicate handling.
- Session tokens, auto-reconnect with exponential backoff and jitter, resume in place.
- Idempotent answers, acknowledgements and the **Resend answer** path.
- Mid-quiz joins, and leavers keep their score.
- Rate limiting per player token, with only a very high per-IP flood guard.

**Gate:** chaos tests (dropped connections, duplicate sends, reordered messages) pass.

## Phase 6: Leaderboard and live updates

**Goal:** correct ranks for 5,000 players, cheaply.

- Ranking recomputed once per question, not once per answer.
- Delivery: top 10 plus own rank to every phone, and the full list to the host screen and on demand to phones (paged, pre-serialized, compressed).
- Benchmark at 5,000 simulated players.

**Gate:** leaderboard computation and delivery stay inside the latency budget we agree on.

## Phase 7: Persistence to Neon and crash recovery

**Goal:** a crash mid-quiz is a hiccup, not a disaster.

- Apply the migration. Add the batched answer writer and the standings and totals checkpoints.
- If the database is slow or unreachable, the game continues and the writer buffers and retries.
- Rebuild a room from the database after a restart, and a "resume session" action for the host.
- Pre-flight check that wakes Neon before an event.

**Gate:** `kill -9` mid-question, restart, and the quiz resumes with correct scores.

## Phase 8: Organizer tools and CSV import

**Goal:** organizers build and reuse quizzes without touching code.

- Admin login (single admin to start).
- Question editor: all types, images, per-question overrides, live curve preview.
- CSV import with a documented template and row-level error messages.
- Quiz library: duplicate, archive, reuse. Launch a session from a quiz.

**Gate:** you import a real question set and launch a session from it.

## Phase 9: Frontend

**Goal:** the product people actually see. **Your design info plugs in here.**

- Student UI: mobile-first, small bundle, fast first paint, a large timer and a points-decay bar.
- Host big-screen view: question, answer count, countdown, leaderboard, QR and code.
- Admin UI for Phase 8's tools.
- Static build for your domain.

**Gate:** design review against your design info, and a test on a low-end phone.

## Phase 10: Reports, load test, deployment and dry run

**Goal:** confidence before a real event.

- Reports: per-student and per-question stats, CSV and Excel export, an on-screen view.
- A load tester that simulates 5,000 clients answering in bursts, reconnect storms and slow connections, reporting latency percentiles and memory use.
- OS tuning (open-file limits and similar) and profiling.
- Deployment scripts for the EC2 spin-up/tear-down routine and the laptop-plus-tunnel route ([HOSTING.md](HOSTING.md)), a monitoring page and a runbook.
- A dry run with a few hundred volunteers on a real network.

**Gate:** load-test numbers meet the targets and the runbook has been rehearsed.

---

*Phase 10 is the heaviest. If it grows, I'll propose splitting it into "reports" and "load test and deploy" at the Phase 9 review.*
