#!/bin/bash
set -euo pipefail
umask 077
dir=/etc/lawrules/backups
install -d -m 700 "$dir"
target="$dir/daily-$(date +%Y%m%d-%H%M%S).sql.gz"
trap 'rm -f -- "$target.part"' EXIT
/www/server/mysql/bin/mysqldump --defaults-file=/etc/lawrules/db-admin.cnf --single-transaction --quick --hex-blob --default-character-set=utf8mb4 law | gzip > "$target.part"
gzip -t "$target.part"
mv "$target.part" "$target"
find "$dir" -maxdepth 1 -type f -name 'daily-????????-??????.sql.gz' -mtime +29 -delete
printf 'Backup OK %s\n' "$target"
