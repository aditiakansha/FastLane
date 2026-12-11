# FastLane user flows (draft for Phase 2 review)

Three kinds of people use FastLane. The diagrams render on GitHub. If a diagram doesn't render in your viewer, paste it into https://mermaid.live.

| Role | Needs an account? | What they do |
|------|-------------------|--------------|
| **Admin (organizer)** | Yes: Google sign-in, only for emails on the admin list | Builds quizzes, imports CSV, manages the library, launches sessions, reads reports |
| **Host** | Same person as the admin, for now | Runs a live session: starts questions, moves the quiz along, shows the big screen |
| **Student (participant)** | **No** | Joins with a code or QR, enters a display name, answers questions |

**Admin sign-in:** admins sign in with **Google**, implemented in the Go server itself (no separate auth service). Signing in with Google proves who someone is, but it doesn't decide who may organize quizzes. For that, the `admins` table is an **allowlist**: only emails on it get in. The first admin (the **owner**) is set through the `OWNER_EMAIL` setting. The owner can add or remove other admins later from the admin site, so more people can be given access as you go. In a session, the admin who launched it acts as the host. Co-hosting at the same time is out of scope for now.

Students need no login at all. They type the code and a display name.

---

## 1. Admin flow: build, reuse, run, review

```mermaid
flowchart TD
    A[Open admin site] --> B{Logged in?}
    B -- No --> C[Sign in with Google]
    C --> C2{Email on the admin list?}
    C2 -- No --> C3[Access denied]
    C2 -- Yes --> D
    B -- Yes --> D[Dashboard: quiz library and past sessions]
    D --> V[Owner only: add or remove admin emails]

    D --> E[Create new quiz]
    D --> F[Open existing quiz]
    D --> R[Open a past session report]

    E --> G{How to add questions?}
    G -- Manually --> H[Question editor]
    G -- Import --> I[Upload CSV]
    I --> J{Validation passed?}
    J -- No --> K[Show row-level errors] --> I
    J -- Yes --> H

    F --> H
    H --> H1[Choose type: single, multi-select, numeric]
    H1 --> H2[Add prompt, optional image, options or numeric answer and tolerance]
    H2 --> H3[Set scoring: start points, timer, linear or quadratic, partial marks]
    H3 --> H4[Preview the points curve]
    H4 --> L[Save quiz to library]

    L --> M{Run it now?}
    M -- No --> D
    M -- Yes --> N[Launch session]

    N --> O[Host flow: see section 2]
    O --> P[Session finished]
    P --> R
    R --> S[View per-student and per-question stats]
    S --> T[Export CSV or Excel]
    T --> D
    S --> U[Duplicate quiz to reuse it]
    U --> H
```

Notes:
- Editing a quiz after a session has run does not change that session's report. A session freezes its own copy of the questions and scoring when it is launched (see `session_questions` in the schema).
- Quizzes are archived, not deleted, so old reports stay readable.

---

## 2. Host flow: running a live session

```mermaid
flowchart TD
    A[Launch session from a quiz] --> B[Server creates session and a join code]
    B --> C[Lobby screen: code, QR, live player count]
    C --> D{Host presses Start?}
    D -- Not yet --> C
    D -- Yes --> E0[Prepare question N: send content early, phones preload text and images hidden]
    E0 --> E1[Short lead time, host sees how many phones are ready]
    E1 --> E[Scheduled start instant: question appears on every phone at once]

    E --> F[Timer runs, all players see the same synced countdown]
    F --> G{Timer ended or all answered?}
    G -- No --> F
    G -- Yes --> H[Lock answers]
    H --> I[Reveal correct answer and answer distribution]
    I --> J[Show leaderboard: top players]
    J --> K{More questions?}
    K -- Yes --> L{Host presses Next or Pause?}
    L -- Next --> E0
    L -- Pause --> M[Paused, players see waiting screen] --> L
    K -- No --> N[Final podium and full standings]
    N --> O[Session closed, results saved]
    O --> P[Open report or export]
```

Host controls available at any point: **pause, skip question, end quiz early, show or hide leaderboard.**

---

## 3. Student flow: join, play, recover

```mermaid
flowchart TD
    A[Open join link, scan QR, or type the code] --> B{Code valid and session open?}
    B -- No --> C[Show clear error] --> A
    B -- Yes --> D[Enter display name]
    D --> E{Name already taken?}
    E -- Yes --> F[Ask for another name] --> D
    E -- No --> G[Player created, token stored in the browser]

    G --> H{Quiz already running?}
    H -- No --> I[Lobby: wait for host to start]
    H -- Yes --> J[Mid-quiz join: score starts at 0, wait for the next question]

    I --> K0
    J --> K0[Phone receives the next question early and preloads text and images, hidden]
    K0 --> K[At the scheduled start instant the question appears: synced timer and decaying points bar]
    K --> L[Pick option, several options, or type a number]
    L --> M[Submit]
    M --> N{Server acknowledged?}
    N -- Yes --> O[Answer locked, wait for reveal]
    N -- No, time still left --> P[Show Resend answer button] --> M
    N -- No, time is up --> Q[Answer not counted]

    O --> R[Reveal: correct or wrong, points earned, streak]
    Q --> R
    R --> S[Leaderboard: top 10 and my rank]
    S --> T{More questions?}
    T -- Yes --> K0
    T -- No --> U[Final screen: my score and rank]
```

### Connection loss (can happen at any step above)

```mermaid
flowchart TD
    A[Connection drops] --> B[Client retries with growing delay plus random jitter]
    B --> C{Reconnected?}
    C -- No --> B
    C -- Yes --> D[Send stored token]
    D --> E{Token known to the server?}
    E -- Yes --> F[Server sends current state: question, time left, score, rank]
    F --> G[Player resumes in place]
    E -- No --> H[Back to join screen]
```

A student who closes the tab and rejoins on the same device gets their score back via the stored token. A student who leaves for good keeps their score on the leaderboard, ranked among everyone else.

### Name rules

Names are trimmed, compared case-insensitively and checked for look-alike or invisible characters, so `Aditya` and `aditya ` count as the same name. If two students choose the same name at the same instant, the first request the server handles gets it and the other is told immediately. Names are 2 to 20 characters. A student who left keeps their name reserved. If someone's phone dies and they need to rejoin on another device with the same name, the host can release the old name from the host console. Full mechanics: [DB_SCHEMA.md §8](DB_SCHEMA.md).

---

## 4. What happens when a student submits an answer

```mermaid
sequenceDiagram
    participant S as Student phone
    participant G as Game server (memory)
    participant W as DB writer (batched)
    participant N as Neon Postgres

    S->>G: answer {question, choice, elapsed_ms}
    G->>G: clamp the claimed time, first answer wins
    G->>G: grade and compute points
    G-->>S: ack received, correctness hidden until the reveal
    G->>W: queue answer record
    Note over G,S: The student is answered here, before any DB write
    W->>N: batched INSERT every few hundred ms
    N-->>W: ok
```

The correct answer never leaves the server before the reveal, and the phone only measures time. The scoring path never waits on the database. If Neon is slow or briefly unreachable, the writer buffers and retries, and the game keeps running. Before each question's results are revealed, the server waits for the writer to finish flushing that question's answers, so a crash can't lose an answer that students have already seen results for. This is why 5,000 students can answer in the same few seconds.

---

## 5. Decisions (flows)

| ID | Question | Status |
|----|----------|--------|
| | Should questions show on the students' own screens? | **Resolved: yes.** Phones show the full question, options and timer. The host screen shows the big-screen version too. |
| | Image fairness | **Resolved:** content is sent early and preloaded, and everyone's timer starts at the same scheduled instant (see SCORING.md §1.1). |
| F1 | Display name only, or also roll number or email? | **Default: name only**, with an optional per-session switch to also ask for a roll number or email. |
| F2 | Leaderboard on phones, or host screen only? | **Default:** top 10 plus the student's own rank on phones, the full top 1000 on the host screen and on request. |
| F3 | Allow re-opening a locked question? | **Default: no** for v1. |
| F4 | Admin password reset flow? | **Resolved: not needed.** Admins use Google sign-in. |
