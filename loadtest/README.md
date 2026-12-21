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

## Scenarios

| Scenario | What it does | Main knobs |
|---|---|---|
| `event-page` | Spike of anonymous refreshes of one event before the war: `GET /api/events/{slug}` (cached by Nginx) and, for `PAGE_RATIO` of them, the HTML page | `RATE` (req/s, default 1000), `HOLD` (default `1m`), `EVENT_SLUG` (default: first published event), `PAGE_RATIO` (default 0.2) |

Thresholds make k6 exit non-zero when a target is missed: for `event-page`, p95 < 200 ms and < 1 % errors on the API, < 1 % errors on the page, > 95 % cache hits.
