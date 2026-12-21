# QueueTix

Concert ticket sales platform built to stay correct and responsive during a "ticket war": **10,000 concurrent buyers** competing for limited stock, with **zero overselling**.

[![api](https://github.com/AgnesFau/queuetix/actions/workflows/api.yml/badge.svg)](https://github.com/AgnesFau/queuetix/actions/workflows/api.yml)
[![web](https://github.com/AgnesFau/queuetix/actions/workflows/web.yml/badge.svg)](https://github.com/AgnesFau/queuetix/actions/workflows/web.yml)

**Live demo:** not deployed yet. The production setup is ready (`infra/DEPLOY.md`); the link goes here once a VPS and domain exist.

## What it does

- Buyers sign in (email + password, or Google), browse concerts and join a **virtual waiting room** when the sale opens.
- The queue admits buyers at a fixed rate. An admitted buyer gets an admission token, holds up to 4 tickets for 10 minutes and pays with **Midtrans Snap**.
- Payment confirmation arrives by webhook. The order becomes `PAID`, tickets with **signed QR codes** are issued and emailed, and staff scan them at the door (`POST /tickets/validate`, a second scan is rejected).
- Admins create events and categories, publish them and watch sales live. A **Grafana** dashboard shows the war as it happens.

## Architecture

```mermaid
flowchart LR
  B[Browser] -->|HTTPS| N[Nginx<br/>TLS, per-IP limit,<br/>cache for event pages]
  N --> W[Next.js web]
  N -->|/api| A[Go API<br/>auth · event · queue ·<br/>booking · payment · ticket]
  M[Midtrans] -->|signed webhook| N
  A <-->|Lua scripts| R[(Redis<br/>queue · live stock ·<br/>holds · rate limits)]
  A <--> P[(PostgreSQL<br/>source of truth)]
  K[Go worker<br/>admit · expire holds ·<br/>reconcile · emails] <--> R
  K <--> P
  K -->|SMTP| E[Email]
  PR[Prometheus] -.scrapes.-> A & K & R & P
  G[Grafana<br/>dashboard + alerts] -.-> PR
```

A modular monolith: one API binary with a package per module (handler → service → repo), plus a worker binary for background jobs. Postgres is the source of truth. Redis carries everything that has to be fast and atomic during the spike, and every stock change in Redis goes through a Lua script.

### Buying a ticket

```mermaid
sequenceDiagram
  participant U as Buyer
  participant A as API
  participant R as Redis
  participant K as Worker
  participant P as Postgres
  participant M as Midtrans
  U->>A: POST /queue/{event}/join
  A->>R: ZADD queue (random score in the 15-min pre-queue, time after opening)
  loop every retry_after seconds
    U->>A: GET /queue/{event}/status
    A-->>U: waiting · position · estimated wait
  end
  K->>R: admit N buyers/second (admission token, 10 min)
  U->>A: POST /orders (Idempotency-Key, admission token)
  A->>R: hold.lua: check stock, 4-ticket limit, 1 pending order, write hold
  A->>P: INSERT order PENDING
  U->>A: POST /orders/{id}/pay
  A->>M: create Snap transaction (expires in 9 min)
  M->>A: POST /payments/webhook (SHA-512 signature)
  A->>P: PENDING → PAID, sold += n (CHECK sold ≤ quota), issue tickets
  A->>R: commit.lua: drop the hold, keep the stock taken
  K->>U: e-ticket email with QR codes
  Note over K,R: unpaid after 10 min: release.lua returns the stock, order EXPIRED
```

## Safeguards

| Risk | Defence |
|---|---|
| Overselling | Stock check, 4-ticket limit, one pending order and the hold record are written in **one Lua script**. Postgres keeps `CHECK (sold <= quota)` as a second wall. |
| Stock leaking when the API crashes mid-checkout | The hold record lives in Redis with an expiry; the worker sweeps expired holds. Release and commit only act while the hold exists, so running them twice is harmless. |
| Double click, retries | `Idempotency-Key` on checkout: a concurrent duplicate gets 409, a later one gets the stored response. Unique `(user_id, idempotency_key)` in Postgres. |
| Webhook delivered again or forged | SHA-512 signature and amount checked; `PENDING → PAID` is a conditional update; unique `(provider_txn_id, transaction_status)`. |
| Bots arriving first | Everyone who joins in the 15 minutes before opening gets a random place; after opening it is first come, first served. |
| Floods | A loose per-IP limit in Nginx (mobile CGNAT puts many buyers behind one IP) and strict per-user limits in Redis for join, status, order and pay. |
| Redis and Postgres disagreeing | A reconciliation job every 30 s exports the drift as a metric, and Grafana emails an alert after 1 minute. `make reconcile-fix` resyncs from Postgres with a compare-and-set, only when the drift is stable. |
| Forged tickets | QR payload signed with HMAC-SHA256; scanning marks the ticket `USED` atomically. |

## Design decisions

| Decision | Why |
|---|---|
| Ticket categories, no seat map | Keeps the focus on the hard part (concurrent stock); a seat map adds a lot of UI and little to the problem. |
| Polling, not WebSocket/SSE | The pattern big waiting rooms use: stateless, no 10k open connections, easy to cache and rate-limit, survives restarts. The server sets the interval, the client adds jitter. |
| Random pre-queue 15 min before the sale | Removes the spike at the opening second and the advantage of bots that come earliest; latecomers after the opening are still FIFO. |
| Redis for live stock, Postgres as source of truth | Redis is fast and atomic for the spike; Postgres guarantees the final data, and reconciliation covers the gap. |
| Hold record + sweeper | Stock never leaks, even if the API dies during checkout, and release needs no extra flags. |
| 10-min hold, 9-min Snap expiry | Enough time to pay without locking stock for long; the 1-minute margin makes paying after expiry very rare (and it is handled: `PAID_LATE`). |
| Reusable admission token, max 1 pending order | A failed payment doesn't send the buyer back to the queue, but nobody can hoard parallel holds. |
| Stock 0 with holds still active = paused, not sold out | Expiring holds give tickets back; closing the queue too early would leave tickets unsold. |
| Reconciliation alerts, manual fix | Auto-correcting from a snapshot taken mid-war could "fix" to the wrong number. |
| Modular monolith on one VPS | Fits 10k users, and is simpler to build, run and explain. |

## Load test

10,000 virtual buyers for 1,000 tickets, plus scenarios for an event-page refresh spike, double clicks, webhooks delivered 3×, buyers who never pay, and two wars at once. Correctness is checked automatically after every run (`loadtest/verify.sh`: overselling, duplicate orders and tickets, Redis vs Postgres).

So far the scenarios have run at small scale on one laptop (k6 and the whole stack sharing the CPU). The largest run was 2,000 buyers for 200 tickets: 200 paid, 1,800 told "sold out", **0 overselling**, 0 errors, p95 `queue/status` 3.1 ms and p95 order 9 ms, and every post-run check passed. The full 10,000-VU run on a dedicated server is still to do.

![Grafana during a local war](loadtest/img/local-war-2000.png)

How to run them: [`loadtest/README.md`](loadtest/README.md). Numbers and caveats: [`loadtest/RESULTS.md`](loadtest/RESULTS.md).

## Running it locally

Requirements: Docker, plus `make` (on Windows, run the commands from the Makefile by hand).

```sh
cp .env.example .env            # fill in the secrets it asks for
make up                         # Postgres, Redis, API, worker, web, Nginx, Mailpit, Prometheus, Grafana
make migrate-up
make seed-admin seed-events
```

| URL | What |
|---|---|
| http://localhost:8000 | the app (through Nginx) |
| http://localhost:8025 | Mailpit (e-ticket emails) |
| http://localhost:3001 | Grafana, "War Tiket" dashboard |

Payments: put Midtrans sandbox keys in `.env`, or set `PAYMENT_PROVIDER=mock` and `MOCK_PAYMENT_KEY` and pay an order with `make mock-pay ORDER=<id>`.

```sh
make test    # Go tests with -race against real Postgres and Redis, web tests
make lint    # golangci-lint, eslint
```

Production: `infra/docker-compose.prod.yml`, HTTPS with Let's Encrypt, CI builds images to GHCR, and CD deploys over SSH. All of it is in [`infra/DEPLOY.md`](infra/DEPLOY.md).

## Stack

- **API**: Go + Gin, `pgx`, `go-redis`; Prometheus metrics without a client library
- **Web**: Next.js (App Router), TypeScript, Tailwind
- **Data**: PostgreSQL 18, Redis 8
- **Payment**: Midtrans Snap (sandbox) behind a `PaymentProvider` interface, with a mock provider for load tests
- **Infra**: Docker Compose, Nginx, Prometheus, Grafana, GitHub Actions
- **Load test**: k6

## Repository layout

```
api/        Go API, worker, ops and seed commands, migrations, Lua scripts
web/        Next.js frontend
infra/      Compose files, Nginx, Prometheus, Grafana, deploy scripts
loadtest/   k6 scenarios, post-run verification, results
```
