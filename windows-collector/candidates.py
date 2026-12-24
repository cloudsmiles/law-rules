"""离线候选队列。公开引用不能当做已核验的原文，也不触发下载或上送。"""
import argparse
from contextlib import closing
import json
from pathlib import Path
import re
import sqlite3
from urllib.parse import urlsplit

from accounts import ACCOUNTS
from collector import HOME, canonical


def connect(path):
    db = sqlite3.connect(path, timeout=5)
    db.executescript("""
        PRAGMA foreign_keys=ON;
        CREATE TABLE IF NOT EXISTS accounts(account TEXT PRIMARY KEY);
        CREATE TABLE IF NOT EXISTS candidates(
            url TEXT PRIMARY KEY, account TEXT NOT NULL REFERENCES accounts(account),
            title TEXT NOT NULL, cited_date TEXT, source TEXT NOT NULL,
            evidence TEXT NOT NULL, corroboration TEXT,
            created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
        );
        CREATE INDEX IF NOT EXISTS by_account ON candidates(account);
    """)
    with db:
        db.executemany("INSERT OR IGNORE INTO accounts VALUES(?)", [(a,) for a in ACCOUNTS])
    return db


def citation(value):
    if not isinstance(value, str) or not value or re.search(r"[\s\\]", value):
        raise ValueError("公开出处链接无效")
    u = urlsplit(value)
    if u.scheme != "https" or not u.hostname or u.username is not None:
        raise ValueError("公开出处须使用 HTTPS 且不含登录信息")
    return value


def ingest(db, manifest):
    if not isinstance(manifest, dict) or not isinstance(manifest.get("candidates"), list):
        raise ValueError("需要含 candidates 列表的 JSON 清单")
    count = 0
    with db:
        for row in manifest["candidates"]:
            if not isinstance(row, dict) or row.get("account") not in ACCOUNTS:
                raise ValueError("候选账号未登记")
            if any(not isinstance(row.get(k), str) or not row[k].strip()
                   for k in ("url", "title", "evidence")):
                raise ValueError("候选链接、标题和出处说明不能为空")
            url = canonical(row["url"])
            source = citation(row.get("source"))
            extra = citation(row["corroboration"]) if row.get("corroboration") else None
            date = row.get("date")
            if date is not None and not re.fullmatch(r"\d{4}-\d{2}-\d{2}", str(date)):
                raise ValueError("引用日期格式错误")
            inserted = db.execute("""INSERT INTO candidates
                (url, account, title, cited_date, source, evidence, corroboration)
                VALUES(?,?,?,?,?,?,?) ON CONFLICT(url) DO NOTHING""",
                (url, row["account"], row["title"], date, source, row["evidence"], extra))
            if not inserted.rowcount:
                if db.execute("SELECT account FROM candidates WHERE url=?", (url,)).fetchone()[0] != row["account"]:
                    raise ValueError("同一候选链接对应多个公众号")
            count += inserted.rowcount
    return count


def status(db, cache, account=None):
    """只读正式库，按署名和链接动态核销。不把试采或仅有链接的记录算作正文。"""
    completed = set()
    if cache.is_file():
        with closing(sqlite3.connect(cache.resolve().as_uri()+"?mode=ro", uri=True)) as posts:
            has_accounts = posts.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name='post_accounts'").fetchone()
            sql = ("SELECT p.url, COALESCE(a.account,?) FROM posts p LEFT JOIN post_accounts a ON a.url=p.url "
                   "WHERE p.body<>''" if has_accounts else "SELECT url, ? FROM posts WHERE body<>''")
            completed.update(posts.execute(sql, (ACCOUNTS[0],)))
    for name in ACCOUNTS:
        if account and name != account:
            continue
        rows = db.execute("SELECT url,title,source FROM candidates WHERE account=? ORDER BY rowid", (name,)).fetchall()
        pending = [row for row in rows if (row[0], name) not in completed]
        yield name, pending, len(rows)-len(pending)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--import-json", type=Path, help="导入含 candidates 数组的 UTF-8 JSON 文件")
    parser.add_argument("--account", choices=ACCOUNTS, help="只显示所选账号")
    parser.add_argument("--list", action="store_true", help="列出待核验链接及公开出处")
    args = parser.parse_args()
    HOME.mkdir(parents=True, exist_ok=True)
    with closing(connect(HOME/"candidates.db")) as db:
        if args.import_json:
            manifest = json.loads(args.import_json.read_text(encoding="utf-8-sig"))
            print("新登记候选", ingest(db, manifest))
        for name, pending, matched in status(db, HOME/"cache.db", args.account):
            print(name, "待核验", len(pending), "正式缓存已有同署名链接", matched)
            if args.list:
                for url, title, source in pending:
                    print(" ", title, url, source)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, sqlite3.Error) as exc:
        raise SystemExit(str(exc)) from None
