#!/bin/sh
set -eu

dir=${BACKUP_DIR:-/backups}
keep=${BACKUP_KEEP_DAYS:-14}
name="$PGDATABASE-$(date -u +%Y%m%dT%H%M%SZ).dump"
partial="$dir/.$name.partial"

trap 'rm -f "$partial"' EXIT

pg_dump --format=custom --file="$partial"
pg_restore --list "$partial" >/dev/null
mv "$partial" "$dir/$name"

find "$dir" -maxdepth 1 -name "$PGDATABASE-*.dump" -mtime +"$keep" -exec rm -f {} +

echo "$(date -u +%FT%TZ) backup written: $name ($(du -h "$dir/$name" | cut -f1)), keeping $keep days"
