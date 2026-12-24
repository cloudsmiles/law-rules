"""Windows 公众号采集器。采集和上送分开，缺少服务器配置时只保存在本机。"""
import argparse
from contextlib import closing
from getpass import getpass
import json
import os
from pathlib import Path
import re
import sqlite3
import time
from xml.etree import ElementTree as ET
from urllib.error import HTTPError, URLError
from urllib.parse import urlsplit, parse_qs, urlencode
from urllib.request import Request, build_opener, HTTPRedirectHandler

ACCOUNT = "最高人民法院"
API = "/api/collector/wechat"
HOME = Path(os.getenv("LOCALAPPDATA", str(Path.home()))) / "LawRules" / "wechat"
LOCAL = "http://127.0.0.1:5173"
FIELDS = {"Account", "URL", "Title", "Original", "Published"}


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def origin(address):
    u = urlsplit(address.strip().rstrip("/"))
    allowed = (u.scheme == "https" and u.path in ("", "/law")) or (
        u.scheme == "http" and u.path == "/law" and u.port in (None, 80))
    if (not allowed or not u.hostname or u.username is not None or u.password is not None
            or u.netloc.endswith(":") or u.port == 0 or u.query or u.fragment
            or "\\" in u.netloc or re.search(r"\s", u.netloc)):
        raise ValueError("请输入站点地址，HTTP 仅支持 80 端口的 /law/ 入口，不能包含参数和密钥")
    return u.scheme + "://" + u.netloc.lower() + u.path


def canonical(address):
    if re.search(r"[\s\x00-\x1f\x7f\\]", address):
        raise ValueError("无效的文章地址")
    u = urlsplit(address)
    if u.scheme != "https" or u.netloc != "mp.weixin.qq.com" or len(address) > 4096:
        raise ValueError("仅限微信公众号文章")
    if re.fullmatch(r"/s/[-A-Za-z0-9_]{1,180}", u.path):
        return "https://mp.weixin.qq.com" + u.path
    q = parse_qs(u.query,keep_blank_values=True)
    rules = {"__biz":r"[A-Za-z0-9+/=_-]{1,128}", "idx":r"[0-9]{1,24}",
             "mid":r"[0-9]{1,24}", "sn":r"[A-Za-z0-9_-]{1,128}"}
    if u.path != "/s" or any(len(q.get(k, [])) != 1 or not re.fullmatch(rule,q[k][0]) for k,rule in rules.items()):
        raise ValueError("微信文章链接缺少标识")
    return "https://mp.weixin.qq.com/s?" + urlencode({k:q[k][0] for k in rules})


def connect(path):
    db = sqlite3.connect(path, timeout=5)
    db.executescript("""
        PRAGMA journal_mode=WAL;
        CREATE TABLE IF NOT EXISTS posts(url TEXT PRIMARY KEY,title TEXT NOT NULL,body TEXT NOT NULL DEFAULT '',published TEXT DEFAULT '');
        CREATE TABLE IF NOT EXISTS receipts(target TEXT,url TEXT,state TEXT,attempts INTEGER,due INTEGER,PRIMARY KEY(target,url));
        CREATE TABLE IF NOT EXISTS meta(k TEXT PRIMARY KEY,v TEXT);
        CREATE TABLE IF NOT EXISTS layouts(url TEXT PRIMARY KEY,structure TEXT);
    """)
    return db


def set_value(db, key, value):
    with db:
        db.execute("INSERT OR REPLACE INTO meta VALUES(?,?)", (key,str(value)))


def value(db, key, default=""):
    row = db.execute("SELECT v FROM meta WHERE k=?", (key,)).fetchone()
    return row[0] if row else default


def save(db, article):
    if set(article) - {'Structure'} != FIELDS or article["Account"] != ACCOUNT:
        raise ValueError("非指定公众号")
    url = canonical(article["URL"])
    title, body = article["Title"].strip(), article["Original"].strip()
    if not title or "\n" in title or "\r" in title or len(title)>512 or len(body)<40 or len(body.encode())>3000000:
        raise ValueError("缺少可用的标题或正文")
    if body.startswith(("访问验证","环境异常")) or "wappoc_appmsgcaptcha" in body:
        raise RuntimeError("微信要求验证")
    with db:
        db.execute("""INSERT INTO posts VALUES(?,?,?,?) ON CONFLICT(url) DO UPDATE SET
            title=excluded.title,body=excluded.body,published=excluded.published WHERE posts.body=''""",
            (url,title,body,article["Published"]))
        if article.get('Structure'):
            db.execute('INSERT OR REPLACE INTO layouts VALUES(?,?)', (url, article['Structure']))


def enqueue(db, links):
    urls = set()
    with db:
        for raw in links:
            url = canonical(raw)
            if url not in urls:
                db.execute("INSERT OR IGNORE INTO posts(url,title) VALUES(?,'')",(url,))
                urls.add(url)


def feed_links(raw):
    if not raw or len(raw) > 4 << 20 or b"<!DOCTYPE" in raw.upper() or b"\x00" in raw:
        raise ValueError("订阅内容无效")
    root = ET.fromstring(raw)
    links = []
    for item in root.iter():
        if item.tag.split("}")[-1] not in ("entry", "item"):
            continue
        for node in item:
            if node.tag.split("}")[-1] not in ("link","guid"):
                continue
            try:
                links.append(canonical((node.get("href") or node.text or "").strip()))
            except ValueError:
                continue
            break
        if len(links) >= 300:
            break
    return links


def check_feed(db, path):
    if int(value(db,"next_feed","0")) > time.time():
        return
    try:
        url = path.read_text(encoding="utf-8-sig").strip()
        u = urlsplit(url)
        if u.scheme != "https" or not u.hostname or u.username is not None or u.fragment:
            raise ValueError()
        with build_opener(NoRedirect).open(url, timeout=20) as response:
            links = feed_links(response.read((4<<20)+1))
        enqueue(db, links)
        set_value(db,"feed_message",f"本轮发现 {len(links)} 条微信链接")
    except (OSError, ValueError, ET.ParseError, LookupError):
        set_value(db,"feed_message","订阅检查失败，请核对文件、HTTPS 地址和订阅内容")
    set_value(db,"next_feed",int(time.time())+3600)


def import_html(db, path):
    from article import parse_page, _Page
    with path.open("rb") as file:
        raw = file.read((8<<20)+1)
    if len(raw)>8<<20:
        raise ValueError("页面过大")
    page = _Page()
    html = raw.decode("utf-8-sig")
    page.feed(html)
    page.close()
    url = page.meta.get("og:url")
    if not url:
        match = re.search(r'<!-- saved from url=\(\d+\)(https://mp\.weixin\.qq\.com/\S+?)\s*-->',html)
        url = match[1] if match else ""
    save(db,parse_page(raw,canonical(url)))


def fetch(url):
    from article import parse_page
    try:
        with build_opener(NoRedirect).open(canonical(url), timeout=20) as response:
            raw = response.read((8<<20)+1)
    except (HTTPError, URLError, OSError) as exc:
        raise RuntimeError("微信请求未成功，可能需要验证，请检查后再恢复") from exc
    if len(raw)>8<<20:
        raise RuntimeError("页面过大")
    return parse_page(raw,url)


def finish_link(db, url, title, text="", get=fetch):
    url = canonical(url)
    with db:
        db.execute("INSERT OR IGNORE INTO posts(url,title) VALUES(?,?)",(url,title))
    if db.execute("SELECT body<>'' FROM posts WHERE url=?",(url,)).fetchone()[0]:
        return
    if text:
        post = dict(Account=ACCOUNT, URL=url, Title=title, Original=text, Published="")
    else:
        last = int(value(db,"last_http","0"))
        if time.time()-last < 120:
            return
        set_value(db,"last_http",int(time.time()))
        post = get(url)
        if canonical(post["URL"])!=url or (title and post["Title"].strip()!=title.strip()):
            raise RuntimeError("文章链接或标题不匹配")
    save(db,post)


def scan(db, client, limit=5, pages=8, delay=20):
    # 当前屏中已提交的标题用于跳过重叠项，URL 为最终去重依据。
    if value(db,"at_end")=="1":
        client.rewind()
        set_value(db,"at_end",0)
    done = 0
    for _ in range(pages):
        titles = client.page()
        if not titles or len(set(titles)) != len(titles):
            raise RuntimeError("历史列表为空或当屏存在重名文章")
        for title in titles:
            if db.execute("SELECT 1 FROM posts WHERE title=? AND body<>''",(title,)).fetchone():
                continue
            url = client.copy_link(title)
            finish_link(db,url,title,getattr(client,"last_text",""))
            if db.execute("SELECT 1 FROM posts WHERE body='' LIMIT 1").fetchone():
                return
            done += 1
            if done >= limit:
                return
            time.sleep(delay)
        if not client.next_page():
            set_value(db,"at_end",1)
            return


def upload(target, token, payload):
    if target != LOCAL:
        target = origin(target)
    req = Request(target+API, data=json.dumps(payload,ensure_ascii=False).encode(),
                  headers={"Content-Type":"application/json","Authorization":"Bearer "+token})
    try:
        with build_opener(NoRedirect).open(req,timeout=25) as response:
            result = json.loads(response.read(4096))["result"]
            if result in ("inserted","duplicate","dismissed"):
                return result
    except HTTPError as e:
        return "HTTP "+str(e.code)
    except (OSError, ValueError, KeyError, TypeError):
        pass
    return "网络或响应异常"


def flush(db, target, token, send=upload, delay=1):
    pending = db.execute("""SELECT p.url,p.title,p.body,p.published,coalesce(r.attempts,0)
        FROM posts p LEFT JOIN receipts r ON p.url=r.url AND r.target=?
        WHERE p.body<>'' AND (r.state IS NULL OR r.due BETWEEN 1 AND ?) ORDER BY p.rowid LIMIT 20""",
        (target,int(time.time()))).fetchall()
    for url,title,body,published,attempts in pending:
        post = dict(Account=ACCOUNT,URL=url,Title=title,Original=body,Published=published)
        layout = db.execute('SELECT structure FROM layouts WHERE url=?', (url,)).fetchone()
        if layout and len(layout[0].encode()) + len(body.encode()) < 3000000:
            post['Structure'] = layout[0]
        state = send(target,token,post)
        ok = state in ("inserted","duplicate","dismissed")
        due = 0 if ok else int(time.time())+min(3600,60*2**min(6,attempts))
        with db:
            db.execute("INSERT OR REPLACE INTO receipts VALUES(?,?,?,?,?)",(target,url,state,attempts+1,due))
        print("上送",state,flush=True)
        if not ok and state not in ("HTTP 400","HTTP 413"):
            break
        if delay:
            time.sleep(delay)


def settings(local):
    if local:
        return LOCAL, (HOME.parent/"wechat-upload.key").read_text(encoding="ascii").strip()
    file = HOME/"target.dpapi"
    if not file.exists():
        return "", ""
    import win32crypt
    decoded = json.loads(win32crypt.CryptUnprotectData(file.read_bytes(),None,None,None,0)[1])
    return origin(decoded["target"]),decoded["token"]


def configure():
    import win32crypt
    target = origin(input("Linux 网站地址（例如 http://主机/law/） ").strip())
    if target.startswith("http://"):
        print("HTTP 会明文传输上送密钥和文章。")
    token = getpass("专用 WECHAT_UPLOAD_TOKEN（不显示） ").strip()
    if not re.fullmatch(r"[!-~]{32,256}",token):
        raise ValueError("请使用 32 到 256 位的独立随机密钥")
    data = json.dumps(dict(target=target,token=token)).encode()
    tmp = HOME/"target.tmp"
    tmp.write_bytes(win32crypt.CryptProtectData(data,"LawRules",None,None,None,0))
    tmp.replace(HOME/"target.dpapi")
    print("已保存至当前 Windows 用户，下一次运行时生效")


def report(db,target):
    total,ready = db.execute("SELECT count(*),coalesce(sum(body<>''),0) FROM posts").fetchone()
    sent = db.execute("SELECT count(*) FROM receipts WHERE target=? AND due=0",(target,)).fetchone()[0]
    failure = db.execute("SELECT state FROM receipts WHERE target=? AND due>0 ORDER BY rowid DESC LIMIT 1",(target,)).fetchone()
    if failure:
        print("待重试，最近上送错误",failure[0])
    if value(db,"feed_message"):
        print(value(db,"feed_message"))
    print("当前目标",target or "仅本机缓存","链接",total,"已有正文",ready,"目标已处理",sent,
          "采集暂停原因",value(db,"paused") or "无",flush=True)


def main():
    import msvcrt
    parser=argparse.ArgumentParser(description="最高人民法院微信公众号本地采集")
    parser.add_argument("--configure",action="store_true")
    parser.add_argument("--local",action="store_true",help="仅向本机知识库提交")
    parser.add_argument("--scan",action="store_true",help="遍历已打开的专用历史消息窗口")
    parser.add_argument("--loop",action="store_true",help="持续运行")
    parser.add_argument("--resume",action="store_true",help="人工处理验证或页面异常后恢复")
    parser.add_argument("--feed",type=Path,help="仅含已授权 HTTPS RSS/Atom 地址的本地文件")
    parser.add_argument("--html",type=Path,help="已保存的微信原文 HTML 文件")
    parser.add_argument("--links",type=Path,help="UTF-8 微信文章链接文件")
    parser.add_argument("--status",action="store_true")
    args=parser.parse_args()
    HOME.mkdir(parents=True,exist_ok=True)
    if args.configure:
        configure()
        return
    target, token = settings(args.local)
    with closing(connect(HOME/"cache.db")) as db:
        if args.status:
            report(db,target)
            return
        with open(HOME/"run.lock","a+b") as lock:
            try:
                msvcrt.locking(lock.fileno(),msvcrt.LK_NBLCK,1)
            except OSError:
                raise SystemExit("已有采集进程运行")
            if args.links:
                enqueue(db,(s.strip() for s in args.links.read_text(encoding="utf-8-sig").splitlines() if s.strip()))
            if args.html:
                import_html(db,args.html)
            if args.resume:
                set_value(db,"next_feed",0)
                set_value(db,"paused","")
                set_value(db,"next_scan",0)
            if args.scan:
                print("请在 12 秒内切到专用的最高人民法院历史消息窗口，其他窗口不会被操作。",flush=True)
                time.sleep(12)
            while True:
                try:
                    if not value(db,"paused"):
                        if args.feed:
                            check_feed(db,args.feed)
                        waiting=db.execute("SELECT url,title FROM posts WHERE body='' ORDER BY rowid LIMIT 1").fetchone()
                        if waiting:
                            finish_link(db,*waiting)
                        elif args.scan and time.time()>=int(value(db,"next_scan","0")):
                            from native import NativeClient
                            scan(db,NativeClient(ACCOUNT))
                            set_value(db,"next_scan",int(time.time())+(3600 if value(db,"at_end")=="1" else 120))
                except (RuntimeError, ValueError) as exc:
                    set_value(db,"paused",str(exc)[:150])
                if target:
                    flush(db,target,token)
                report(db,target)
                if not args.loop:
                    return
                time.sleep(30)


if __name__ == "__main__":
    try:
        main()
    except KeyboardInterrupt:
        print("已停止，已保存进度")
    except (RuntimeError, ValueError, OSError, sqlite3.Error) as exc:
        raise SystemExit(str(exc)) from None
