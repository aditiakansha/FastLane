# FastLane decisions and open questions

A running log. Change a decision here when we change it in practice.

## Decided

| # | Topic | Decision | Reason |
|---|-------|----------|--------|
| D1 | Backend language | **Go**, single static binary | Goroutines make thousands of sockets cheap, and one binary is easy to deploy. It also suits your goal of learning Go. |
| D2 | WebSocket library | A mainstream one (`coder/websocket` or gorilla), **not** epoll-level libraries (nbio, gobwas, gnet) | Those are built for around a million connections. At 5,000 they add complexity for no benefit. |
| D3 | Live state | **In memory**, one process, one goroutine per room | Fastest possible hot path. A network hop to a cache would only slow it. |
| D4 | Durable store | **Postgres on Neon** (changed from the earlier SQLite idea) | Your choice. It gives a hosted database, so reports and history live off the machine. |
| D5 | Instances | **Exactly one game-server instance per quiz** | Live state is in memory. Autoscaling would split a quiz across processes. |
| D6 | Pacing | **Organizer-paced, Kahoot-style** | You confirmed it. |
| D7 | Timing | **Client-measured** elapsed time, validated by the server | So slow connections aren't punished. The server rejects impossible values. |
| D8 | Scoring curve | **Quadratic by default** (`P(1 − u²)`), linear selectable | Rewards early answers and penalizes late ones, as you asked. Details in SCORING.md. |
| D9 | Ranking | Points → **longest streak** → who reached it first → total time → join time | You asked for longest streak first. |
| D10 | Wrong answers | 0 points, no negative marking | Agreed earlier. |
| D11 | Partial marks | Organizer chooses per multi-select question | Agreed earlier. |
| D12 | Rate limiting | **Per player token**, never per IP | Campus Wi-Fi puts thousands of students behind a few addresses. |
| D13 | Leaderboard delivery | Top 10 plus own rank to phones. The full list goes to the host screen and on demand | Pushing 1,000 rows to 5,000 phones after every question would flood the network. |
| D14 | Images | Served from static hosting, never through the game server | Keeps game-server bandwidth for tiny messages. |
| D15 | Anti-cheat | None beyond trust | You confirmed it. |
| D16 | Joining | QR code or live code, no student accounts, mid-joins allowed, leavers keep their score | Agreed. |
| D17 | Hosting | Frontend on your domain. Backend on **EC2 started only for the event** (or laptop with a tunnel for small runs) | See HOSTING.md. |
| D18 | Git | **You** run every git command and push. Claude only edits files in the folder | Your instruction. |

## Open questions (collected from the other docs)

| ID | Question | Where |
|----|----------|-------|
| Q1 | Streak bonus: want it? Use the proposed numbers? | SCORING.md §6 |
| Q2 | Should any correct answer be worth a minimum share of `P` (`min_fraction`)? | SCORING.md §8 |
| Q3 | Fixed timer per quiz, or varied per question? | SCORING.md §8 |
| F1 | Display name only, or also roll number or email (optional per session)? | USER_FLOWS.md §5 |
| F2 | Leaderboard on phones or host screen only? | USER_FLOWS.md §5 |
| F3 | Allow re-opening a locked question? | USER_FLOWS.md §5 |
| F4 | Admin password reset flow needed? | USER_FLOWS.md §5 |
| S1–S6 | Schema choices (identifier field, standings table, late answers, admins, retention, JSON vs columns) | DB_SCHEMA.md §7 |
| N1 | Neon region (you create the project, so tell me the region it's in) | Phase 2 |
