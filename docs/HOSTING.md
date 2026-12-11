# Hosting FastLane

Two things are hosted, and they are independent:

| Part | Where | Notes |
|------|-------|-------|
| **Frontend** (static files) | Your own domain, for example `quiz.yourdomain.com` | No special requirements. Any static host works. |
| **Game server** (Go) | Your laptop, EC2, a small VPS, or a container host | The part this document is about. Put it on a subdomain, for example `play-api.yourdomain.com`. |
| **Database** | Neon (managed Postgres) | Already hosted, nothing to run yourself. |

Everything below is **planned**. The scripts it mentions will be written in Phase 10. Prices and free-tier terms change, so check each provider's current pricing page before relying on a number.

## Rules that apply to every option

1. **Run one instance.** Live quiz state is in memory, so two instances would split a quiz in half.
2. **Use HTTPS/WSS.** Browsers refuse a secure page connecting to an insecure WebSocket. Every option below provides TLS one way or another.
3. **Set the allowed origin** to your frontend's domain so only your site can open game connections.
4. **Raise the open-file limit** on the host. Each connected student is a socket, so 5,000 players need comfortably more than the usual default (the install notes will say what to set).
5. **Keep the server and Neon in nearby regions.** The hot path doesn't touch the database, but batch writes and crash recovery do.
6. **Before an event**, run the pre-flight check: it wakes Neon, checks the database connection and confirms the open-file limit.
7. **Google sign-in needs a stable HTTPS address.** The callback (`https://play-api.yourdomain.com/auth/google/callback`) is registered once in Google Cloud Console. When you launch a fresh EC2 instance for an event, you just point the same DNS name at it, so nothing in Google's console changes. Admin login sessions live in Neon, so replacing the server doesn't invalidate them. With a laptop and tunnel, register the tunnel's hostname instead.

---

## Option A: your laptop plus Cloudflare Tunnel

**Cost:** free. **Best for:** development, demos, small quizzes.

How it works: the server runs on your laptop and a small program (`cloudflared`) opens an outbound connection to Cloudflare, which gives you a public HTTPS/WSS address. You open no ports and need no public IP.

Setup outline:

1. Your domain's DNS must be managed by Cloudflare to use a named tunnel on a subdomain (the free plan is enough). If your domain's DNS is elsewhere, a quick tunnel with a random temporary address works for testing but is not suitable for a real event.
2. Install `cloudflared`, create a tunnel, point `play-api.yourdomain.com` at `localhost:<server port>`.
3. Start the game server, then the tunnel.
4. On a Mac, keep the laptop awake with `caffeinate`, stay plugged in, and prefer wired Ethernet.

Risks: the laptop sleeping or losing power, your uplink bandwidth, one person's machine as a single point of failure, and your own network's quality. For a 5,000-student event it's a gamble. For 50 people it's fine.

## Option B: AWS EC2, started only for the event (recommended for real events)

**Cost:** you pay for the hours the instance is running, plus a small amount for the disk and a fixed IP while they exist. **Best for:** occasional large events.

The idea: nothing runs between events. Before a quiz you launch an instance, deploy the server, run the event, then **terminate** it.

Setup outline:

1. **Region:** pick the AWS region nearest your students (for India, Mumbai, `ap-south-1`).
2. **Instance:** a small general-purpose instance is enough, because 5,000 sockets and ~1,000 messages per second is light work for Go. The load test in Phase 10 gives us the actual size to use.
3. **Network:** a security group allowing inbound 80 and 443 only (plus SSH from your IP only). An Elastic IP gives a stable address for DNS.
4. **TLS:** a small reverse proxy such as Caddy in front of the Go server fetches and renews a certificate automatically.
5. **Deploy:** cross-compile the Go binary on your laptop for the instance's CPU, copy it up, and run it as a `systemd` service. `.env` holds the Neon connection string. It is never committed.
6. **DNS:** an `A` record for `play-api.yourdomain.com` to the Elastic IP.
7. **After the event:** export the reports, stop and **terminate** the instance, and release the Elastic IP (an unattached one still costs money).

Phase 10 packages this as a one-command "up" and "down" routine. Check the free-tier terms on your AWS account, as they depend on the account's age and plan.

## Option C: an always-on small VPS

**Cost:** a small monthly fee. **Best for:** running quizzes often.

Examples: AWS Lightsail, Hetzner, DigitalOcean, or Oracle Cloud's free-tier ARM machines where available. The setup is the same as Option B, but you leave it running. The trade-off is paying while it idles.

## Option D: container hosts (Fly.io, Railway, Render and similar)

**Cost:** varies. **Best for:** convenience.

These deploy a container with little setup and handle TLS for you. Watch for: platforms that sleep idle apps (a cold start during a quiz would be a disaster), any default autoscaling (must be pinned to **one instance**), and any idle-connection timeouts on WebSockets. We'd need a Dockerfile, which we are deliberately not adding yet.

## Not recommended: serverless

AWS Lambda and Google Cloud Run are designed for short, stateless requests that can run on many instances at once. FastLane needs a long-lived process holding one quiz's live state, so they are a poor fit.

---

## Which one when

| Situation | Use |
|-----------|-----|
| Developing and testing | Option A, or just `localhost` |
| A demo for a handful of people | Option A |
| A real event with hundreds to thousands of students | **Option B** |
| Running quizzes every week | Option C |

## Cross-origin setup (frontend on your domain, server elsewhere)

- The frontend loads from `https://quiz.yourdomain.com` and opens its WebSocket to `wss://play-api.yourdomain.com`.
- The server's `ALLOWED_ORIGINS` setting must list the frontend's origin.
- The admin login cookie is set for the shared parent domain (`COOKIE_DOMAIN=.yourdomain.com`), so the frontend and the API see the same login. This works because both are subdomains of your domain.
- Images are served from static hosting (your domain or a CDN), never through the game server.
