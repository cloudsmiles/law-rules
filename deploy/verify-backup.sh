#!/bin/bash
# 在独立的临时 MySQL 实例中验证最近一次备份。只允许本机 socket。
set -euo pipefail
umask 077
test "$(id -u)" = 0
base=/www/server/mysql
bin="$base/bin"
backup=${1:-$(find /etc/lawrules/backups/ -name 'daily-*.sql.gz' -type f | sort | tail -1)}
test -s "$backup"
gzip -t "$backup"
dir=$(mktemp -d /var/tmp/law-restore.XXXXXXXX)
chown lawdb:lawrules "$dir"
socket="$dir/mysql.sock"
args=(--no-defaults --socket="$socket" --protocol=socket -uroot)
cleanup(){
  if test -S "$socket"; then
    "$bin/mysqladmin" "${args[@]}" shutdown || return 1
  fi
  if [[ $dir =~ ^/var/tmp/law-restore\.[[:alnum:]]{8}$ && ! -s $dir/pid ]]; then
    rm -rf -- "$dir"
  fi
}
trap cleanup EXIT
opts=(--no-defaults --basedir="$base" --user=lawdb --datadir="$dir/data" --socket="$socket" --pid-file="$dir/pid"
  --log-error="$dir/mysql.log" --tmpdir="$dir" --skip-networking --skip-name-resolve --secure-file-priv=NULL
  --local-infile=0 --symbolic-links=0 --character-set-server=utf8mb4 --collation-server=utf8mb4_unicode_ci
  --max-connections=12 --innodb-buffer-pool-size=48M --performance-schema=OFF --key-buffer-size=2M
  --table-open-cache=128 --max-allowed-packet=32M --innodb-flush-log-at-trx-commit=2)
"$bin/mysqld" "${opts[@]}" --initialize-insecure
"$bin/mysqld" "${opts[@]}" --daemonize
sql(){ "$bin/mysql" "${args[@]}" --default-character-set=utf8mb4 --batch -N "$@"; }
test "$(sql -e 'SELECT @@socket')" = "$socket"
sql -e 'CREATE DATABASE law CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci'
gzip -dc "$backup" | sql law
"$bin/mysqlcheck" "${args[@]}" --silent --check law
echo "Restore OK $(basename "$backup")"
counts(){
 sql law -e "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='law'; SELECT COUNT(*) FROM articles WHERE status='已入库'; SELECT COUNT(*) FROM cases; SELECT COUNT(*) FROM statute_cache;"
}
counts
orphans=$(sql law -e 'SELECT COUNT(*) FROM article_case ac LEFT JOIN articles a ON a.id=ac.article_id LEFT JOIN cases c ON c.id=ac.case_id WHERE a.id IS NULL OR c.id IS NULL')
test "$orphans" = 0
if [[ $# -ge 2 ]];then
  # 可选的版本演练。只使用临时实例的随机账号，不读取生产密码，也不启动采集。
  api=$(realpath "$2")
  export MYSQL_SOCKET="$socket" MYSQL_PASSWORD=$(openssl rand -hex 20) ADMIN_PASSWORD=$(openssl rand -hex 20)
  unset WECHAT_RECEIVE_ONLY WECHAT_UPLOAD_TOKEN MYSQL_ADDR
  sql <<SQL
CREATE USER 'law'@'localhost' IDENTIFIED BY '$MYSQL_PASSWORD';
GRANT ALL ON law.* TO 'law'@'localhost';
SQL
  if [[ ${3:-} == --clean ]]; then
    runuser -u lawdb -- "$api" -clean-accounts
    sql law < "$4"
    sql law -e 'CREATE TABLE before_clean AS SELECT id,original,cleaned FROM articles'
    runuser -u lawdb -- "$api" -clean-accounts -apply
    runuser -u lawdb -- "$api" -clean-accounts
    test "$(sql law -e 'SELECT COUNT(*) FROM articles a JOIN before_clean b USING(id) WHERE NOT(a.original <=> b.original)')" = 0
    sql law -e 'SELECT a.id,LEFT(SUBSTRING(b.cleaned,CHAR_LENGTH(a.cleaned)+1),65) FROM articles a JOIN before_clean b USING(id) WHERE a.cleaned<>b.cleaned'
  elif [[ ${3:-} == --reading ]]; then
    sql law -e 'CREATE TABLE before_reading AS SELECT id,revision,original,cleaned FROM articles'
    runuser -u lawdb -- "$api" -rebuild-reading
    runuser -u lawdb -- "$api" -rebuild-reading -apply
    if [[ -n ${4:-} ]]; then
      sql law -e "SELECT CONCAT('INSERT IGNORE INTO cleaning_versions(article_id,revision,version) SELECT id,revision,1 FROM articles WHERE id=',a.id,' AND revision=2 AND SHA2(original,256)=',QUOTE(SHA2(a.original,256)),' AND SHA2(cleaned,256)=',QUOTE(SHA2(a.cleaned,256)),';') FROM articles a JOIN before_reading b USING(id) WHERE b.revision=1 AND a.revision=2" > "$4"
    fi
    runuser -u lawdb -- "$api" -rebuild-reading
    test "$(sql law -e 'SELECT COUNT(*) FROM articles a JOIN before_reading b ON a.id=b.id WHERE NOT(a.original <=> b.original) OR (b.revision>1 AND NOT(a.cleaned <=> b.cleaned))')" = 0
    sql law -e "SELECT author,COUNT(*),MAX(CHAR_LENGTH(b.cleaned)-CHAR_LENGTH(a.cleaned)) FROM articles a JOIN before_reading b USING(id) WHERE a.cleaned<>b.cleaned GROUP BY author; SELECT COUNT(*) FROM reading_search WHERE content LIKE '%精彩推荐%'; SELECT RIGHT(a.cleaned,48) FROM articles a JOIN before_reading b USING(id) WHERE a.cleaned<>b.cleaned ORDER BY LENGTH(b.cleaned)-LENGTH(a.cleaned) DESC LIMIT 4;"
  else
    runuser -u lawdb -- "$api" -repair-library
    if [[ $# -ge 3 ]]; then runuser -u lawdb -- "$api" -import-statutes "$3" >/dev/null; fi
  fi
  runuser -u lawdb -- "$api" -check-library
  counts
fi
if [[ $(sql law -e "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='law' AND table_name='reading_search'") == 1 ]];then
  missing=$(sql law -e "SELECT COUNT(*) FROM articles a LEFT JOIN article_case c ON c.article_id=a.id LEFT JOIN reading_search s ON s.article_id=a.id AND s.case_id=COALESCE(c.case_id,0) WHERE a.status='已入库' AND s.article_id IS NULL")
  test "$missing" = 0
  sql law -e "SELECT CONCAT('Search rows ',COUNT(*),', unique ',COUNT(DISTINCT fingerprint)) FROM reading_index"
fi
if [[ $(sql law -e "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='law' AND table_name='legacy_case_links'") == 1 ]];then
  bad=$(sql law -e "SELECT COUNT(*) FROM legacy_case_links l LEFT JOIN article_case a ON a.article_id=l.article_id AND a.case_id=l.case_id WHERE a.case_id IS NULL")
  test "$bad" = 0
  echo 'Legacy links OK'
fi
