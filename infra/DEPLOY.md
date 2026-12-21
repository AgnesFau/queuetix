# Deploying QueueTix

Production runs on one VPS with Docker Compose, using `infra/docker-compose.prod.yml`. It is a separate file from the development one:

- images come from GHCR (`IMAGE_REGISTRY`, `IMAGE_TAG`), so the server does not build anything
- `APP_ENV=production`, no Mailpit, real SMTP
- every secret is required: Compose stops with `required variable ... is missing` if one is empty
- only Nginx is published. Grafana listens on `127.0.0.1:3001`, and Postgres, Redis and Prometheus have no published port.
- container logs are capped at 5 × 10 MB per service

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
