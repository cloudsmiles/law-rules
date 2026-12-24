"""离线回放八个公众号；仅使用临时 SQLite 和模拟 UI。"""
import json
from pathlib import Path
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

import auto_start
import candidates
import collector as c
import native
from article import parse_page
from local_labels import Label, official_row
from test_collector import BODY, POST, URL
from test_history import History, Node, item


OTHER = "山东高法"


class AccountsTest(unittest.TestCase):
    def setUp(self):
        temp = TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.home = Path(temp.name)
        self.cache = self.home/"cache.db"
        self.db = c.connect(self.cache)
        self.addCleanup(self.db.close)

    def test_candidates_are_independent(self):
        row = dict(account=OTHER, url=URL+"?key=private", title="参考标题", date=None,
                   source="https://example.org/citation", evidence="公开引用")
        with c.closing(candidates.connect(self.home/"candidates.db")) as queue:
            self.assertEqual(queue.execute("SELECT COUNT(*) FROM accounts").fetchone(),(8,))
            self.assertEqual(candidates.ingest(queue,{"candidates":[row,row]}),1)
            self.assertEqual(candidates.ingest(queue,{"candidates":[row]}),0)
            self.assertEqual(c.counts(self.db,"",OTHER),(0,0,0))
            self.assertEqual(list(candidates.status(queue,self.cache,OTHER)),
                             [(OTHER,[(URL,"参考标题",row["source"])],0)])
            with self.assertRaises(ValueError):
                candidates.ingest(queue,{"candidates":[dict(row,url=URL+"2"),dict(row,account=c.ACCOUNT)]})
            self.assertEqual(queue.execute("SELECT COUNT(*) FROM candidates").fetchone(),(1,))
            c.save(self.db,dict(POST,Account=OTHER))
            self.assertEqual(list(candidates.status(queue,self.cache,OTHER)),[(OTHER,[],1)])

    def test_scoped_pending_and_upload(self):
        c.enqueue(self.db,[URL],OTHER)
        self.assertIsNone(c.waiting_link(self.db,c.ACCOUNT))
        self.assertEqual(c.waiting_link(self.db,OTHER),(URL,""))
        with self.assertRaisesRegex(ValueError,"署名"):
            c.finish_link(self.db,URL,"",get=lambda _:POST,account=OTHER)
        with self.assertRaises(ValueError):
            c.save(self.db,POST)
        c.save(self.db,dict(POST,Account=OTHER))
        c.save(self.db,dict(POST,URL=URL+"2"))
        sent=[]
        c.flush(self.db,"server","token",lambda _,__,data:sent.append(data) or "inserted",
                delay=0,only_account=OTHER)
        self.assertEqual(sent,[dict(POST,Account=OTHER)])
        self.assertEqual(c.counts(self.db,"server",OTHER),(1,1,1))
        self.assertEqual(c.counts(self.db,"server",c.ACCOUNT),(1,1,0))

    def test_preserve_legacy_rows(self):
        with self.db:
            self.db.execute("INSERT INTO posts(url,title,body) VALUES(?,?,?)",(URL,"旧版正文",BODY))
            self.db.execute("INSERT INTO posts(url,title) VALUES(?,?)",(URL+"2",""))
        self.assertEqual(c.counts(self.db,"",c.ACCOUNT),(2,1,0))
        self.assertEqual(c.counts(self.db,"",OTHER),(0,0,0))
        self.assertEqual(c.waiting_link(self.db,c.ACCOUNT),(URL+"2",""))
        with self.assertRaises(ValueError):
            c.enqueue(self.db,[URL+"2"],OTHER)

    def test_resume_and_challenge(self):
        c.pause(self.db,OTHER,"文章署名不匹配")
        c.resume(self.db,c.ACCOUNT)
        self.assertTrue(c.pause_reason(self.db,OTHER))
        self.assertFalse(c.pause_reason(self.db,c.ACCOUNT))
        c.pause(self.db,c.ACCOUNT,"微信要求登录或访问验证")
        c.resume(self.db,OTHER)
        self.assertTrue(c.pause_reason(self.db,OTHER))
        c.resume(self.db,c.ACCOUNT)
        self.assertFalse(c.pause_reason(self.db,OTHER))
        self.assertFalse(c.pause_reason(self.db,c.ACCOUNT))

    def test_heartbeat(self):
        c.enqueue(self.db,[URL],OTHER)
        c.save(self.db,dict(POST,URL=URL+"2",Account=OTHER))
        c.save(self.db,dict(POST,URL=URL+"3"))
        c.pause(self.db,OTHER,"原文信息不得上报")
        with patch.object(c.threading,"Thread") as thread:
            c.heartbeat(self.db,"","",OTHER)
            thread.assert_not_called()
            for now in [100,150,189,190]:
                with patch("time.time",return_value=now):
                    c.heartbeat(self.db,"https://example.org/law","token",OTHER)
            self.assertEqual(thread.call_count,2)
            args=thread.call_args.kwargs["args"]
            self.assertEqual(args[-1],dict(Account=OTHER,Ready=1,Pending=1,Paused=True))
        with patch.object(c,"build_opener") as opener:
            opener.return_value.open.side_effect=OSError
            c.post_status(*args)
            req=opener.return_value.open.call_args.args[0]
            self.assertEqual(req.full_url,"https://example.org/law/api/collector/wechat/status")
            self.assertEqual(req.get_header("Authorization"),"Bearer token")
            self.assertEqual(json.loads(req.data),args[-1])

    def test_all_signatures_and_manual_html(self):
        path = self.home/"example.html"
        for n, account in enumerate(c.ACCOUNTS):
            url = URL+str(n)
            raw = (f'<meta property="og:url" content="{url}"><h1 id="activity-name">同名案例</h1>'
                   f'<a id="js_name">{account}</a><div id="js_content">{BODY}</div>').encode()
            self.assertEqual(parse_page(raw,url)["Account"],account)
            path.write_bytes(raw)
            with self.assertRaisesRegex(ValueError,"署名"):
                c.import_html(self.db,path,c.ACCOUNTS[n-1])
            c.import_html(self.db,path,account)
        self.assertEqual(self.db.execute("SELECT count(distinct account) FROM post_accounts").fetchone(),(8,))
        with self.assertRaises(RuntimeError):
            parse_page(raw.replace(account.encode(),"最高判例研究".encode()),url)

    def test_ocr_does_not_pick_contacts(self):
        box=Label("搜索",90,30,18)
        for account in c.ACCOUNTS:
            row=Label(account+"公众号",100,140,14)
            self.assertEqual(official_row([row],box,account),row)
            self.assertIsNone(official_row([Label("群聊",70,100,14),row],box,account))
        with self.assertRaises(RuntimeError):
            native.NativeClient("最高判例研究")

    def test_trial_and_official_cache(self):
        for index, account in enumerate(c.ACCOUNTS):
            ui = History()
            ui.account_name=account
            ui.address=lambda i:URL+str(index)
            def root(hwnd):
                if ui.page_id is not None:
                    win=History.root(ui,hwnd)
                    author=next(n for n in win.descendants() if n.element_info.automation_id=="js_name")
                    author.iface_invoke.Invoke=lambda:ui.select(None)
                    return win
                doc=item("Document",account,"RootWebArea",[
                    item("Text","中华人民共和国最高人民法院" if index==0 else account),
                    item("TabItem","文章"),
                    item("Button","测试文章1 阅读 100 赞 1",invoke=lambda:ui.select(1)),
                ],"weixin://resourceid/profile")
                return Node("Window","微信",[doc])
            ui.root=root
            with patch.object(native,"_Windows",return_value=ui), patch.object(c,"HOME",self.home), \
                 patch.object(c,"settings",side_effect=AssertionError), patch.object(c,"flush",side_effect=AssertionError), \
                 patch.object(c,"build_opener",side_effect=AssertionError), patch("time.sleep"), \
                 patch.object(auto_start,"_launch",side_effect=AssertionError), patch("builtins.print"):
                with patch("sys.argv",["collector.py","--auto-trial","1","--account",account]):
                    c.main()
                self.assertEqual(c.counts(self.db,"",account),(0,0,0))
                self.assertTrue(any(f"<h1>{account}</h1>" in path.read_text(encoding="utf-8")
                                    for path in self.home.glob("trial-*/index.html")))
                with patch("sys.argv",["collector.py","--auto-scan","--cache-only","--account",account]), \
                     patch.object(native.NativeClient,"next_page",return_value=False):
                    c.main()
                self.assertEqual(c.counts(self.db,"",account),(1,1,0))
                self.assertEqual(c.value(self.db,c.scoped("at_end",account)),"1")
