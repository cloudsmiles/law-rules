"""Windows 公众号采集器。采集和上送分开，缺少服务器配置时只保存在本机。"""
import argparse
from contextlib import closing
from getpass import getpass
from http.client import HTTPException
import json
import os
from pathlib import Path
import re
import sqlite3
import tempfile
import threading
import time
from xml.etree import ElementTree as ET
from urllib.error import HTTPError, URLError
from urllib.parse import urlsplit, parse_qs, urlencode
from urllib.request import Request, build_opener, HTTPRedirectHandler

from accounts import ACCOUNTS
ACCOUNT = ACCOUNTS[0]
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
        CREATE TABLE IF NOT EXISTS post_accounts(url TEXT PRIMARY KEY,account TEXT NOT NULL);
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


def scoped(key, account):
    if account not in ACCOUNTS:
        raise ValueError("公众号未登记")
    # 旧版本只支持最高人民法院，沿用其原键。
    return key if account == ACCOUNT else key + ":" + account


def assert_owner(db, url, account):
    existing = db.execute("""SELECT coalesce(a.account,?) FROM posts p
        LEFT JOIN post_accounts a ON p.url=a.url WHERE p.url=?""", (ACCOUNT, url)).fetchone()
    if account not in ACCOUNTS or (existing and existing[0] != account):
        raise ValueError("原文链接已归属于其他公众号，无法覆盖")


def save(db, article, expected=None):
    if (set(article) - {'Structure'} != FIELDS or article["Account"] not in ACCOUNTS
            or (expected is not None and expected != article["Account"])):
        raise ValueError("文章署名与指定公众号不符")
    url = canonical(article["URL"])
    title, body = article["Title"].strip(), article["Original"].strip()
    if not title or "\n" in title or "\r" in title or len(title)>512 or len(body)<40 or len(body.encode())>3000000:
        raise ValueError("缺少可用的标题或正文")
    if body.startswith(("访问验证","环境异常")) or "wappoc_appmsgcaptcha" in body:
        raise RuntimeError("微信要求验证")
    with db:
        assert_owner(db, url, article["Account"])
        updated = db.execute("""INSERT INTO posts VALUES(?,?,?,?) ON CONFLICT(url) DO UPDATE SET
            title=excluded.title,body=excluded.body,published=excluded.published WHERE posts.body=''""",
            (url,title,body,article["Published"]))
        if article.get('Structure'):
            db.execute('INSERT OR REPLACE INTO layouts VALUES(?,?)', (url, article['Structure']))
        if updated.rowcount:
            db.execute("INSERT OR REPLACE INTO post_accounts VALUES(?,?)",(url,article["Account"]))
        return updated.rowcount == 1


def enqueue(db, links, account=ACCOUNT, title=""):
    urls = set()
    with db:
        for raw in links:
            url = canonical(raw)
            if url not in urls:
                assert_owner(db,url,account)
                db.execute("INSERT OR IGNORE INTO posts(url,title) VALUES(?,?)",(url,title))
                db.execute("INSERT OR IGNORE INTO post_accounts VALUES(?,?)", (url,account))
                urls.add(url)


def waiting_link(db, account):
    return db.execute("""SELECT p.url,p.title FROM posts p LEFT JOIN post_accounts a ON a.url=p.url
        WHERE p.body='' AND coalesce(a.account,?)=? ORDER BY p.rowid LIMIT 1""",
        (ACCOUNT,account)).fetchone()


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


def check_feed(db, path, account=ACCOUNT):
    if int(value(db,scoped("next_feed",account),"0")) > time.time():
        return
    try:
        url = path.read_text(encoding="utf-8-sig").strip()
        u = urlsplit(url)
        if u.scheme != "https" or not u.hostname or u.username is not None or u.fragment:
            raise ValueError()
        with build_opener(NoRedirect).open(url, timeout=20) as response:
            links = feed_links(response.read((4<<20)+1))
        enqueue(db, links, account)
        set_value(db,scoped("feed_message",account),f"本轮发现 {len(links)} 条微信链接")
    except (OSError, ValueError, ET.ParseError, LookupError):
        set_value(db,scoped("feed_message",account),"订阅检查失败，请核对文件、HTTPS 地址和订阅内容")
    set_value(db,scoped("next_feed",account),int(time.time())+3600)


def import_html(db, path, account=ACCOUNT):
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
    save(db,parse_page(raw,canonical(url)),account)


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


def finish_link(db, url, title, text="", get=fetch, account=ACCOUNT):
    url = canonical(url)
    enqueue(db,[url],account,title)
    if db.execute("SELECT body<>'' FROM posts WHERE url=?",(url,)).fetchone()[0]:
        return
    if text:
        post = dict(Account=account, URL=url, Title=title, Original=text, Published="")
    else:
        last = int(value(db,"last_http","0"))
        if time.time()-last < 120:
            return
        set_value(db,"last_http",int(time.time()))
        post = get(url)
        if canonical(post["URL"])!=url or (title and post["Title"].strip()!=title.strip()):
            raise RuntimeError("文章链接或标题不匹配")
    return save(db,post,account)


def scan(db, client, limit=5, pages=8, delay=20, trial=False):
    # 当前屏中已提交的标题用于跳过重叠项，URL 为最终去重依据。
    account=getattr(client,"account",ACCOUNT)
    end_key=scoped("at_end", account)
    if value(db,end_key)=="1":
        client.rewind()
        set_value(db,end_key,0)
    done = 0
    for _ in range(pages):
        titles = client.page()
        if not titles or len(set(titles)) != len(titles):
            raise RuntimeError("历史列表为空或当屏存在重名文章")
        for title in titles:
            if db.execute("""SELECT 1 FROM posts p LEFT JOIN post_accounts a ON a.url=p.url
                WHERE p.title=? AND p.body<>'' AND COALESCE(a.account,?)=?""",(title,ACCOUNT,account)).fetchone():
                continue
            try:
                url = canonical(client.copy_link(title))
            except RuntimeError:
                verified = getattr(client,"last_post",None)
                if verified and verified["Title"]==title:
                    save(db,verified,account)
                    print("返回列表前已保存核对过的原文",title,flush=True)
                raise
            post = getattr(client,"last_post",None)
            if post is not None:
                if canonical(post["URL"]) != url or post["Title"] != title:
                    raise RuntimeError("当前文章与所选历史记录不一致")
                added = save(db,post,account)
            else:
                text = getattr(client,"last_text","")
                if trial and not text:
                    raise RuntimeError("未读到正文，试采不使用网络补抓")
                added = finish_link(db,url,title,text,account=account)
            if not added:
                if trial:
                    raise RuntimeError("重复文章链接，未计为新文章")
                if db.execute("SELECT 1 FROM posts WHERE url=? AND body=''",(url,)).fetchone():
                    return done
                continue
            done += 1
            if trial:
                size = db.execute("SELECT length(body) FROM posts WHERE url=?",(url,)).fetchone()[0]
                print(f"已读取 {done}/{limit}　{title}　{size} 字符",flush=True)
            if done >= limit:
                return done
            time.sleep(delay)
        if not client.next_page():
            set_value(db,end_key,1)
            break
    return done


def trial_report(db, folder, account=ACCOUNT):
    """从试采库生成离线阅读页，无外部资源，也不加载微信会话参数。"""
    from html import escape
    rows = db.execute("SELECT title,published,body,url FROM posts WHERE body<>'' ORDER BY rowid").fetchall()
    if not rows:
        return
    parts = ["""<!doctype html><html lang="zh-CN"><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="referrer" content="no-referrer"><title>{account} · 微信原文试采</title>
<style>
:root{color-scheme:light dark;--accent:#146658;--line:#8886}
@media(prefers-color-scheme:dark){:root{--accent:#82cdb9}}
body{font:17px/1.9 system-ui,sans-serif;margin:0 auto;padding:2rem 6vw;max-width:42em}
h1,h2{line-height:1.45}h1{font-size:1.65rem}h2{font-size:1.35rem}
a{color:var(--accent);text-underline-offset:.2em}nav a{display:block;margin:.65em 0}
article{border-top:1px solid var(--line);margin-top:2em;padding-top:1em}
small{opacity:.85}p{white-space:pre-wrap;overflow-wrap:anywhere}
</style><body><header id="top"><small>微信原文 · 本地试采</small><h1>{account}</h1></header>""".replace("{account}",escape(account))]
    parts.append(f"<small>{len(rows)} 篇 · 正文共 {sum(len(row[2]) for row in rows):,} 个字符</small><nav>")
    for i,(title,_,_,_) in enumerate(rows,1):
        parts.append(f'<a href="#p{i}">{i}. {escape(title)}</a>')
    parts.append("</nav>")
    for i,(title,date,body,url) in enumerate(rows,1):
        parts.append(f'<article id="p{i}"><h2>{escape(title)}</h2><small>{escape(date or "未标注日期")} · '
                     f'{len(body):,} 字符 · <a rel="noreferrer" href="{escape(canonical(url))}">微信原文</a></small>')
        parts.extend(f"<p>{escape(line)}</p>" for line in body.splitlines() if line.strip())
        parts.append('<a href="#top">返回目录</a></article>')
    parts.append("</body></html>")
    report_path=folder/"index.html"
    report_path.write_text("\n".join(parts),encoding="utf-8")
    print("本地阅读页",report_path,flush=True)


def run_trial(limit, auto=False, account=ACCOUNT):
    """独立缓存试采，不读取上送配置，不处理正式队列。"""
    from native import NativeClient
    path = Path(tempfile.mkdtemp(prefix="trial-",dir=HOME))/"cache.db"
    print("试采仅保存至",path,flush=True)
    if not auto:
        print(f"请在 12 秒内将{account}公众号历史列表切到前台。",flush=True)
        time.sleep(12)
    with closing(connect(path)) as db:
        try:
            client = NativeClient(account)
            if auto:
                from auto_start import open_history
                open_history(client)
            scan(db,client,limit=limit,trial=True)
        finally:
            count, bodies = db.execute(
                "SELECT count(*),count(DISTINCT body) FROM posts WHERE body<>''"
            ).fetchone()
            print(f"试采结束，{count}/{limit} 个不同链接，{bodies} 份不同正文。未上送。",flush=True)
            trial_report(db,path.parent,account)
        if count != limit or bodies != limit:
            raise RuntimeError("试采未达到目标，未确认连续采集成功")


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


def flush(db, target, token, send=upload, delay=1, only_account=None):
    pending = db.execute("""SELECT p.url,p.title,p.body,p.published,coalesce(r.attempts,0),a.account
        FROM posts p LEFT JOIN post_accounts a ON a.url=p.url LEFT JOIN receipts r ON p.url=r.url AND r.target=?
        WHERE p.body<>'' AND (r.state IS NULL OR r.due BETWEEN 1 AND ?)
        AND (? IS NULL OR coalesce(a.account,?)=?) ORDER BY p.rowid LIMIT 20""",
        (target,int(time.time()),only_account,ACCOUNT,only_account)).fetchall()
    for url,title,body,published,attempts,account in pending:
        if account is not None and account not in ACCOUNTS:
            raise ValueError("缓存文章署名未登记，停止上送")
        post = dict(Account=account or ACCOUNT,URL=url,Title=title,Original=body,Published=published)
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


def pause_reason(db, account):
    return value(db,"access_pause") or value(db,scoped("paused",account))


def pause(db, account, reason):
    if re.search("验证|登录|访问受限|操作频繁|环境异常",reason):
        # 同一微信会话的访问限制不能通过切换公众号继续请求。
        set_value(db,"access_pause",account+" 需要人工检查微信访问状态")
    set_value(db,scoped("paused",account),reason[:150])


def resume(db, account):
    for key in ("next_feed","next_scan"):
        set_value(db,scoped(key,account),0)
    set_value(db,scoped("paused",account),"")
    if value(db,"access_pause").startswith(account+" "):
        set_value(db,"access_pause","")


def counts(db, target, account):
    return db.execute("""SELECT count(*),count(NULLIF(p.body,'')),
        count(CASE WHEN p.body<>'' AND r.due=0 THEN 1 END)
        FROM posts p LEFT JOIN post_accounts a ON a.url=p.url
        LEFT JOIN receipts r ON p.url=r.url AND r.target=?
        WHERE coalesce(a.account,?)=?""",(target,ACCOUNT,account)).fetchone()


def post_status(target, token, payload):
    try:
        base = LOCAL if target == LOCAL else origin(target)
        req = Request(base+API+"/status",data=json.dumps(payload,ensure_ascii=False).encode(),
                      headers={"Content-Type":"application/json","Authorization":"Bearer "+token})
        with build_opener(NoRedirect).open(req, timeout=3):
            pass
    except (OSError, ValueError, HTTPException):
        pass


def heartbeat(db, target, token, account):
    if not target or not token:
        return
    now = int(time.time())
    if now < int(value(db,"next_heartbeat","0")):
        return
    total,ready,sent = counts(db,target,account)
    payload = dict(Account=account, Ready=ready-sent, Pending=total-ready,
                   Paused=bool(pause_reason(db,account)))
    set_value(db,"next_heartbeat",now+90)
    try:
        threading.Thread(target=post_status,args=(target,token,payload),daemon=True).start()
    except RuntimeError:
        pass


def report(db,target, account=ACCOUNT):
    total,ready,sent = counts(db,target,account)
    failure = db.execute("""SELECT r.state FROM receipts r LEFT JOIN post_accounts a ON a.url=r.url
        WHERE target=? AND due>0 AND coalesce(a.account,?)=? ORDER BY r.rowid DESC LIMIT 1""",
        (target,ACCOUNT,account)).fetchone()
    if failure:
        print("待重试，最近上送错误",failure[0])
    if value(db,scoped("feed_message",account)):
        print(value(db,scoped("feed_message",account)))
    print(account,"当前目标",target or "仅本机缓存","链接",total,"已有正文",ready,"目标已处理",sent,
          "采集暂停原因",pause_reason(db,account) or "无",flush=True)


def main():
    import msvcrt
    parser=argparse.ArgumentParser(description="微信公众号本地采集")
    parser.add_argument("--account",choices=ACCOUNTS,default=ACCOUNT,help="当前微信窗口对应的公众号")
    parser.add_argument("--configure",action="store_true")
    destination=parser.add_mutually_exclusive_group()
    destination.add_argument("--local",action="store_true",help="仅向本机知识库提交")
    destination.add_argument("--cache-only",action="store_true",help="保存到正式队列，不读取配置或上送")
    mode=parser.add_mutually_exclusive_group()
    mode.add_argument("--scan",action="store_true",help="遍历已打开的专用历史消息窗口")
    mode.add_argument("--auto-scan",action="store_true",help="搜索指定公众号并遍历历史列表")
    mode.add_argument("--current",action="store_true",help="只读微信内置浏览器中已打开的原文")
    mode.add_argument("--trial",type=int,metavar="N",help="单轮试采 1 至 5 篇，独立缓存，禁止上送")
    mode.add_argument("--auto-trial",type=int,metavar="N",help="自动启动微信、搜索公众号、进入列表并试采")
    parser.add_argument("--loop",action="store_true",help="持续运行")
    parser.add_argument("--resume",action="store_true",help="人工处理验证或页面异常后恢复")
    parser.add_argument("--feed",type=Path,help="仅含已授权 HTTPS RSS/Atom 地址的本地文件")
    parser.add_argument("--html",type=Path,help="已保存的微信原文 HTML 文件")
    parser.add_argument("--links",type=Path,help="UTF-8 微信文章链接文件")
    parser.add_argument("--status",action="store_true")
    args=parser.parse_args()
    HOME.mkdir(parents=True,exist_ok=True)
    if args.trial is not None or args.auto_trial is not None:
        auto = args.auto_trial is not None
        limit = args.auto_trial if auto else args.trial
        if not 1 <= limit <= 5 or any(v for k,v in vars(args).items() if k not in {"trial","auto_trial","account"}):
            parser.error("试采参数仅可单独使用，篇数为 1 至 5")
        with open(HOME/"run.lock","a+b") as lock:
            try:
                msvcrt.locking(lock.fileno(),msvcrt.LK_NBLCK,1)
            except OSError:
                raise SystemExit("已有采集进程运行")
            run_trial(limit,auto,args.account)
        return
    if args.configure:
        if args.cache_only or args.status:
            parser.error("配置、仅缓存和查看状态不能同时使用")
        configure()
        return
    target, token = ("","") if args.cache_only else settings(args.local)
    account = args.account
    with closing(connect(HOME/"cache.db")) as db:
        if args.status:
            report(db,target,account)
            return
        with open(HOME/"run.lock","a+b") as lock:
            try:
                msvcrt.locking(lock.fileno(),msvcrt.LK_NBLCK,1)
            except OSError:
                raise SystemExit("已有采集进程运行")
            if args.links:
                enqueue(db,(s.strip() for s in args.links.read_text(encoding="utf-8-sig").splitlines() if s.strip()),account)
            if args.html:
                import_html(db,args.html,account)
            if args.resume:
                resume(db,account)
            if args.current:
                print(f"请在 12 秒内切到微信内置浏览器中已打开的{args.account}公众号原文。",flush=True)
                time.sleep(12)
            elif args.scan:
                print(f"请在 12 秒内切到专用的{args.account}历史消息窗口，其他窗口不会被操作。",flush=True)
                time.sleep(12)
            client = None
            while True:
                if args.loop and target:
                    heartbeat(db,target,token,account)
                try:
                    if not pause_reason(db,account):
                        if args.feed:
                            check_feed(db,args.feed,account)
                        waiting=waiting_link(db,account)
                        if args.current:
                            from native import NativeClient
                            save(db,NativeClient(account).current(),account)
                        elif waiting:
                            finish_link(db,*waiting,account=account)
                        elif (args.scan or args.auto_scan) and time.time()>=int(value(db,scoped("next_scan",account),"0")):
                            from native import NativeClient
                            if client is None:
                                client = NativeClient(account)
                                if args.auto_scan:
                                    from auto_start import open_history
                                    open_history(client)
                            scan(db,client)
                            end = value(db,scoped("at_end",account)) == "1"
                            set_value(db,scoped("next_scan",account),int(time.time())+(3600 if end else 120))
                except (RuntimeError, ValueError) as exc:
                    pause(db,account,str(exc))
                if target:
                    flush(db,target,token,only_account=account)
                report(db,target,account)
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
