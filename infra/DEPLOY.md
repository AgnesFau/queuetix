# Deploying QueueTix

Production runs on one VPS with Docker Compose, using `infra/docker-compose.prod.yml`. It is a separate file from the development one:

- images come from GHCR (`IMAGE_REGISTRY`, `IMAGE_TAG`), so the server does not build anything
- `APP_ENV=production`, no Mailpit, real SMTP
- every secret is required: Compose stops with `required variable ... is missing` if one is empty
- only Nginx is published. Grafana listens on `127.0.0.1:3001`, and Postgres, Redis and Prometheus have no published port.
- container logs are capped at 5 × 10 MB per service

## Go-live checklist

Steps that need an account or a purchase, so they are done by hand:

1. **VPS** (T8.1): Ubuntu 24.04 LTS, 2 vCPU / 4 GB is enough for the demo. Create it with your SSH key, then run the setup below.
2. **Domain and DNS** (T8.2): an `A` record (and `AAAA` if the VPS has IPv6) for `DOMAIN` pointing to the VPS. Check with `dig +short DOMAIN` before asking for a certificate.
3. **HTTPS** (T8.3): `sh infra/scripts/init-tls.sh` once DNS resolves.
4. **Midtrans** (T8.7): in the sandbox dashboard, Settings → Configuration → Payment Notification URL = `https://DOMAIN/api/payments/webhook`. Put the sandbox server and client keys in `/opt/queuetix/.env`. Pay one order and check that it turns `PAID` (worker log, "Tiket Saya").
5. **Google login** (T8.8): in Google Cloud Console → Credentials → the OAuth client, add `https://DOMAIN/api/auth/google/callback` to the authorized redirect URIs and `https://DOMAIN` to the JavaScript origins. Put the client ID and secret in `/opt/queuetix/.env`. The production Compose file sets `GOOGLE_REDIRECT_URL` to `PUBLIC_URL` + `/api/auth/google/callback`, so `PUBLIC_URL` must be exactly `https://DOMAIN`.
6. **Deploys** (T8.6): add the GitHub secrets and `DEPLOY_ENABLED=true`, as described under "Automatic deploys".
7. **Backups** (T8.9): run `pg-restore-check.sh` once after the first night.

## Server setup

On a fresh Ubuntu or Debian server, as root:

```sh
curl -fsSLO https://raw.githubusercontent.com/AgnesFau/queuetix/main/infra/scripts/setup-vps.sh
sh setup-vps.sh deploy "$(cat deploy_key.pub)"
```

It is safe to run again. It:

- updates the system and installs Docker (from Docker's repository), git, ufw, fail2ban and unattended security upgrades
- creates the `deploy` user with only that SSH key, in the `docker` group (Docker access is root-equivalent, so guard this key), and `/opt/queuetix`
- turns off root login and password login over SSH, allowing only `deploy`
- firewall: only 22, 80 and 443 are open. Docker publishes ports past ufw, so the Compose files only publish Nginx on all interfaces; Grafana binds `127.0.0.1`.
- fail2ban bans an IP for an hour after 5 failed SSH logins

Keep the root session open and check in a new terminal that `ssh deploy@<server>` works before logging out. Then, as `deploy`:

```sh
git clone https://github.com/AgnesFau/queuetix.git /opt/queuetix/app
cp /opt/queuetix/app/infra/env.prod.example /opt/queuetix/.env
chmod 600 /opt/queuetix/.env
```

From outside, `nmap -Pn <server>` should show only 22, 80 and 443.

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

## Automatic deploys

After a push to `main`, once the `images` workflow has pushed that commit's images, the `deploy` workflow connects to the server over SSH and runs `infra/scripts/deploy.sh <sha>`:

1. check out that exact commit in `/opt/queuetix/app` (for the Compose file, Nginx config and migrations)
2. pull the images tagged with the commit SHA
3. run the migrations
4. `up -d --wait`, which recreates only the containers whose image changed
5. remove images older than a week
6. wait until `https://DOMAIN/api/healthz` answers, or fail the workflow

Deploys never run in parallel, and a deploy can also be started by hand from the Actions tab with a commit SHA (to roll back, deploy an older SHA; migrations are not rolled back).

Setup, once:

- on the server, as the deploy user: `git clone https://github.com/AgnesFau/queuetix.git /opt/queuetix/app`, and put that user's public key for GitHub Actions in `~/.ssh/authorized_keys`
- in GitHub, environment `production` with these secrets:
  - `DEPLOY_HOST`: server address
  - `DEPLOY_USER`: deploy user
  - `DEPLOY_SSH_KEY`: the private key (ed25519, used only for this)
  - `DEPLOY_KNOWN_HOSTS`: output of `ssh-keyscan -t ed25519 <host>`, checked against the server's real key. The workflow refuses unknown host keys.
- repository variable `DEPLOY_ENABLED=true`. Until it is set, the workflow is skipped, so forks and the time before the VPS exists stay green.

## Backups

The `backup` container runs `pg_dump` every night at 03:00 WIB (`BACKUP_SCHEDULE`, cron syntax, in `Asia/Jakarta`). It writes `queuetix-<UTC time>.dump` (custom format) into `BACKUP_DIR` on the host (default `/opt/queuetix/backups`) and keeps `BACKUP_KEEP_DAYS` days (default 14). A dump is only kept if `pg_restore --list` can read it.

The dumps live on the same disk as the database. Copy `BACKUP_DIR` somewhere else (object storage, another machine) if the data matters more than a demo.

```sh
$P exec backup sh /scripts/pg-backup.sh          # back up now
$P exec backup sh /scripts/pg-restore-check.sh   # test the newest dump
```

`pg-restore-check.sh` restores a dump (the newest, or the file given) into a scratch database `restore_check`, prints row counts next to the live database and drops it again. Run it after setting up the server and now and then after that: a backup that was never restored is not a backup.

Restoring for real (this replaces the live data):

```sh
$P stop api worker
$P exec backup dropdb queuetix
$P exec backup createdb queuetix
$P exec backup pg_restore --no-owner --exit-on-error -d queuetix /backups/<file>.dump
$P start api worker
```

Redis is not in the backup. After a restore, run `$P run --rm ops reconcile-fix <event>` for every published event so the live stock matches Postgres again.

## Grafana access

Grafana is at `https://DOMAIN/grafana/`, behind two logins:

1. HTTP basic auth in Nginx, so bots and scanners never reach Grafana itself
2. Grafana's own login (`GRAFANA_ADMIN_USER` / `GRAFANA_ADMIN_PASSWORD`). Sign-up and anonymous access are off.

Make the basic auth line once and paste it into `/opt/queuetix/.env` as printed (single quotes included, so Compose does not read the `$` in the hash):

```sh
printf '%s\n' 'a-long-password' | sh infra/scripts/grafana-htpasswd.sh ops
# GRAFANA_HTPASSWD='ops:$apr1$...'
```

Grafana also listens on `127.0.0.1:3001` on the server, reachable through an SSH tunnel (`ssh -L 3001:127.0.0.1:3001 <server>`, then `http://localhost:3001/grafana/`). Prometheus has no published port at all.
