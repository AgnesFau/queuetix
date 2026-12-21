#!/bin/sh
set -eu

if [ $# -lt 1 ]; then
  echo "usage: loadtest/run.sh <scenario> [extra k6 arguments]" >&2
  for f in "$(dirname "$0")"/scenarios/*.js; do
    echo "  $(basename "$f" .js)" >&2
  done
  exit 2
fi
scenario=$1
shift
dir=$(cd "$(dirname "$0")" && pwd)
if [ ! -f "$dir/scenarios/$scenario.js" ]; then
  echo "no scenario $scenario in $dir/scenarios" >&2
  exit 2
fi
mkdir -p "$dir/results"

exec docker run --rm -i --network "${K6_NETWORK:-bridge}" \
  -v "$dir:/loadtest" \
  -e BASE_URL -e EVENT_SLUG -e RATE -e HOLD -e PAGE_RATIO \
  -e VUS -e TICKETS -e QUANTITY -e OPEN_IN -e ARRIVAL -e ADMISSION_RATE -e PAY_RATIO -e CLICKS -e REPEAT -e LATE -e LATE_AFTER \
  -e WAIT_LIMIT -e USERS_CSV -e USER_OFFSET -e ADMIN_EMAIL -e ADMIN_PASSWORD -e MOCK_PAYMENT_KEY \
  -e K6_WEB_DASHBOARD -e K6_WEB_DASHBOARD_EXPORT \
  "${K6_IMAGE:-grafana/k6:1.3.0}" run "$@" "/loadtest/scenarios/$scenario.js"
