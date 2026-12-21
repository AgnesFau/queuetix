#!/bin/sh
set -eu

ENV_FILE=${ENV_FILE:-/opt/queuetix/.env}
COMPOSE="docker compose --env-file $ENV_FILE -f $(dirname "$0")/../docker-compose.prod.yml"

DOMAIN=$(sed -n 's/^DOMAIN=//p' "$ENV_FILE")
ACME_EMAIL=$(sed -n 's/^ACME_EMAIL=//p' "$ENV_FILE")
STAGING=${STAGING:-0}

if [ -z "$DOMAIN" ] || [ -z "$ACME_EMAIL" ]; then
  echo "set DOMAIN and ACME_EMAIL in $ENV_FILE" >&2
  exit 1
fi

live=/etc/letsencrypt/live/$DOMAIN

if $COMPOSE run --rm --no-deps --entrypoint test certbot -f "/etc/letsencrypt/renewal/$DOMAIN.conf"; then
  echo "certificate for $DOMAIN already issued, certbot renews it by itself"
  exit 0
fi

make_temporary_cert() {
  $COMPOSE run --rm --no-deps --entrypoint sh certbot -c "
    mkdir -p $live &&
    openssl req -x509 -nodes -newkey rsa:2048 -days 1 \
      -keyout $live/privkey.pem -out $live/fullchain.pem -subj /CN=$DOMAIN 2>/dev/null"
}

echo "creating a temporary self-signed certificate so nginx can start"
make_temporary_cert

$COMPOSE up -d --wait nginx

echo "requesting the certificate from Let's Encrypt"
$COMPOSE run --rm --no-deps --entrypoint sh certbot -c "
  rm -r $live /etc/letsencrypt/archive/$DOMAIN /etc/letsencrypt/renewal/$DOMAIN.conf 2>/dev/null; true"

staging_flag=""
if [ "$STAGING" = "1" ]; then
  staging_flag="--staging"
fi
if ! $COMPOSE run --rm --no-deps certbot certonly --webroot -w /var/www/certbot \
  -d "$DOMAIN" --email "$ACME_EMAIL" --agree-tos --no-eff-email --non-interactive $staging_flag; then
  make_temporary_cert
  echo "Let's Encrypt refused the request; nginx keeps the temporary certificate. Check that $DOMAIN points to this server and ports 80/443 are open, then run this again." >&2
  exit 1
fi

$COMPOSE exec nginx nginx -s reload
echo "https://$DOMAIN is ready"
