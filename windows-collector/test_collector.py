import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import collector as c


URL = "https://mp.weixin.qq.com/s/demo"
BODY = "这是一段合成的测试正文，仅供测试使用。" * 4
POST = dict(Account=c.ACCOUNT, Title="测试文章", URL=URL, Original=BODY, Published="")


class FakeClient:
    last_text = BODY

    def __init__(self):
        self.visits = []
        self.pos = 0

    def page(self):
        return [["a","b"],["b","c"]][self.pos]

    def copy_link(self, title):
        self.visits.append(title)
        return URL + title + "?key=private"

    def next_page(self):
        if self.pos == 1:
            return False
        self.pos += 1
        return True

    def rewind(self):
        self.pos = 0


class CollectorTest(unittest.TestCase):
    def test_subpath(self):
        self.assertEqual(c.origin("https://EXAMPLE.test/law/") + c.API,
                         "https://example.test/law/api/collector/wechat")
        self.assertEqual(c.origin("http://EXAMPLE.test/law/") + c.API,
                         "http://example.test/law/api/collector/wechat")
        for target in ("http://example.test:8080/law", "https://example.test/law/../admin",
                       "https://example.test/law?secret=x", "https://example.test/law#token"):
            with self.assertRaises(ValueError):
                c.origin(target)

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.db = c.connect(self.root/"cache.db")
        self.addCleanup(lambda: self.db.close())

    def test_scope(self):
        for url in ("http://mp.weixin.qq.com/s/a","https://mp.weixin.qq.com.evil.test/s/a",
                    "https://xinwen.bjd.com.cn/s/a","https://www.court.gov.cn/s/a"):
            with self.assertRaises(ValueError):
                c.save(self.db, dict(POST, URL=url))
        for extra in (dict(Account="其他公众号"),dict(Cookie="fake")):
            with self.assertRaises(ValueError):
                c.save(self.db, dict(POST,**extra))
        self.assertEqual(c.canonical(URL+"?key=private#fragment"),URL)
        self.assertEqual(c.canonical("https://mp.weixin.qq.com/s?mid=1&idx=2&__biz=abc&sn=s&key=private"),
                         "https://mp.weixin.qq.com/s?__biz=abc&idx=2&mid=1&sn=s")
        for bad in ("http://server","https://token@server","https://site/a","https://site?q=a"):
            with self.assertRaises(ValueError):
                c.origin(bad)

    def test_scan_and_resume(self):
        ui=FakeClient()
        c.scan(self.db,ui,limit=1,delay=0)
        self.db.close()
        self.db=c.connect(self.root/"cache.db")
        c.scan(self.db,ui,delay=0)
        self.assertEqual(c.value(self.db,"at_end"),"1")
        c.scan(self.db,ui,delay=0)
        self.assertEqual(ui.visits,["a","b","c"])
        self.assertEqual(self.db.execute("SELECT COUNT(*) FROM posts").fetchone()[0],3)

    def test_failure_then_retry(self):
        c.save(self.db,POST)
        c.save(self.db,dict(POST,URL=URL+"?key=private"))
        sent=[]
        def send(target,token,data):
            sent.append((target,data))
            return "HTTP 503" if len(sent)==1 else "inserted"
        with patch("time.time",return_value=90):
            for _ in range(2):
                c.flush(self.db,"target","key",send,0)
        self.assertEqual(len(sent),1)
        with patch("time.time",return_value=151):
            for target in ("target","target","other"):
                c.flush(self.db,target,"key",send,0)
        self.assertEqual(sent, [("target",POST),("target",POST),("other",POST)])

    def test_pending_saved_on_challenge(self):
        def challenge(url):
            raise RuntimeError("微信要求访问验证")
        with self.assertRaises(RuntimeError):
            c.finish_link(self.db,URL,"测试文章",get=challenge)
        self.assertEqual(self.db.execute("SELECT body FROM posts").fetchone()[0],"")
        c.finish_link(self.db,URL,"测试文章",BODY)
        self.assertEqual(self.db.execute("SELECT body FROM posts").fetchone()[0],BODY)

    def test_feed_only_links(self):
        rss='<rss><channel><item><link>'+URL+'?key=private</link></item><item><link>https://www.court.gov.cn/a</link></item></channel></rss>'
        atom='<feed xmlns="urn:test"><entry><link href="'+URL+'"/></entry></feed>'
        for raw in (rss,atom):
            self.assertEqual(c.feed_links(raw.encode()),[URL])
        with self.assertRaises(ValueError):
            c.feed_links(b"<!DOCTYPE xml><xml/>")

    def test_offline_html(self):
        path=self.root/"post.html"
        path.write_text(f'<meta property="og:url" content="{URL}?key=private"><h1 id="activity-name">测试文章</h1><a id="js_name">最高人民法院</a><div id="js_content">{BODY}</div>',encoding="utf8")
        c.import_html(self.db,path)
        self.assertEqual(self.db.execute("SELECT url,body FROM posts").fetchone(),(URL,BODY))

    @unittest.skipUnless(os.name=="nt","需要 Windows DPAPI")
    def test_encrypted_config(self):
        with patch.object(c,"HOME",self.root),patch("builtins.input",return_value="https://example.test"),patch.object(c,"getpass",return_value="k"*40):
            c.configure()
            self.assertNotIn(b"k"*40,(self.root/"target.dpapi").read_bytes())
            self.assertEqual(c.settings(False),("https://example.test","k"*40))
