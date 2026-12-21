# Load tests

k6 scenarios for the war-tiket target: 10,000 buyers for 1,000 tickets, with zero overselling, p95 `queue/status` < 200 ms and p95 order (hold) < 500 ms. k6 runs in Docker (`grafana/k6:1.3.0`), so nothing has to be installed besides Docker.

```sh
sh loadtest/run.sh <scenario> [extra k6 arguments]
```

Every run prints the k6 summary and writes it as JSON to `loadtest/results/` (gitignored). Add `-e K6_WEB_DASHBOARD=true -e K6_WEB_DASHBOARD_EXPORT=/loadtest/results/report.html` for an HTML report.

## Where to run

**Locally**, against the dev stack (small numbers only; k6 and the stack share one machine):

```sh
export K6_NETWORK=queuetix_default BASE_URL=http://nginx
```

**For real** (T9.10): k6 on its own machine, the stack on another, `BASE_URL=https://<domain>`. Put the generator's IP in `infra/nginx/rate-limit-allowlist.conf` (`<ip> 1;`) and reload Nginx, otherwise the per-IP limit (50 r/s) stops the test. The per-user limits in the API stay on, and the scenarios respect them.

k6 needs roughly 1–3 MB per VU: 10,000 VUs want a generator with 16 GB or more.

## Before a war scenario

The war scenarios buy tickets as real users and pay through the mock provider, so the stack under test needs:

1. `PAYMENT_PROVIDER=mock` and `MOCK_PAYMENT_KEY=<32+ characters>` for the API (restart it), and the same `MOCK_PAYMENT_KEY` for k6
2. test users: `make seed-users N=10000` writes `loadtest/users.csv` (tokens valid 2 h; `TTL=4h` for longer runs). Against a remote server, run it there and copy the file to the generator.
3. an admin account for k6 (`ADMIN_EMAIL`, `ADMIN_PASSWORD`, see `make seed-admin`): `setup()` creates a fresh event for each run, so runs never share stock
4. the worker running (it admits the queue and expires holds)

```sh
export ADMIN_EMAIL=... ADMIN_PASSWORD=... MOCK_PAYMENT_KEY=...
sh loadtest/run.sh war
```

## Scenarios

| Scenario | What it does | Main knobs |
|---|---|---|
| `war` | The main war (T9.4). `setup()` creates an event with `TICKETS` tickets opening in `OPEN_IN` s. Each VU is one user: arrives within `ARRIVAL` s (pre-queue), views the event, joins, polls the queue status at the pace the server asks (`retry_after`, at least 2 s, with jitter), orders `QUANTITY` tickets with its admission token, pays, waits 1–10 s, then the signed mock webhook settles the order. Users that hit "sold out" while holds are still pending keep waiting, like the web does. `teardown()` reads the admin stats and fails the run on overselling. | `VUS` (10000), `TICKETS` (1000), `QUANTITY` (1), `OPEN_IN` (120), `ARRIVAL` (90), `ADMISSION_RATE` (200/s), `PAY_RATIO` (1), `WAIT_LIMIT` (1200 s), `USER_OFFSET` |
| `double-click` | "Beli" clicked several times at once (T9.5). A fresh event with enough stock for everyone; each admitted user fires `CLICKS` simultaneous `POST /orders`: even VUs with the **same** `Idempotency-Key` (what the web sends), odd VUs with **different** keys (a second tab). Afterwards each user must have exactly one order for the event. | `VUS` (1000), `CLICKS` (2), `OPEN_IN` (30), `ADMISSION_RATE` (500) |
| `webhook-replay` | Each settlement notification delivered `REPEAT` times (T9.6). Every user orders `QUANTITY` tickets and pays; the same signed settlement is then sent `REPEAT` times, all at once (even VUs) or one after another 0.5–1.5 s apart (odd VUs, like Midtrans retries). Every delivery must get 200, the order must be `PAID`, and `/me/tickets` must list exactly `QUANTITY` tickets with unique codes for it. | `VUS` (1000), `REPEAT` (3), `QUANTITY` (2), `OPEN_IN` (30), `ADMISSION_RATE` (500) |
| `no-pay` | Buyers who hold and never pay (T9.7); takes about 12 minutes because holds last 10. `TICKETS` early buyers join the pre-queue, each holds one ticket and walks away, so the stock hits 0 with holds active and the queue shows `paused`. `LATE` more buyers arrive `LATE_AFTER` s after the opening and wait. When the holds expire the stock must come back, admission must resume, and the late buyers buy and pay. Each early buyer checks its order became `EXPIRED`; `teardown()` checks no hold is left and live stock = quota − sold. | `TICKETS` (200), `LATE` (= `TICKETS`), `LATE_AFTER` (30), `OPEN_IN` (30), `ADMISSION_RATE` (200), `HOLD` (600) |
| `two-events` | Two wars at the same time (T9.8). `setup()` creates events A and B with `TICKETS` each; odd VUs buy for A, even VUs for B, and every metric a VU emits carries `event:a` or `event:b`. Before and after buying, each user asks for its status in the **other** event's queue and must get `not_in_queue` (or `sold_out`, which everyone gets once that event has sold out). On the Grafana dashboard the two events appear separately (`event` label). | `VUS` (4000), `TICKETS` (400 per event), `OPEN_IN` (90), `ARRIVAL` (60), `ADMISSION_RATE` (200) |
| `event-page` | Spike of anonymous refreshes of one event before the war: `GET /api/events/{slug}` (cached by Nginx) and, for `PAGE_RATIO` of them, the HTML page | `RATE` (req/s, default 1000), `HOLD` (default `1m`), `EVENT_SLUG` (default: first published event), `PAGE_RATIO` (default 0.2) |

Thresholds make k6 exit non-zero when a target is missed. For `war`: p95 `queue_status` < 200 ms, p95 `order_create` < 500 ms, < 1 % 5xx, no 429 from the per-user limits, > 99 % checks. Custom counters (`war_joined`, `war_admitted`, `war_orders`, `war_paid`, `war_sold_out`, `war_gave_up`) and trends (`war_time_to_admission`, `war_time_to_order`, from the moment the sale opens) are in the summary. For `double-click`: `double_click_duplicate_orders` and `double_click_missing_orders` must stay 0. For `webhook-replay`: `webhook_duplicate_tickets` and `webhook_missing_tickets` must stay 0 and no webhook delivery may fail. For `no-pay`: every early order expired, the late buyers saw `paused` and then all bought (`no_pay_late_buyers_paid` = min(`LATE`, `TICKETS`)). For `two-events`: `two_events_queue_leaks` 0, p95 `queue_status` < 200 ms and paid orders > 0 in each event separately, no overselling in either. For `event-page`, p95 < 200 ms and < 1 % errors on the API, < 1 % errors on the page, > 95 % cache hits.

## After every run: verify

```sh
sh loadtest/verify.sh [event slug or id]     # make loadtest-verify [EVENT=...]
```

Run it on the machine that hosts the stack (it uses `docker compose exec` on Postgres and Redis; set `COMPOSE` for another Compose command, such as the production one). Without an event it checks every published event. Each line is PASS, FAIL or INFO, and the script exits 1 if anything fails:

| Check | Fails when |
|---|---|
| `oversell` | a category sold more than its quota |
| `sold-equals-tickets` | `sold` differs from the number of tickets issued for the category |
| `paid-orders-tickets` | a `PAID` order does not have exactly one ticket per seat bought |
| `tickets-only-for-paid` | a ticket belongs to an order that is not `PAID` |
| `duplicate-ticket-codes` | a ticket code appears twice |
| `one-pending-order` | a user has more than one `PENDING` order for an event |
| `ticket-limit` | a user holds or owns more than 4 tickets for an event |
| `duplicate-orders` | two orders share a user and an idempotency key |
| `paid-orders-have-payment` | a paid order with a price has no payment notification stored |
| `expired-holds-released` | a `PENDING` order is more than 1 minute past its deadline (the sweeper fell behind) |
| `redis-stock` | the live stock in Redis is not quota − sold − tickets in pending holds |

Once every hold has finished, `redis-stock` is exactly "Redis = quota − sold".
