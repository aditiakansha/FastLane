# FastLane user flows (draft for Phase 2 review)

Three kinds of people use FastLane. The diagrams render on GitHub. If a diagram doesn't render in your viewer, paste it into https://mermaid.live.

| Role | Needs an account? | What they do |
|------|-------------------|--------------|
| **Admin (organizer)** | Yes (login) | Builds quizzes, imports CSV, manages the library, launches sessions, reads reports |
| **Host** | Same person as the admin, for now | Runs a live session: starts questions, moves the quiz along, shows the big screen |
| **Student (participant)** | **No** | Joins with a code or QR, enters a display name, answers questions |

**Do we need an admin user?** Yes. Someone must own quizzes and be allowed to launch sessions and see reports. For v1, a single admin is enough. The database supports several (see `admins` in [DB_SCHEMA.md](DB_SCHEMA.md)). In a session the admin acts as the host. Co-hosts are out of scope for now.

---

## 1. Admin flow: build, reuse, run, review

```mermaid
flowchart TD
    A[Open admin site] --> B{Logged in?}
    B -- No --> C[Log in with email and password]
    C --> D
    B -- Yes --> D[Dashboard: quiz library and past sessions]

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
    D -- Yes --> E[Open question N]

    E --> F[Timer starts, all players see the same synced countdown]
    F --> G{Timer ended or all answered?}
    G -- No --> F
    G -- Yes --> H[Lock answers]
    H --> I[Reveal correct answer and answer distribution]
    I --> J[Show leaderboard: top players]
    J --> K{More questions?}
    K -- Yes --> L{Host presses Next or Pause?}
    L -- Next --> E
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

    I --> K
    J --> K[Question screen: synced timer and decaying points bar]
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
    T -- Yes --> K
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

---

## 4. What happens when a student submits an answer

```mermaid
sequenceDiagram
    participant S as Student phone
    participant G as Game server (memory)
    participant W as DB writer (batched)
    participant N as Neon Postgres

    S->>G: answer {question, choice, elapsed_ms}
    G->>G: validate time and first-answer-wins
    G->>G: grade and compute points
    G-->>S: ack {correct hidden until reveal, accepted}
    G->>W: queue answer record
    Note over G,S: The student is answered here, before any DB write
    W->>N: batched INSERT every few hundred ms
    N-->>W: ok
```

The scoring path never waits on the database. If Neon is slow or briefly unreachable, the writer buffers and retries. The game keeps running. This is why 5,000 students can answer in the same few seconds.

---

## 5. Open questions for you (flows)

- **F1.** Do students enter only a display name, or should the quiz also ask for a roll number or email? A real identifier (the schema has an optional `external_ref` field) makes the final report far easier to match to your records, and it prevents two people claiming the same name. Since you said trust is enough, I'd make it **optional per session**. Your call.
- **F2.** After each question, should *every* student see the leaderboard, or only the host's big screen plus each student's own rank? The first costs more bandwidth. The plan is top 10 plus own rank on phones, with the full list on request.
- **F3.** Should the host be able to *re-open* a question after it locks (for example after a mistake in the question)? It affects the schema for corrections. I'd leave it out of v1.
- **F4.** Do you want an admin "forgot password" flow, or is a single seeded admin account fine for now?
