#!/bin/sh
set -eu

root=$(cd "$(dirname "$0")/.." && pwd)
compose=${COMPOSE:-docker compose --env-file $root/.env -f $root/infra/docker-compose.yml}
event=${1:-}

out=$(mktemp)
trap 'rm -f "$out"' EXIT

$compose exec -T postgres sh -c 'psql -X -q -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v event="$1"' sh "$event" \
  < "$root/loadtest/verify.sql" > "$out"

awk -F'|' '$1 != "STOCK" { printf "%-5s %-26s %s\n", $1, $2, $3 }' "$out"
failed=0
if grep -q '^FAIL|' "$out"; then
  failed=1
fi

checked=0
mismatched=0
while IFS='|' read -r kind event_id category_id label expected; do
  [ "$kind" = "STOCK" ] || continue
  live=$($compose exec -T redis redis-cli --no-auth-warning GET "stock:$event_id:$category_id" < /dev/null | tr -d '\r')
  checked=$((checked + 1))
  if [ "$live" != "$expected" ]; then
    mismatched=$((mismatched + 1))
    printf '%-5s %-26s %s: redis %s, postgres expects %s\n' "" "" "$label" "${live:-missing}" "$expected"
  fi
done < "$out"

if [ "$mismatched" -eq 0 ]; then
  printf '%-5s %-26s %s\n' PASS redis-stock "$checked categories: redis = quota - sold - pending holds"
else
  printf '%-5s %-26s %s\n' FAIL redis-stock "$mismatched of $checked categories differ"
  failed=1
fi

if [ "$failed" -ne 0 ]; then
  echo "RESULT: FAIL"
  exit 1
fi
echo "RESULT: PASS"
