# Load test results

> **Status: the full run has not been done yet.** The target run (10,000 VUs for 1,000 tickets on a dedicated server, with k6 on a separate machine; T9.10) needs a large temporary VPS. Everything below comes from **small runs on one laptop**: k6, the whole stack and Docker shared the same CPU. They prove the scenarios work and the correctness checks pass. They say little about the latency at 10,000 users.

## Targets

| | Target | Checked by |
|---|---|---|
| Overselling | 0 | `teardown()` of every war scenario + `verify.sh` |
| Duplicate orders / tickets | 0 | `double-click`, `webhook-replay`, `verify.sh` |
| Final stock consistent (Redis = quota − sold) | yes | `no-pay`, `verify.sh` |
| 5xx | < 1 % | `war_server_errors` threshold |
| p95 `queue/status` | < 200 ms | threshold |
| p95 order (hold) | < 500 ms | threshold |

## Local runs (2026-12-21)

**Machine:** laptop, Intel Core i7-12650H (10 cores / 16 threads), 16 GB RAM, Windows 11. Docker Desktop 28.3 with its VM limited to 16 vCPU / 7.6 GB, running both the stack (dev Compose: API, worker, web, Nginx, Postgres 18, Redis 8, Prometheus, Grafana) and k6 1.3.0. Payments: `PAYMENT_PROVIDER=mock`. The Docker network was allowlisted in the Nginx per-IP limit; the per-user limits stayed on.

| Scenario | Size | Result | Correctness | Latency |
|---|---|---|---|---|
| `war` | 2,000 VUs, 200 tickets, admission 200/s | 200 sold, 200 `PAID`, 1,800 told sold out, 25,246 requests (peak ~550 req/s) | ✅ no overselling; `verify.sh` PASS (all 11 checks + Redis stock) | `queue_status` p95 **3.1 ms**, `order_create` p95 **9.0 ms**; 0 % failed, 0 × 429 |
| `war` | 300 VUs, 100 tickets | 100 sold, 100 `PAID`, 200 sold out | ✅ | `queue_status` p95 3.7 ms, `order_create` p95 11.7 ms |
| `double-click` | 300 users × 2 simultaneous clicks | 304 × 201 (same-key replays), 296 × 409 | ✅ 0 duplicate, 0 missing orders | – |
| `webhook-replay` | 300 orders × 3 deliveries (half at once, half spaced) | 900 deliveries, all 200; 300 `PAID` | ✅ exactly 2 tickets per order, 0 duplicates | – |
| `no-pay` | 50 holds abandoned + 50 late buyers | 50 `EXPIRED`, queue `paused` → resumed, 50 late buyers `PAID` | ✅ no hold left, Redis = quota − sold | – |
| `two-events` | 400 VUs over 2 events × 60 tickets | 60/60 sold in each | ✅ 0 users leaked into the other queue | `queue_status` p95 3.2 / 3.3 ms per event |
| `event-page` | 300 req/s for 20 s | 14,658 requests | 0 % failed, **99.9 % Nginx cache hits** | API p95 1.1 ms |

After all the runs, `verify.sh` over every event in the database (11 events, 13 categories): **RESULT: PASS**.

### What the dashboard showed (2,000-VU war)

![Grafana during the 2,000-VU local war](img/local-war-2000.png)

- the queue fills to ~2,000 during the pre-queue, then drains at the admission rate
- the stock stays at 200 until the opening, then falls to 0 in ~10 s; active holds peak at ~125 and turn into `PAID` within seconds
- the queue state goes `OPEN` → `PAUSED` (stock 0, holds still active) → `SOLD_OUT` (every hold settled), as designed
- no 5xx at any point; `/orders/:id/pay` is the slowest route (p95 up to ~100 ms) because it takes a per-order lock and writes the checkout token, even with the mock provider

### What these runs do not show

- **Latency at 10,000 users**: with k6 and the stack on one machine, at a tenth of the load, the numbers above are a floor, not a forecast.
- **Midtrans**: payments were mocked. Real Snap calls add an outbound HTTP call to every `pay`.
- **Network**: no TLS and no internet between buyer and server.

## The full run (to do: T9.10)

1. A temporary VPS for the stack (planned: 4 vCPU / 8 GB, production Compose file, `PAYMENT_PROVIDER=mock`) and a separate generator (8 vCPU / 16 GB or more, k6 needs ~1–3 MB per VU) in the same region.
2. Allowlist the generator's IP in Nginx; `make seed-users N=10000 TTL=4h` on the server and copy `users.csv` to the generator.
3. Run, in order: `event-page` (`RATE=2000`), `war` (defaults: 10,000 VUs, 1,000 tickets), `double-click`, `webhook-replay`, `no-pay`, `two-events`; `verify.sh` after each.
4. Save the k6 JSON summaries (`loadtest/results/`) and Grafana screenshots, fill in the table below, write down the bottlenecks found and what was tried, then destroy both machines.

| | Stack server | Load generator |
|---|---|---|
| Provider / region | – | – |
| vCPU / RAM | – | – |

| Scenario | Requests | 5xx | p95 `queue/status` | p95 order | Correctness |
|---|---|---|---|---|---|
| `war` 10,000 VUs / 1,000 tickets | – | – | – | – | – |
