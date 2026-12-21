#!/bin/sh
set -eu

if [ $# -ne 1 ]; then
  echo "usage: grafana-htpasswd.sh <user>  (reads the password from stdin)" >&2
  exit 2
fi
user=$1
IFS= read -r password
if [ ${#password} -lt 12 ]; then
  echo "use a password of at least 12 characters" >&2
  exit 1
fi

hash=$(printf '%s' "$password" | openssl passwd -apr1 -stdin)
printf "GRAFANA_HTPASSWD='%s:%s'\n" "$user" "$hash"
