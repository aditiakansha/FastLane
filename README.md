# FastLane

> FastLane is a lightweight real-time quiz engine where points decay by the millisecond (linear or quadratic, set by the organizer), built to run 1,000–5,000 simultaneous students with a synced clock and a live leaderboard.

**Status:** Phase 1 (repo setup) done. Phase 2 (user-flow and DB-schema review) is in progress. Phase 3 (the scoring engine, in `server/internal/scoring`) is built and tested. Nothing else is implemented yet.

---

## What it does

- **Organizer-paced, Kahoot-style rounds.** The host starts each question and everyone sees the same synced countdown.
- **Speed-weighted scoring.** A correct answer is worth the most the instant the question opens, and its value decays to zero as the timer runs out. The decay curve is **linear or quadratic**, chosen per quiz (and overridable per question).
- **Question types:** single choice, multi-select (all-or-nothing or partial marks), and numeric answers (exact or with a tolerance). Any question can carry an image.
- **Everything is configurable by the organizer:** starting points, time per question, decay curve, partial-marks mode and numeric tolerance.
- **Live leaderboard** ranked by points, then longest correct streak.
- **Questions appear on every student's own phone or laptop** (and on the host's big screen), with images preloaded so nobody is disadvantaged by slow loading.
- **Join by QR code or live code.** There are no student accounts, and students can join mid-quiz or reconnect without losing their score.
- **Admins sign in with Google**, limited to an allowlist of emails. The owner can add more admins later.
- **Reports:** per-student and per-question stats, exportable as CSV/Excel.
- **Reusable quizzes:** import from CSV, keep them in a library, run them again.

---

## How scoring works

Let

- `P` = starting points for the question (default 1000)
- `T` = time allowed for the question
- `t` = the student's response time, so `u = t / T` is the fraction of the timer used (0 = instant, 1 = last moment)

For a **correct** answer, the points are:

| Curve | Formula | Character |
|-------|---------|-----------|
| **Quadratic** (default) | `points = floor( P × (1 − u²) )` | Small penalty for answering early, steep penalty for answering late |
| **Linear** | `points = floor( P × (1 − u) )` | Same penalty per second throughout |

Wrong or missing answers score **0**. An answer whose validated time is past the timer is stored as late and scores 0.

![Scoring curves](docs/assets/scoring-curves.png)

*Left: points against time. Right: points lost in each tenth of the timer. Under the quadratic curve the loss grows from 10 points in the first tenth to 190 points in the last tenth, and that growing loss is the "penalty delay" for late answers.*

Worked example (`P = 1000`):

| Timer used | Quadratic | Linear |
|-----------:|----------:|-------:|
| 0 % | 1000 | 1000 |
| 10 % | 990 | 900 |
| 25 % | 937 | 750 |
| 50 % | 750 | 500 |
| 75 % | 437 | 250 |
| 90 % | 190 | 100 |
| 100 % | 0 | 0 |

**Optional tuning knobs** (defaults shown): `min_fraction = 0` is a floor so a correct answer is always worth at least that share of `P`, and `full_points_ms = 0` is an "instant full points" window for very fast answers. Both are borrowed from how Kahoot behaves. See [docs/SCORING.md](docs/SCORING.md).

**Multi-select partial marks.** With a correct-fraction `c` between 0 and 1, the final score is `floor( P × (1 − u²) × c )`. In *proportional* mode, `c = max(0, correctPicked − wrongPicked) / totalCorrect`. In *all-or-nothing* mode, `c` is 1 or 0.

### Ranking and streaks

The leaderboard orders players by:

1. **Total points**, highest first.
2. **Longest correct-answer streak**, longest first.
3. **Who reached that longest streak first** (earlier question, then faster).
4. **Lower total response time** across correct answers.
5. **Earlier join time**, as a last stable tie-break.

An optional **streak bonus** (off by default) can also give extra points for streaks. See [docs/SCORING.md](docs/SCORING.md) for the proposal, which is still open for review.

### How other platforms do it

| Platform | What it does |
|----------|--------------|
| **Kahoot** | Linear decay that bottoms out at **half** the points, so a slow correct answer still gets about 50%. A correct answer in under 0.5 s gets the maximum. Streak bonuses have existed as an experiment, and Kahoot also offers an accuracy mode with no speed scaling. |
| **Sendsteps** | Splits a bonus pool between speed and streaks, and is explicit that more correct answers should beat faster answers with fewer correct. |
| **KlickerUZH, AhaSlides** | Measure speed against the **first correct answer**, not against the timer. |
| **FlexiQuiz, Mentimeter** | A toggleable time bonus on top of base points. |

What we took from this, and what we didn't, is in [docs/SCORING.md](docs/SCORING.md).

---

## Architecture at a glance

- **Backend:** Go, one static binary. One goroutine per quiz room owns the live state in memory, so the hot path (answer → score → rank) never waits on a database.
- **Transport:** WebSockets, with a small versioned JSON protocol.
- **Database:** **Postgres on [Neon](https://neon.tech)** is the durable store: quizzes, sessions, players and every answer. Answers are written in batches, off the hot path.
- **Frontend:** static files hosted on your own domain. Images are served from static hosting, never through the game server.
- **Timing:** each question is sent to phones early and starts at one scheduled, synced instant. Each phone measures its own elapsed time from that instant, so slow connections aren't punished. The server clamps the claim to what's physically possible (SCORING.md §1.1).
- **Grading:** always on the server. Phones never receive the correct answer before the reveal.
- **Admin sign-in:** Google sign-in implemented in Go, with an email allowlist in the database. Students need no login.
- **Rate limits:** per player token, never per IP, because a campus Wi-Fi puts thousands of students behind a few addresses.

Design decisions and open questions: [docs/DECISIONS.md](docs/DECISIONS.md).

---

## Running it (planned)

The game server holds each live quiz in memory, so **run exactly one instance per quiz** (no autoscaling). You have four realistic ways to run it:

| Option | Cost | Best for | Main risk |
|--------|------|----------|-----------|
| **Your laptop + Cloudflare Tunnel** | Free | Development, demos, small quizzes | Laptop sleep, power, Wi-Fi/uplink. Not recommended for a 5,000-student event. |
| **AWS EC2, started only for the event** | Pay per hour of use | Real events: start it before, terminate it after | Setup time, so it will ship as a one-command script |
| **Always-on small VPS** (Lightsail, Hetzner, Oracle free tier, etc.) | Small monthly fee | Frequent quizzes | Paying while idle |
| **Container hosts** (Fly.io, Railway, Render) | Varies | Convenience | Must be pinned to a single instance, and some sleep when idle |

Serverless platforms (Lambda, Cloud Run) are a poor fit, since the design needs a long-lived process holding live state.

Step-by-step notes for each option, including the EC2 spin-up/tear-down routine and the Cloudflare Tunnel setup, are in [docs/HOSTING.md](docs/HOSTING.md). The frontend goes on your domain, with the game server on a subdomain such as `play-api.yourdomain.com`.

You'll need a Neon connection string and a Google OAuth client (ID and secret). Copy `.env.example` to `.env` and fill it in. **`.env` is git-ignored, so never commit it.**

---

## Repository layout

```
FastLane/
├── README.md
├── .gitignore
├── .env.example            # variable names only, no secrets
├── docs/
│   ├── IMPLEMENTATION_PLAN.md   # the 10 phases
│   ├── DECISIONS.md             # decisions and open questions
│   ├── SCORING.md               # the maths and the research behind it
│   ├── USER_FLOWS.md            # admin, host and student flows
│   ├── DB_SCHEMA.md             # Neon/Postgres schema (draft for review)
│   ├── HOSTING.md               # laptop, EC2, VPS, containers
│   └── assets/                  # images used by the docs
├── server/                  # Go backend
│   ├── go.mod
│   ├── cmd/fastlane/            # main entry point (empty for now)
│   ├── cmd/scorecurve/          # prints a points curve for any scoring settings
│   └── internal/
│       ├── config/  scoring/  game/  hub/  store/
│       ├── httpapi/  auth/  quizimport/  report/
├── web/                     # frontend, hosted on your domain
│   ├── student/  host/  admin/  shared/
├── db/
│   ├── migrations/
│   └── seeds/
├── loadtest/                # 5,000-client load simulator
├── deploy/
│   ├── ec2/  cloudflare-tunnel/
├── scripts/
└── samples/                 # sample quizzes and CSV import template
```

---

## Roadmap

| Phase | What | Status |
|------:|------|--------|
| 1 | Repo setup (this) | **Done** |
| 2 | Review user flows and the Neon DB schema | **In progress, your sign-off** |
| 3 | Scoring engine (pure library, heavily tested) | **Built**, awaiting your review |
| 4 | Game server core, protocol and admin Google sign-in | Planned |
| 5 | Player resilience (join, reconnect, resend) | Planned |
| 6 | Leaderboard and live updates | Planned |
| 7 | Persistence to Neon and crash recovery | Planned |
| 8 | Organizer tools and CSV import | Planned |
| 9 | Frontend (needs your design info) | Planned |
| 10 | Reports, load testing, deployment, dry run | Planned |

Details and review gates: [docs/IMPLEMENTATION_PLAN.md](docs/IMPLEMENTATION_PLAN.md).
