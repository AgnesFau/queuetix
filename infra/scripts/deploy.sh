#!/bin/sh
set -eu

main() {
  if [ $# -ne 1 ] || ! printf '%s' "$1" | grep -Eq '^[0-9a-f]{40}$'; then
    echo "usage: deploy.sh <full commit sha>" >&2
    exit 2
  fi
  SHA=$1
  APP_DIR=${APP_DIR:-/opt/queuetix/app}
  ENV_FILE=${ENV_FILE:-/opt/queuetix/.env}

  cd "$APP_DIR"
  git fetch --quiet origin main
  git checkout --quiet --detach "$SHA"

  export IMAGE_TAG="$SHA"
  P="docker compose --env-file $ENV_FILE -f infra/docker-compose.prod.yml"

  echo "deploying $SHA"
  $P --profile tools pull --quiet
  $P run --rm migrate up
  $P up -d --wait --remove-orphans
  docker image prune --force --filter "until=168h" >/dev/null

  domain=$(sed -n 's/^DOMAIN=//p' "$ENV_FILE")
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    if curl -fsS --max-time 5 "https://$domain/api/healthz" >/dev/null; then
      echo "deployed $SHA, https://$domain is healthy"
      exit 0
    fi
    sleep 3
  done
  echo "deployed $SHA but https://$domain/api/healthz does not answer" >&2
  exit 1
}

main "$@"
