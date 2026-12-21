# Nginx

## Rate limit per IP

Nginx only stops floods. The real limits are per user in the API (Redis), because one IP is often many people.

| Limit | Value | Response |
|---|---|---|
| Requests | 50 per second per IP, with a burst of 200 served at once | `429` + `Retry-After: 1` |
| Open connections | 300 per IP | `429` |

**Why these numbers are high.** Mobile operators in Indonesia put many subscribers behind one public IP (CGNAT), and so do campus and office networks. During a sale, hundreds of real buyers can share one address. A buyer in the waiting room polls every 3 to 15 seconds, so one busy IP with 200 buyers sends roughly 15 to 70 requests per second. 50 per second with a burst of 200 lets that through but still stops one machine sending thousands of requests per second. Lower limits would lock out whole mobile networks during the very moment they matter.

The limit applies to every path except `/nginx-health`. `127.0.0.1` is always exempt.

API calls that hit the limit get the standard error body:

```json
{"code":"rate_limited","message":"too many requests, try again shortly"}
```

## Allowlist for load tests

During a load test all virtual users come from the load generator's IP, so that IP must skip the per-IP limit (the per-user limit in the API stays on). Add it to `rate-limit-allowlist.conf`, one address or CIDR per line:

```
203.0.113.10 1;
```

then reload Nginx:

```sh
docker compose --env-file .env -f infra/docker-compose.yml exec nginx nginx -s reload
```

Empty the file again after the test.
