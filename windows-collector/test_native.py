"""纯模拟，不加载 UIA、不操作真实微信及系统剪贴板。"""
from types import SimpleNamespace
import unittest
from unittest.mock import patch

import native


ACCOUNT = "最高人民法院"
TITLE = "测试案例"
HISTORY = "历史消息"
ARTICLE = "https://mp.weixin.qq.com/s/real-test-link"
TEXT = "这是仅供离线测试的模拟正文。" * 12


class Node:
    def __init__(self, role, name, children=None, invoke=None, hidden=False, text=""):
        self.element_info = SimpleNamespace(control_type=role, name=name)
        self._children = children or []
        self.hidden = hidden
        self.iface_invoke = SimpleNamespace(Invoke=invoke)
        self.iface_text = SimpleNamespace(DocumentRange=SimpleNamespace(GetText=lambda n: text[:n]))

    def children(self, control_type=None):
        return [n for n in self._children if not control_type or n.element_info.control_type == control_type]

    def descendants(self, control_type=None):
        result = []
        for child in self._children:
            if not control_type or child.element_info.control_type == control_type:
                result.append(child)
            result.extend(child.descendants(control_type))
        return result

    def is_visible(self):
        return not self.hidden

    def is_enabled(self):
        return True

    def rectangle(self):
        return SimpleNamespace(left=0, top=0, right=400, bottom=600)


class Sim:
    def is_web(self, ref):
        return False

    def __init__(self):
        self.title, self.account, self.body = HISTORY, ACCOUNT, TEXT
        self.menu, self.dupe, self.no_doc = False, False, False
        self.actions = []
        self.CurrentVerticalScrollPercent = 0
        self.CurrentVerticalViewSize = 45
        self.CurrentVerticallyScrollable = True
        self.root_reads = 0
        self.terminal = True

    def front(self):
        return 15, 101, self.title

    def SetScrollPercent(self, x, y):
        assert x == -1
        self.CurrentVerticalScrollPercent = y

    def action(self, label, new_title, show_menu=False):
        def invoke():
            self.actions.append(label)
            self.title = new_title
            self.menu = show_menu
        return invoke

    def root(self, hwnd):
        self.root_reads += 1
        content = [Node("Text", self.account)]
        doc = Node("Pane" if self.no_doc else "Document", self.title, content)
        doc.iface_scroll = self
        controls = [doc]
        if self.title == HISTORY:
            start = round(self.CurrentVerticalScrollPercent / 50)
            for title in [TITLE, "第二篇", "第三篇", "第四篇"][start:start+2]:
                content.append(Node("Hyperlink", title, invoke=self.action("标题", title)))
            content.append(Node("Hyperlink", "不可见", hidden=True))
            if self.dupe:
                content.append(Node("Hyperlink", TITLE))
            if start == 2 and self.terminal:
                content.append(Node("Text", "没有更多了"))
        else:
            content.append(Node("Text", self.title))
            if self.body:
                content.append(Node("Group", "文章正文", text=self.body))
            controls.append(Node("Button", "更多", invoke=self.action("更多", self.title, True)))
            controls.append(Node("Button", "返回", invoke=self.action("返回", HISTORY)))
            if self.menu:
                controls.append(Node("MenuItem", "复制链接", invoke=self.action("复制链接", self.title)))
        return Node("Window", self.title, controls)

    def copy(self, invoke, pid, verify):
        invoke()
        verify()
        return ARTICLE


class NativeTest(unittest.TestCase):
    def test_registered_install(self):
        with patch.object(native, "_registered_dirs", return_value=[r"D:\Weixin"]):
            app = SimpleNamespace(name=lambda:"Weixin.exe", pid=21, exe=lambda:r"D:\Weixin\Weixin.exe")
            self.assertEqual(native._trusted(app), 21)
            for bad in (r"D:\WeixinFake\Weixin.exe", r"D:\Weixin\download\Weixin.exe"):
                app.exe = lambda: bad
                with self.assertRaises(RuntimeError):
                    native._trusted(app)

    def test_current(self):
        def item(key, label):
            n = Node("Text", label)
            n.element_info.automation_id = key
            return n
        doc = item("RootWebArea",TITLE)
        doc.is_visible = lambda: True
        doc.iface_value = SimpleNamespace(CurrentValue=ARTICLE+"?pass_ticket=private")
        name = item("js_name",ACCOUNT)
        article, body = item("js_article",""),item("js_content","")
        article.children = lambda **kw:[item("","2026年12月22日 15:00")]
        body.descendants = lambda **kw:[item("",TEXT),item("","第二段")]
        doc.descendants = lambda:[article, item("activity-name",TITLE), name,body]
        self.sim.title = "微信"
        self.sim.psutil = SimpleNamespace(Process=lambda pid:SimpleNamespace(name=lambda:"WeChatAppEx.exe"))
        self.sim.root = lambda hwnd: SimpleNamespace(descendants=lambda **kw:[doc])
        self.assertEqual(self.c.current(), dict(Account=ACCOUNT, Title=TITLE, URL=ARTICLE,
                          Original=TEXT+"\n第二段", Published="2026-12-22 15:00:00"))
        name.element_info.name = "其他公众号"
        with self.assertRaises(RuntimeError):
            self.c.current()
        name.element_info.name = ACCOUNT
        self.sim.psutil.Process = lambda pid:SimpleNamespace(name=lambda:"Weixin.exe")
        with self.assertRaises(RuntimeError):
            self.c.current()
        self.assertFalse(self.sim.actions)

    def test_trusted_webview(self):
        def process(name, location, parent=None):
            return SimpleNamespace(name=lambda: name, exe=lambda: location,
                                   parent=lambda: parent, pid=21)
        app = process("Weixin.exe", r"D:\Apps\Weixin\Weixin.exe")
        web = process("WeChatAppEx.exe", r"D:\Apps\Weixin\Plugins\WeChatAppEx.exe", app)
        with patch.dict("os.environ", {"WECHAT_INSTALL_DIR": r"D:\Apps\Weixin"}, clear=True):
            self.assertEqual(native._trusted(web), 21)
            for bad in (process("WeChatAppEx.exe", web.exe()),
                        process("WeChatAppEx.exe", r"D:\Apps\WeixinFake\WeChatAppEx.exe", app),
                        process("WeChatAppEx.exe", web.exe(), process("other.exe", "other.exe")),
                        process("Weixin.exe", r"D:\Downloads\Weixin.exe")):
                with self.assertRaises(RuntimeError):
                    native._trusted(bad)

    def setUp(self):
        self.sim = Sim()
        with patch.object(native, "_Windows", return_value=self.sim):
            self.c = native.NativeClient(ACCOUNT)

    def test_copy(self):
        self.assertEqual(self.c.page(), [TITLE, "第二篇"])
        self.assertEqual(self.c.copy_link(TITLE), ARTICLE)
        self.assertEqual(self.sim.actions, ["标题", "更多", "复制链接", "返回"])
        self.assertEqual(self.c.last_text, TEXT)
        self.sim.body = ""
        self.assertEqual(self.c.copy_link("第二篇"), ARTICLE)
        self.assertEqual(self.c.last_text, "")

    def test_reject_before_inspection(self):
        for title in ("微信", "未知窗口", "登录", "微信安全验证"):
            self.sim.title = title
            with self.assertRaises(RuntimeError):
                self.c.page()
        self.assertEqual(self.sim.root_reads, 0)

    def test_uncertain_no_click(self):
        self.c.page()
        for key, value in (("account", ACCOUNT+"分院"), ("dupe", True), ("no_doc", True)):
            old = getattr(self.sim, key)
            setattr(self.sim, key, value)
            with self.assertRaises(RuntimeError):
                self.c.copy_link(TITLE)
            setattr(self.sim, key, old)
        self.sim.CurrentVerticalScrollPercent = 50
        with self.assertRaises(RuntimeError):
            self.c.copy_link("第二篇")
        self.assertEqual(self.sim.actions, [])

    def test_stop_verification(self):
        self.c.page()
        self.sim.body = "访问验证" + TEXT
        with self.assertRaisesRegex(RuntimeError, "验证"):
            self.c.copy_link(TITLE)
        self.assertEqual(self.sim.actions, ["标题"])
        self.assertEqual(self.c.last_text, "")

    def test_scroll_and_rewind(self):
        self.c.page()
        self.assertTrue(self.c.next_page())
        self.assertEqual(self.c.page(), ["第二篇", "第三篇"])
        self.assertTrue(self.c.next_page())
        self.assertEqual(self.c.page(), ["第三篇", "第四篇"])
        self.assertFalse(self.c.next_page())
        self.sim.terminal = False
        with self.assertRaisesRegex(RuntimeError, "末尾"):
            self.c.next_page()
        self.c.rewind()
        self.assertEqual(self.c.page(), [TITLE, "第二篇"])
        self.sim.CurrentVerticallyScrollable = False
        with self.assertRaises(RuntimeError):
            self.c.rewind()

    def test_url(self):
        self.assertEqual(native._url(ARTICLE+"#rd"), ARTICLE)
        long = "https://mp.weixin.qq.com/s?__biz=abc&mid=123&idx=2&sn=abc"
        self.assertEqual(native._url(long), long)
        for value in ("", "无关内容", "http://mp.weixin.qq.com/s/test",
                      "https://mp.weixin.qq.com.example.com/s/test",
                      "https://mp.weixin.qq.com/s?mid=123", ARTICLE+" extra"):
            with self.assertRaises(RuntimeError):
                native._url(value)

    def test_clipboard_rejects_other_process(self):
        windows = native._Windows.__new__(native._Windows)
        seq = iter([1, 2])
        windows.sequence = lambda: next(seq)
        windows.clip = SimpleNamespace(GetClipboardOwner=lambda: 9)
        windows._pid = lambda _: 999
        with self.assertRaisesRegex(RuntimeError, "剪贴板来源"):
            windows.copy(lambda: None, 101, lambda: None)


if __name__ == "__main__":
    unittest.main()
