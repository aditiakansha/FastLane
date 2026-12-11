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
| D7 | Timing | **Client-measured** from a scheduled, synced start instant. The server clamps the claim into [real elapsed time − that player's network delay, real elapsed time] | Slow connections aren't punished, and a cheater can gain at most a fraction of a second. |
| D8 | Scoring curve | **Quadratic by default** (`P(1 − u²)`), linear selectable | Rewards early answers and penalizes late ones, as you asked. Details in SCORING.md. |
| D9 | Ranking | Points → **longest streak** → who reached it first → total time → join time | You asked for longest streak first. |
| D10 | Wrong answers | 0 points, no negative marking | Agreed earlier. |
| D11 | Partial marks | Organizer chooses per multi-select question | Agreed earlier. |
| D12 | Rate limiting | **Per player token**, never per IP | Campus Wi-Fi puts thousands of students behind a few addresses. |
| D13 | Leaderboard delivery | Top 10 plus own rank to phones. The full list goes to the host screen and on demand | Pushing 1,000 rows to 5,000 phones after every question would flood the network. |
| D14 | Images | Served from static hosting, never through the game server | Keeps game-server bandwidth for tiny messages. |
| D15 | Anti-cheat | Trust, plus these cheap guards: correct answers never sent to phones early, first answer wins, one live connection per player token, time clamping. No tab-switch detection. | You said trust is enough. The guards cost nothing. |
| D16 | Joining | QR code or live code, no student accounts, mid-joins allowed, leavers keep their score | Agreed. |
| D17 | Hosting | Frontend on your domain. Backend on **EC2 started only for the event** (or laptop with a tunnel for small runs) | See HOSTING.md. |
| D18 | Git | **You** run every git command and push. Claude only edits files in the folder | Your instruction. |
| D19 | Admin auth | **Google sign-in written in Go** (OpenID Connect), with an **allowlist** in the `admins` table. The owner is set by `OWNER_EMAIL` and can add more admins later. Students have no accounts | Your choice. Better Auth is a TypeScript library, so using it would have meant a second service next to the Go server, for one or two admins. |
| D20 | Question display | **Phones show the full question**, options and timer. The host screen shows the big-screen version too | Your choice. Works whether students are in one room or remote. |
| D21 | Question start | Two steps: **prepare** (content sent early, preloaded hidden) then a **scheduled start instant** when it appears everywhere | Image fairness: slow image loading and network delay cost nobody any time. |
| D22 | Who grades | **The server.** Phones send the answer and elapsed time, never receive the answer key before the reveal | Dev tools would otherwise expose the answers. |
| D23 | Answer storage | Memory first, then batched inserts into Neon every few hundred ms, with a **flush barrier** before each reveal. Nothing is stored in the browser except the unacknowledged answer, in memory, for Resend | The database is never on the hot path, and a crash can't lose answers students have seen results for. |
| D24 | Leaderboard | Computed **once per question** in memory (one sort, a rank array, pre-serialized top 10). Phones get top 10 plus their own rank. No per-student database query | 5,000 rank lookups are 5,000 array reads. |
| D25 | Nicknames | Normalised key, one-at-a-time processing in the room (first request wins), a partial unique index as the safety net, names stay reserved, host can release | See DB_SCHEMA.md §8. |

## Still open (each has a default until you decide)

| ID | Question | Default | Where |
|----|----------|---------|-------|
| Q1 | Streak bonus | Off | SCORING.md §8 |
| Q2 | Minimum value for a correct answer | None (0) | SCORING.md §8 |
| Q3 | Timer fixed per quiz or per question | Quiz-wide with per-question override | SCORING.md §8 |
| F1 | Name only or also roll number/email | Name only, optional switch | USER_FLOWS.md §5 |
| F2 | Leaderboard on phones | Top 10 plus own rank | USER_FLOWS.md §5 |
| F3 | Re-open a locked question | No | USER_FLOWS.md §5 |
| S1–S6 | Schema choices | See table | DB_SCHEMA.md §7 |
| N1 | Neon region (you create the project) | | Phase 2 |
| G1 | Google OAuth client (you create it in Google Cloud Console) | | Phase 2 |
