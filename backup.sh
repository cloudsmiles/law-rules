#!/bin/sh
set -eu
cd "$(dirname "$0")"
umask 077
mkdir -p backups
file="backups/law-$(date +%Y%m%d-%H%M%S).sql"
trap 'rm -f "$file.tmp"' EXIT
docker compose exec -T db sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysqldump -ulaw --no-tablespaces --set-gtid-purged=OFF --single-transaction --quick --hex-blob law' > "$file.tmp"
mv "$file.tmp" "$file"
gzip "$file"
echo "$file.gz"
