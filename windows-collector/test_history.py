"""重放内置网页控件，测试正式试采入口。不会启动微信或访问网络。"""
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch
import sqlite3
import tempfile
import unittest

import collector as c
import native
import auto_start
from local_labels import Label, official_row
from test_native import Node, Sim


def item(role, label, key="", children=None, url="", invoke=None):
    node = Node(role, label, children=children, invoke=invoke)
    node.element_info.automation_id = key
    node.iface_value = SimpleNamespace(CurrentValue=url)
    return node


class History(Sim):
    profile = "https://mp.weixin.qq.com/mp/profile_ext?action=home&__biz=MzA3MjEwNzYzOQ%3D%3D"
    page_id = None
    challenge_at = None
    duplicate = False
    same_body = False
    account_name = c.ACCOUNT

    def __init__(self):
        super().__init__()
        self.title = "微信"
        self.psutil = SimpleNamespace(Process=lambda pid:SimpleNamespace(name=lambda:"WeChatAppEx.exe"))

    def is_web(self, ref):
        return True

    def select(self, index):
        self.actions.append(index if index is not None else "返回")
        self.page_id = index

    def SetScrollPercent(self, x, y):
        super().SetScrollPercent(x,y)
        self.actions.append("翻页")

    def address(self, i):
        return f"https://mp.weixin.qq.com/s/test{1 if self.duplicate else i}?scene=1&key=secret"

    def root(self, hwnd):
        i = self.page_id
        if i is None:
            start = 1 + round(self.CurrentVerticalScrollPercent / 50)
            links = [item("Hyperlink", "无关跳转", url="https://example.org/")]
            for j in (start,start+1):
                links.append(item("Hyperlink",f"测试文章{j}",url=self.address(j),invoke=lambda j=j:self.select(j)))
            doc = item("Document",c.ACCOUNT,"RootWebArea",links,self.profile)
            doc.iface_scroll = self
            return Node("Window","微信",[doc])
        if i == self.challenge_at:
            return Node("Window","微信",[item("Document","访问验证","RootWebArea",
                                               url="https://mp.weixin.qq.com/mp/wappoc_appmsgcaptcha")])
        title = f"测试文章{i}"
        number = 1 if self.same_body else i
        body = item("Group","","js_content",[item("Text",f"第{number}篇合成正文，仅用于试采测试。"*6)])
        article = item("Group","","js_article",[
            item("Text",title,"activity-name"),item("Button",self.account_name,"js_name"),
            item("Text","2026年12月22日 15:00"),body])
        doc = item("Document",title,"RootWebArea",[article],self.address(i))
        back = item("Button","点按该按钮可后退，点按上下文菜单可查看历史记录",invoke=lambda:self.select(None))
        return Node("Window","微信",[back,doc])


class HistoryTests(unittest.TestCase):
    def setUp(self):
        self.ui = History()
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.home = Path(temp.name)

    def trial(self):
        with patch.object(native, "_Windows", return_value=self.ui), patch.object(c,"HOME",self.home), \
             patch("sys.argv",["collector.py","--trial","3"]), patch("time.sleep"), \
             patch.object(c,"settings",side_effect=AssertionError), patch.object(c,"flush",side_effect=AssertionError), \
             patch.object(c,"build_opener",side_effect=AssertionError):
            c.main()

    def results(self):
        self.assertFalse((self.home/"cache.db").exists())
        with c.closing(sqlite3.connect(next(self.home.glob("trial-*/cache.db")))) as db:
            return db.execute("SELECT title,published,url FROM posts ORDER BY rowid").fetchall()

    def test_three_articles_two_screens(self):
        self.trial()
        self.assertEqual(self.ui.actions,[1,"返回",2,"返回","翻页",3,"返回"])
        self.assertEqual(self.results(),[(f"测试文章{i}","2026-12-22 15:00:00",
                                         f"https://mp.weixin.qq.com/s/test{i}") for i in (1,2,3)])

    def test_challenge_preserves_first(self):
        self.ui.challenge_at = 2
        with self.assertRaisesRegex(RuntimeError,"验证"):
            self.trial()
        self.assertEqual(self.ui.actions,[1,"返回",2])
        self.assertEqual(len(self.results()),1)

    def test_unrelated_profile(self):
        self.ui.profile = self.ui.profile.replace("MzA3","OTHER")
        with self.assertRaisesRegex(RuntimeError,"账号标识"):
            self.trial()
        self.assertEqual(self.ui.actions,[])

    def test_repeat_is_not_success(self):
        self.ui.duplicate = True
        with self.assertRaisesRegex(RuntimeError,"重复"):
            self.trial()
        self.assertEqual(len(self.results()),1)

    def test_duplicate_content_is_not_success(self):
        self.ui.same_body = True
        with self.assertRaisesRegex(RuntimeError,"未达到目标"):
            self.trial()

    def test_wrong_author_stops_before_save(self):
        self.ui.account_name = "其他公众号"
        with self.assertRaisesRegex(RuntimeError,"署名"):
            self.trial()
        self.assertEqual(self.results(),[])

    def test_no_upload_arguments_in_trial(self):
        with patch.object(c,"HOME",self.home), patch("sys.argv",["collector.py","--trial","3","--loop"]), \
             patch.object(c,"settings",side_effect=AssertionError), patch("sys.stderr"):
            with self.assertRaises(SystemExit) as stopped:
                c.main()
        self.assertEqual(stopped.exception.code,2)

    def test_desktop_search_through_three_cards(self):
        ui = self.ui
        ui.stage="main"
        def go(stage, index=None):
            ui.actions.append(stage)
            ui.stage,ui.page_id=stage,index
        def root(hwnd):
            if ui.stage=="main":
                return Node("Window","微信")
            if ui.stage=="article":
                win=History.root(ui,hwnd)
                author=next(n for n in win.descendants() if n.element_info.automation_id=="js_name")
                author.iface_invoke.Invoke=lambda:go("profile")
                return win
            if ui.stage=="results":
                doc=item("Document","最高人民法院公众号 - 搜一搜","RootWebArea",[
                    item("Button","最高人民法院官网"),
                    item("Button","最高人民法院，公众号，官方账号",invoke=lambda:go("profile"))
                ],"weixin://resourceid/search")
            else:
                cards=[item("Button",f"测试文章{i} 阅读\u20061.2万\u2004赞\u20064",invoke=lambda i=i:go("article",i))
                       for i in range(1,4)]
                for card in cards[1:]:
                    card.hidden=True
                doc=item("Document",c.ACCOUNT,"RootWebArea",[
                    item("Text","中华人民共和国最高人民法院"),item("TabItem","文章"),*cards
                ],"weixin://resourceid/profile")
            return Node("Window","微信",[doc])
        ui.root=root
        ui.is_web=lambda ref:ui.stage!="main"
        def search(*args):
            ui.actions.append("search")
            return Label("搜索",100,30,17)
        with patch.object(native,"_Windows",return_value=ui), patch.object(c,"HOME",self.home), \
             patch("sys.argv",["collector.py","--auto-trial","3"]), patch("time.sleep"), \
             patch.object(auto_start,"_existing_profile",return_value=False), \
             patch.object(auto_start,"_launch",return_value=ui.front()) as launch, \
             patch.object(auto_start,"_search",side_effect=search), \
             patch("local_labels.select_official",side_effect=lambda *args:go("results")), \
             patch.object(c,"settings",side_effect=AssertionError),patch.object(c,"flush",side_effect=AssertionError):
            c.main()
        launch.assert_called_once()
        self.assertEqual(ui.actions,["search","results","profile"]+["article","profile"]*3)
        self.assertEqual(len(self.results()),3)
        page=next(self.home.glob("trial-*/index.html")).read_text(encoding="utf-8")
        self.assertEqual(page.count("<article "),3)
        self.assertNotIn("key=secret",page)

    def test_safe_selection(self):
        box=Label("搜索",90,30,18)
        contact=Label(c.ACCOUNT,100,140,14)
        self.assertIsNone(official_row([Label("联系人",70,100,14),contact],box,c.ACCOUNT))
        card=Label("最高人民法院公众号",105,180,14)
        self.assertEqual(official_row([card],box,c.ACCOUNT),card)
        with self.assertRaises(RuntimeError):
            official_row([card,Label("最高人民法院公众号",104,236,14)],box,c.ACCOUNT)

    def test_verify_public_issuer(self):
        for publisher in ("其他主体","中华人民共和国最高人民法院"):
            doc=item("Document",c.ACCOUNT,"RootWebArea",[item("Text",publisher),
                     item("TabItem","文章")],"weixin://resourceid/profile")
            self.assertEqual(native._official_doc(doc),publisher=="中华人民共和国最高人民法院")
