# FastLane database schema (draft for Phase 2 review)

Target: **PostgreSQL on Neon.** This is a design document. The SQL below is a draft that becomes the first migration in `db/migrations/` once you approve it. Nothing here has been run.

## 1. Principles

1. **The live game runs in memory.** The database is the durable record, not the thing the game waits on. Answers are inserted in batches, off the hot path.
2. **Every answer is stored**, with enough detail to rebuild any score and to audit disputes: what was chosen, the client-reported time, the server-measured time, the time used for scoring, and the points awarded.
3. **A session freezes its own copy of the quiz.** Editing a quiz later never changes an old report.
4. **First answer wins, enforced by the database.** A unique key on (question, player) makes retries and duplicate sends harmless.
5. **Keep personal data minimal.** For students: a display name, an optional identifier you choose to collect, and a hashed session token. For admins: their Google email and Google's stable user id. We do not store IP addresses, and we never store a password (admins sign in with Google).

## 2. Entity overview

```mermaid
erDiagram
    ADMINS ||--o{ ADMIN_SESSIONS : "signs in with"
    ADMINS ||--o{ QUIZZES : owns
    ADMINS ||--o{ SESSIONS : hosts
    QUIZZES ||--o{ QUESTIONS : contains
    QUESTIONS ||--o{ OPTIONS : has
    QUIZZES ||--o{ SESSIONS : "run as"
    SESSIONS ||--o{ SESSION_QUESTIONS : "frozen copy of"
    SESSIONS ||--o{ PLAYERS : has
    SESSIONS ||--o{ SESSION_EVENTS : logs
    SESSIONS ||--o{ STANDINGS : "snapshots after each question"
    SESSION_QUESTIONS ||--o{ ANSWERS : receives
    PLAYERS ||--o{ ANSWERS : submits
    PLAYERS ||--o{ STANDINGS : appears_in
```

Two groups of tables:

- **Authoring and access** (who may organize, and what they build and reuse): `admins` (the allowlist), `admin_sessions`, `quizzes`, `questions`, `options`.
- **Live and results** (what one run produces): `sessions`, `session_questions`, `players`, `answers`, `standings`, `session_events`.

## 3. Draft SQL

```sql
-- ---------- enums ----------
create type question_type  as enum ('single', 'multi', 'numeric');
create type decay_fn       as enum ('linear', 'quadratic');
create type partial_mode   as enum ('all_or_nothing', 'proportional');
create type tolerance_kind as enum ('abs', 'pct');
create type session_status as enum ('lobby', 'running', 'paused', 'finished', 'aborted');
create type answer_status  as enum ('accepted', 'late');

-- ---------- authoring ----------
create type admin_role as enum ('owner', 'admin');

create table admins (                      -- this table IS the allowlist of who may sign in
  id             uuid primary key default gen_random_uuid(),
  email          text not null,              -- the Google account email
  display_name   text,
  role           admin_role not null default 'admin',  -- 'owner' can add and remove admins
  google_sub     text unique,                -- Google's stable user id, filled in on first sign-in
  is_active      boolean not null default true,
  added_by       uuid references admins(id),
  created_at     timestamptz not null default now(),
  last_login_at  timestamptz
);
create unique index admins_email_key on admins (lower(email));

create table admin_sessions (              -- server-side login sessions (survive a server restart)
  id_hash     bytea primary key,           -- sha-256 of the random value held in the browser cookie
  admin_id    uuid not null references admins(id) on delete cascade,
  created_at  timestamptz not null default now(),
  expires_at  timestamptz not null,
  user_agent  text
);
create index admin_sessions_by_admin on admin_sessions (admin_id);

create table quizzes (
  id              uuid primary key default gen_random_uuid(),
  owner_id        uuid not null references admins(id),
  title           text not null,
  description     text,
  -- quiz-level scoring defaults; a question may override any of them
  start_points    integer      not null default 1000  check (start_points > 0),
  duration_ms     integer      not null default 20000 check (duration_ms between 1000 and 600000),
  decay           decay_fn     not null default 'quadratic',
  min_fraction    numeric(4,3) not null default 0     check (min_fraction >= 0 and min_fraction < 1),
  full_points_ms  integer      not null default 0     check (full_points_ms >= 0),
  streak_rules    jsonb,                              -- null = streak bonus off (see SCORING.md section 6)
  archived_at     timestamptz,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now()
);

create table questions (
  id              uuid primary key default gen_random_uuid(),
  quiz_id         uuid not null references quizzes(id) on delete cascade,
  position        integer not null check (position >= 0),
  type            question_type not null,
  prompt          text not null,
  image_url       text,
  explanation     text,                               -- shown at reveal, optional
  -- per-question overrides; null means "use the quiz default"
  duration_ms     integer check (duration_ms between 1000 and 600000),
  start_points    integer check (start_points > 0),
  decay           decay_fn,
  min_fraction    numeric(4,3) check (min_fraction >= 0 and min_fraction < 1),
  -- multi-select grading
  partial_mode    partial_mode not null default 'all_or_nothing',
  -- numeric grading
  numeric_answer  numeric,
  numeric_tol     numeric not null default 0 check (numeric_tol >= 0),
  tolerance_kind  tolerance_kind not null default 'abs',
  unique (quiz_id, position) deferrable initially deferred,
  check ((type = 'numeric') = (numeric_answer is not null))
);

create table options (
  id           uuid primary key default gen_random_uuid(),
  question_id  uuid not null references questions(id) on delete cascade,
  position     integer not null check (position >= 0),
  label        text not null,
  image_url    text,
  is_correct   boolean not null default false,
  unique (question_id, position)
);

-- ---------- live and results ----------
create table sessions (
  id                uuid primary key default gen_random_uuid(),
  quiz_id           uuid references quizzes(id) on delete set null,  -- history survives quiz removal
  host_id           uuid not null references admins(id),
  title             text not null,
  join_code         text not null,                   -- short code shown on the lobby screen
  status            session_status not null default 'lobby',
  scoring           jsonb not null,                  -- frozen quiz-level scoring and streak rules
  collect_identity  boolean not null default false,  -- ask students for roll number or email?
  prepare_lead_ms   integer not null default 3000 check (prepare_lead_ms between 1000 and 15000),
                                                     -- how far ahead each question is sent for preloading
  current_idx       integer not null default -1,     -- -1 = lobby, otherwise index of the open question
  created_at        timestamptz not null default now(),
  started_at        timestamptz,
  ended_at          timestamptz
);
-- a join code must be unique only among sessions that can still be joined
create unique index sessions_active_join_code
  on sessions (join_code) where status in ('lobby', 'running', 'paused');

create table session_questions (          -- frozen copy of each question for this run
  id                 uuid primary key default gen_random_uuid(),
  session_id         uuid not null references sessions(id) on delete cascade,
  idx                integer not null check (idx >= 0),
  source_question_id uuid references questions(id) on delete set null,
  type               question_type not null,
  prompt             text not null,
  image_url          text,
  explanation        text,
  duration_ms        integer       not null,
  start_points       integer       not null,
  decay              decay_fn      not null,
  min_fraction       numeric(4,3)  not null default 0,
  full_points_ms     integer       not null default 0,
  partial_mode       partial_mode  not null,
  numeric_answer     numeric,
  numeric_tol        numeric       not null default 0,
  tolerance_kind     tolerance_kind not null default 'abs',
  options            jsonb,         -- [{"i":0,"label":"...","image_url":null,"is_correct":true}, ...]
  prepared_at        timestamptz,   -- server clock: when the content was sent to phones to preload
  opened_at          timestamptz,   -- server clock: the scheduled start instant, t = 0 for every player
  closed_at          timestamptz,
  unique (session_id, idx)
);

create table players (
  id                    uuid primary key default gen_random_uuid(),
  session_id            uuid not null references sessions(id) on delete cascade,
  display_name          text not null,              -- exactly as the student typed it, shown on screen
  name_key              text not null,              -- normalised form used for uniqueness (see section 8)
  name_released_at      timestamptz,                -- set if the host frees this name for someone else
  token_hash            bytea not null unique,       -- sha-256 of the browser-stored session token
  external_ref          text,                         -- roll number or email, only if collect_identity
  joined_at             timestamptz not null default now(),
  joined_before_idx     integer not null default 0,  -- first question this player could answer (mid-joins)
  last_seen_at          timestamptz,
  last_rtt_ms           integer,                     -- latest measured round trip, used for the time credit
  left_at               timestamptz,                 -- informational; their score stays on the board
  -- running totals, written at checkpoints and when the session finishes
  total_points          integer not null default 0,
  bonus_points          integer not null default 0,  -- the streak-bonus part of total_points
  answered_count        integer not null default 0,
  correct_count         integer not null default 0,
  current_streak        integer not null default 0,
  longest_streak        integer not null default 0,
  longest_streak_end_idx integer,                    -- tie-break: question where the longest streak ended
  longest_streak_end_ms integer,                     -- tie-break: response time on that question
  total_correct_time_ms bigint  not null default 0,  -- tie-break: sum of response times on correct answers
  final_rank            integer
);
-- the database arbiter for nicknames: one live holder of each normalised name per session
create unique index players_unique_name on players (session_id, name_key) where name_released_at is null;
create index players_board on players (session_id, total_points desc, longest_streak desc);

create table answers (
  id                  bigint generated always as identity primary key,
  session_id          uuid not null references sessions(id) on delete cascade,
  session_question_id uuid not null references session_questions(id) on delete cascade,
  player_id           uuid not null references players(id) on delete cascade,
  status              answer_status not null default 'accepted',
  selected            smallint[],                    -- chosen option indexes (single / multi)
  numeric_value       numeric,                       -- numeric answer
  client_elapsed_ms   integer not null,              -- what the phone reported, from the scheduled start instant
  server_elapsed_ms   integer not null,              -- server receive time minus the question's opened_at
  delay_credit_ms     integer not null default 0,    -- network-delay credit allowed for this player (SCORING.md section 1)
  used_elapsed_ms     integer not null,              -- the value scoring used: the phone's claim clamped into
                                                     -- [server_elapsed - delay_credit, server_elapsed]
  received_at         timestamptz not null,
  is_correct          boolean not null,
  correct_fraction    numeric(5,4) not null default 0,  -- the "c" in SCORING.md
  time_points         integer not null default 0,
  bonus_points        integer not null default 0,
  points_awarded      integer not null default 0,    -- time_points + bonus_points
  streak_after        integer not null default 0,
  unique (session_question_id, player_id)            -- first answer wins; makes retries harmless
);
create index answers_by_player on answers (session_id, player_id);

create table standings (                  -- leaderboard snapshot after each question
  session_id     uuid not null references sessions(id) on delete cascade,
  after_idx      integer not null,
  player_id      uuid not null references players(id) on delete cascade,
  rank           integer not null,
  total_points   integer not null,
  longest_streak integer not null,
  current_streak integer not null,
  primary key (session_id, after_idx, player_id)
);
create index standings_top on standings (session_id, after_idx, rank);

create table session_events (             -- host actions and notable server events, for audit
  id          bigint generated always as identity primary key,
  session_id  uuid not null references sessions(id) on delete cascade,
  at          timestamptz not null default now(),
  actor_id    uuid references admins(id),
  type        text not null,              -- 'start', 'next', 'pause', 'resume', 'skip', 'end', ...
  payload     jsonb
);
create index session_events_by_session on session_events (session_id, at);
```

## 4. How the main flows touch the tables

| Flow | Reads | Writes |
|------|-------|--------|
| Admin signs in with Google | `admins` (is the email on the list?) | `admins.google_sub`, `admins.last_login_at`, `admin_sessions` |
| Owner adds or removes an admin | `admins` | `admins` |
| Admin builds or imports a quiz | `admins` | `quizzes`, `questions`, `options` |
| Admin launches a session | `quizzes`, `questions`, `options` | `sessions`, `session_questions` (frozen copy) |
| Student joins | `sessions`, in-memory name check | `players` (name, `name_key`, token hash) |
| Student reconnects | `players` (by `token_hash`) | `players.last_seen_at` |
| Student answers | in memory only | `answers`, batched, after the ack |
| Question ends | in memory | `session_questions.closed_at`, `standings`, `players` totals |
| Session finishes | `players`, `answers` | `sessions.status`, `players.final_rank` |
| Reports | `answers`, `players`, `session_questions`, `standings` | nothing |

## 5. Write volume and Neon notes

- A 5,000-student, 30-question quiz writes at most **150,000 answer rows**, roughly tens of megabytes. That is small. The shape of the load matters more than its size: up to ~5,000 inserts within a few seconds after each question.
- We handle that with **batched multi-row inserts** (every few hundred ms, or `COPY`), one writer, off the hot path, using `ON CONFLICT (session_question_id, player_id) DO NOTHING`.
- Use Neon's **pooled** connection string (the `-pooler` host) for the running app, and the **direct** string for migrations.
- Pick the Neon region closest to wherever the game server runs. Check Neon's current region list when you create the project. The database round trip is off the hot path, but a far-away region makes the batches slower and recovery slower.
- Neon can **scale idle compute to zero**, which makes the first query after a quiet period slow. Before a real event, send a warm-up query (the plan includes a pre-flight check for this).
- Keep the real connection string out of git. It belongs in `.env`, which is git-ignored.

## 6. Example report queries (illustration only)

Per-question statistics:

```sql
select sq.idx, sq.prompt,
       count(*)                                          as answered,
       round(100.0 * avg(a.is_correct::int), 1)          as pct_correct,
       round(avg(a.used_elapsed_ms) filter (where a.is_correct) / 1000.0, 2) as avg_correct_secs
from answers a
join session_questions sq on sq.id = a.session_question_id
where a.session_id = $1
group by sq.idx, sq.prompt
order by sq.idx;
```

Final standings in the documented tie-break order:

```sql
select final_rank, display_name, external_ref, total_points, longest_streak,
       correct_count, answered_count, total_correct_time_ms
from players
where session_id = $1
order by total_points desc, longest_streak desc,
         longest_streak_end_idx asc nulls last, longest_streak_end_ms asc nulls last,
         total_correct_time_ms asc, joined_at asc;
```

## 7. Decisions and proposed defaults (schema)

| ID | Question | Status |
|----|----------|--------|
| S1 | Keep `external_ref` (roll number or email), optional per session? | **Default: keep it.** `sessions.collect_identity` is off unless the host turns it on. |
| S2 | Keep the `standings` snapshot table? | **Default: keep it.** About 5,000 rows per question, and it makes rank history cheap to report. |
| S3 | Late answers: store with `status = 'late'` and 0 points, or drop? | **Default: store them**, for dispute handling. |
| S4 | One admin or several? | **Resolved: several.** The owner adds and removes admin emails (see `admins`). |
| S5 | Keep answers forever or purge after a period? | **Default: keep.** Only Neon storage is affected. |
| S6 | JSON columns (`streak_rules`, `sessions.scoring`) or strict columns? | **Default: JSON**, so the streak design can change without a migration. |

Change any default here and I'll update the schema before it becomes `db/migrations/0001_init.sql`.

## 8. How nicknames are enforced

1. The browser sends the name the student typed.
2. The server **normalises** it to `name_key`: trim, collapse repeated spaces, Unicode-normalise (NFKC), lowercase, and reject invisible or control characters. Length is 2 to 20 characters. So `Aditya`, `aditya` and `Aditya ` are all the same name.
3. The room's single goroutine handles join requests **one at a time**. If two students pick the same name in the same instant, whichever request the room processes first gets it. The other is told the name is taken, immediately.
4. The `players_unique_name` index is the **safety net**: even after a crash and recovery, two live players can never share a `name_key` in one session.
5. A student who left keeps their name reserved, because their score stays on the board. A different person can't take it. If a phone dies and the student needs to rejoin under the same name on another device, the host can **release** the old name (`name_released_at`), which frees the index entry.
6. Identity is the **token**, not the name. The browser keeps a random token, and the server stores only its hash (`token_hash`). A reload or reconnect with the token restores the same player.
