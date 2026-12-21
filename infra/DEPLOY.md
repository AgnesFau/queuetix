# Deploying QueueTix

Production runs on one VPS with Docker Compose, using `infra/docker-compose.prod.yml`. It is a separate file from the development one:

- images come from GHCR (`IMAGE_REGISTRY`, `IMAGE_TAG`), so the server does not build anything
- `APP_ENV=production`, no Mailpit, real SMTP
- every secret is required: Compose stops with `required variable ... is missing` if one is empty
- only Nginx is published. Grafana listens on `127.0.0.1:3001`, and Postgres, Redis and Prometheus have no published port.
- container logs are capped at 5 × 10 MB per service

## Images

The `images` workflow builds five images on every pull request that touches `api/` or `web/` (build only, to catch a broken Dockerfile) and pushes them to GHCR on every push to `main`:

`ghcr.io/agnesfau/queuetix-{api,worker,seed,ops,web}`, tagged with the full commit SHA and `latest`.

Set `IMAGE_TAG` to a commit SHA to run exactly that commit, or to `latest`. The repository is public, so the packages can be public too and the server pulls them without logging in; for private packages run `docker login ghcr.io` on the server with a token that has `read:packages`.

## Secrets file

The server keeps its secrets in `/opt/queuetix/.env` (mode `600`, owned by the deploy user), never in git. Start from `infra/env.prod.example`:

```sh
cp infra/env.prod.example /opt/queuetix/.env
chmod 600 /opt/queuetix/.env
```

Generate the passwords and secrets with `openssl rand -base64 48` (JWT and ticket secrets need at least 32 characters). Changing `TICKET_SECRET` invalidates every QR code already sent.

## Running it

```sh
cd /opt/queuetix/app
P="docker compose --env-file /opt/queuetix/.env -f infra/docker-compose.prod.yml"

$P pull
$P run --rm migrate up
$P up -d --wait
$P run --rm seed admin
```

`seed events` adds the demo concerts.

## HTTPS

Nginx serves HTTPS with a Let's Encrypt certificate for `DOMAIN`. Port 80 only answers the ACME challenge and `/nginx-health`, and redirects the rest to HTTPS. HTTPS responses carry `Strict-Transport-Security` (one year); plain HTTP in development does not.

First time only, after DNS points to the server and ports 80/443 are open:

```sh
sh infra/scripts/init-tls.sh
```

It starts Nginx with a temporary self-signed certificate, asks Let's Encrypt for the real one through the webroot challenge, then reloads Nginx. If Let's Encrypt refuses, Nginx keeps the temporary certificate and the script says why. Use `STAGING=1 sh infra/scripts/init-tls.sh` to try the flow against the staging CA first (it has much higher rate limits).

Renewal is automatic: the `certbot` container runs `certbot renew` every 12 hours (it only renews within 30 days of expiry), and Nginx reloads its certificate every 6 hours.

The Nginx config is split so development and production share the routing: `nginx/queuetix/http.conf` (upstreams, cache, rate limits), `nginx/queuetix/server.conf` (locations), `nginx/default.conf` (development, HTTP) and `nginx/templates/default.conf.template` (production, HTTPS, filled with `DOMAIN` when Nginx starts).
