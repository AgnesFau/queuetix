#!/bin/sh
set -eu

dir=${BACKUP_DIR:-/backups}
file=${1:-$(find "$dir" -maxdepth 1 -name "$PGDATABASE-*.dump" | sort | tail -n 1)}
check_db=restore_check

if [ -z "$file" ] || [ ! -f "$file" ]; then
  echo "no backup found in $dir" >&2
  exit 1
fi

dropdb --if-exists "$check_db"
createdb "$check_db"
trap 'dropdb --if-exists "$check_db"' EXIT

pg_restore --no-owner --exit-on-error --dbname="$check_db" "$file"

echo "restored $(basename "$file") into $check_db"
printf '%-20s %10s %10s\n' table backup live
for table in users events ticket_categories orders order_items payments tickets schema_migrations; do
  restored=$(psql -d "$check_db" -tAc "SELECT count(*) FROM $table")
  live=$(psql -d "$PGDATABASE" -tAc "SELECT count(*) FROM $table")
  printf '%-20s %10s %10s\n' "$table" "$restored" "$live"
done
version=$(psql -d "$check_db" -tAc "SELECT version FROM schema_migrations")
echo "schema version in backup: $version"
