"""仅在专用 Windows 会话中操作前台微信的公众号历史窗口。"""
from functools import wraps
from accounts import ACCOUNTS
from datetime import datetime
import math
import ntpath
import os
import re
import time
from urllib.parse import parse_qs, urlencode, urlsplit


class _Pause(RuntimeError):
    pass


# 仅识别从最高人民法院原文确认的公开账号 ID，不保存微信会话参数。
_BIZ = "MzA3MjEwNzYzOQ=="
_BACK = {"返回", "后退", "点按该按钮可后退，点按上下文菜单可查看历史记录"}


def _profile(address, account=ACCOUNTS[0]):
    u = urlsplit(address)
    return (account == ACCOUNTS[0] and u.scheme == "https" and u.netloc == "mp.weixin.qq.com"
            and u.path in {"/mp/profile_ext", "/mp/profile", "/mp/homepage"}
            and parse_qs(u.query, keep_blank_values=True).get("__biz") == [_BIZ])


def _resource(address):
    u = urlsplit(address)
    return u.scheme == "weixin" and u.hostname == "resourceid"


def _official_doc(doc, account=ACCOUNTS[0]):
    return (_resource(doc.iface_value.CurrentValue or "") and _name(doc) == account and account in ACCOUNTS
            and (account != ACCOUNTS[0] or any(_name(n) == "中华人民共和国最高人民法院" for n in doc.descendants(control_type="Text")))
            and any(_name(n) == "文章" for n in doc.descendants(control_type="TabItem")))


def _cards(doc):
    cards = {}
    for node in doc.descendants(control_type="Button"):
        match = re.fullmatch(r"(.+?)\s+阅读\s*[\d.,+万亿]+\s*赞\s*[\d.,+万亿]*",_name(node))
        if not match:
            continue
        title = " ".join(match[1].split())
        _need(title not in cards, "列表存在同名文章，已暂停")
        cards[title] = node
    return cards


def _need(ok, message):
    if not ok:
        raise _Pause(message)


def _safe(fn):
    @wraps(fn)
    def run(*args, **kwargs):
        try:
            return fn(*args, **kwargs)
        except _Pause:
            raise
        except Exception as exc:
            # 不向调用方泄露未知窗口名、控件内容或剪贴板。
            trace=exc.__traceback__
            while trace.tb_next and trace.tb_next.tb_frame.f_globals.get("__name__") in ("native","auto_start","local_labels"):
                trace=trace.tb_next
            raise _Pause(f"微信控件接口不可用（{trace.tb_frame.f_code.co_name}:{trace.tb_lineno}，{type(exc).__name__}）") from None
    return run


def _wait(probe, reason, timeout=6):
    deadline = time.monotonic() + timeout
    while True:
        try:
            result = probe()
        except Exception as error:
            if type(error).__name__ not in {"COMError","ElementNotFoundError","NoPatternInterfaceError"}:
                raise
            result = None
        if result is not None:
            return result
        _need(time.monotonic() < deadline, reason)
        time.sleep(0.2)


def _only(nodes, reason):
    matches = list(nodes)
    _need(len(matches) == 1, reason)
    return matches[0]


def _url(text):
    _need(isinstance(text, str) and 0 < len(text) <= 4096
          and not re.search(r"[\s\x00-\x1f\x7f\\]", text), "未复制到单一文章地址")
    u = urlsplit(text)
    short = re.fullmatch(r"/s/[-_A-Za-z0-9]{1,180}", u.path)
    params = parse_qs(u.query, keep_blank_values=True)
    rules = {"__biz": r"[A-Za-z0-9+/=_-]{1,128}", "mid": r"\d{1,24}", "idx": r"\d{1,24}",
             "sn": r"[A-Za-z0-9_-]{1,128}"}
    long = u.path == "/s" and all(len(params.get(k, [])) == 1
                                  and re.fullmatch(rule,params[k][0],re.ASCII)
                                  for k,rule in rules.items())
    if not (u.scheme == "https" and u.netloc == "mp.weixin.qq.com" and (short or long)):
        fields = {k:[len(v) for v in params.get(k,())] for k in rules}
        raise _Pause(f"微信文章链接格式未通过校验，HTTPS={u.scheme=='https'}，标准路径={u.path=='/s'}，标识长度 {fields}")
    return text.split("#", 1)[0]


def _screening(label):
    _need(not re.search("扫码登录|请登录|重新登录|登录失效|登录微信|^登录$|二维码登录|登录确认|"
                        "访问验证|安全验证|验证码|环境异常|拖动滑块|完成验证|操作频繁|访问受限", label),
          "微信出现登录、验证或访问限制，请人工检查")


def _registered_dirs():
    """读取微信自身登记的安装位置，不从任意前台进程推断可信目录。"""
    if os.name != "nt":
        return []
    import winreg
    result = []
    for app in ("Weixin", "WeChat"):
        try:
            with winreg.OpenKey(winreg.HKEY_CURRENT_USER, "Software\\Tencent\\" + app) as key:
                raw, kind = winreg.QueryValueEx(key, "InstallPath")
        except OSError:
            continue
        if kind != winreg.REG_SZ or not raw:
            continue
        path = ntpath.normpath(raw.strip().strip('"'))
        if (re.fullmatch(r"[A-Za-z]:\\.+", path) and
                os.path.isfile(ntpath.join(path, app + ".exe"))):
            result.append(path)
    return result


def _trusted(process):
    """只核实当前窗口所属的微信进程链。分离出来的网页进程须有可信微信主进程。"""
    roots = [ntpath.join(os.environ[k], "Tencent", app)
             for k in ("ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA")
             if os.environ.get(k) for app in ("WeChat", "Weixin")]
    custom = os.environ.get("WECHAT_INSTALL_DIR", "")
    if custom and ntpath.isabs(custom) and ntpath.dirname(custom) != custom:
        roots.append(custom)
    registered = _registered_dirs()
    plugins = [ntpath.join(os.environ[k], "Tencent", app)
               for k in ("APPDATA", "LOCALAPPDATA") if os.environ.get(k)
               for app in ("WeChat", "Weixin", "xwechat")]

    def inside(filename, directories):
        full = ntpath.normcase(ntpath.normpath(filename))
        return any(full.startswith(ntpath.normcase(ntpath.normpath(d)).rstrip("\\") + "\\")
                   for d in directories)

    for _ in range(8):
        _need(process is not None, "无法核实微信主进程")
        name = process.name().casefold()
        _need(name in {"wechat.exe","weixin.exe","wechatappex.exe"}, "当前程序不是受支持的微信进程")
        path = process.exe()
        _need(ntpath.basename(path).casefold() == name, "微信进程路径不匹配")
        if name in {"wechat.exe","weixin.exe"}:
            exact = any(ntpath.normcase(ntpath.dirname(path)) == ntpath.normcase(d) for d in registered)
            _need(exact or inside(path, roots), "微信安装目录未确认，请配置 WECHAT_INSTALL_DIR")
            return process.pid
        _need(inside(path, roots + registered + plugins), "微信内置网页进程目录未确认")
        process = process.parent()
    raise _Pause("无法核实微信内置浏览器父进程")


class _Windows:
    """延迟导入，无桌面依赖时仍可运行模拟测试。"""
    def __init__(self):
        try:
            import ctypes
            import psutil
            import win32gui
            import win32process
            import win32clipboard
            import win32con
            from pywinauto import Desktop
        except ImportError:
            raise _Pause("需要 Windows 桌面、pywinauto、pywin32 和 psutil") from None
        self.desktop = Desktop(backend="uia")
        self.gui, self.process = win32gui, win32process
        self.psutil, self.clip = psutil, win32clipboard
        self.text_format = win32con.CF_UNICODETEXT
        self.sequence = ctypes.windll.user32.GetClipboardSequenceNumber
        self.main_pid = None

    def _pid(self, hwnd):
        return self.process.GetWindowThreadProcessId(hwnd)[1]

    def is_web(self, ref):
        return self.psutil.Process(ref[1]).name().casefold() == "wechatappex.exe"

    def front(self):
        # 只看前台窗口，先核实进程再读顶层标题。不搜索其他窗口。
        hwnd = self.gui.GetForegroundWindow()
        _need(hwnd and self.gui.IsWindowVisible(hwnd) and not self.gui.IsIconic(hwnd),
              "请将专用微信历史窗口置于前台")
        pid = self._pid(hwnd)
        main_pid = _trusted(self.psutil.Process(pid))
        _need(self.main_pid in (None, main_pid), "微信会话进程已切换")
        self.main_pid = main_pid
        title = self.gui.GetWindowText(hwnd).strip()
        title = re.sub(r" - (微信|WeChat|Weixin)$", "", title)
        return hwnd, pid, title

    def root(self, hwnd):
        return self.desktop.window(handle=hwnd).wrapper_object()

    def copy(self, invoke, pid, verify):
        # 不预读、不清空旧剪贴板，只接受点击后由同一个微信进程发布的文本。
        before = self.sequence()
        invoke()

        def changed():
            after = self.sequence()
            if after == before:
                return None
            owner = self.clip.GetClipboardOwner()
            _need(owner and self._pid(owner) == pid, "剪贴板来源不是当前微信，已暂停")
            verify()
            self.clip.OpenClipboard()
            try:
                _need(self.sequence() == after and self.clip.IsClipboardFormatAvailable(self.text_format),
                      "未能确认本次复制的链接")
                return _url(self.clip.GetClipboardData(self.text_format))
            finally:
                self.clip.CloseClipboard()

        return _wait(changed, "未收到微信复制链接事件", 3)


def _role(node):
    return node.element_info.control_type


def _name(node):
    return (node.element_info.name or "").strip()


def _visible(node, parent):
    if not node.is_visible():
        return False
    r, box = node.rectangle(), parent.rectangle()
    return (max(r.left, box.left) < min(r.right, box.right)
            and max(r.top, box.top) < min(r.bottom, box.bottom))


def _walk(root):
    stack = [(root, 0)]
    count = 0
    while stack:
        node, depth = stack.pop()
        count += 1
        _need(count <= 2200 and depth <= 26, "界面过于复杂，无法安全识别")
        if not _visible(node, root):
            continue
        role = _role(node)
        _need(role not in {"Edit", "DataGrid", "Tree", "Tab", "Window"} or node is root,
              "页面出现输入框、会话列表或弹窗，已暂停")
        label = _name(node)
        _screening(label)
        _need(label not in {"聊天", "通讯录", "会话列表", "消息列表", "发送消息", "发送给朋友"} or role == "MenuItem",
              "页面可能包含私人会话，已暂停")
        yield node
        children = node.children()
        _need(len(children) <= 1500, "无障碍树节点过多")
        stack.extend((child, depth + 1) for child in reversed(children))


def _control(nodes, role, labels, message):
    return _only((node for node in nodes if _role(node) == role and _name(node) in labels), message)


def _body(content):
    # 只接受显式标注正文的可见区域，不能用整窗全文作为正文。
    candidates = [n for n in content if _role(n) in {"Group", "Pane", "Document"}
                  and _name(n) in {"文章正文", "正文内容", "公众号文章正文"}]
    if len(candidates) != 1:
        return ""
    try:
        value = candidates[0].iface_text.DocumentRange.GetText(300001).strip()
    except Exception:
        return ""
    if not (80 <= len(value) <= 300000):
        return ""
    _screening(value)
    return value


def current_post(url, document_title, title, account, stamp, paragraphs):
    """仅保留微信原文标识。内置浏览器的完整地址可能包含登录参数。"""
    parts = urlsplit(_url(url))
    clean = "https://mp.weixin.qq.com" + parts.path
    if parts.path == "/s":
        fields = parse_qs(parts.query, keep_blank_values=True)
        _need((fields["__biz"] == [_BIZ]) == (account == ACCOUNTS[0]), "文章标识与公众号署名不符")
        clean += "?" + urlencode({k: fields[k][0] for k in ("__biz", "idx", "mid", "sn")})
    _need(account in ACCOUNTS and title and document_title == title,
          "未确认目标公众号署名和文章标题")
    _screening(title)
    body = "\n".join(s.strip() for s in paragraphs if s.strip())
    _need(40 <= len(body) <= 300000, "微信正文为空或超出限制")
    _screening(body)
    published = ""
    if stamp:
        published = datetime.strptime(stamp, "%Y年%m月%d日 %H:%M").strftime("%Y-%m-%d %H:%M:%S")
    return dict(Account=account, URL=clean, Title=title, Published=published, Original=body)


class NativeClient:
    @_safe
    def __init__(self, account: str):
        _need(account in ACCOUNTS, "公众号未登记")
        self.account = account
        self.session = _Windows()
        self.last_text = ""
        self.last_post = None
        self._shown = ()
        self._history_names = {"历史消息", "历史文章", "全部文章", "公众号历史消息", "公众号历史文章"}
        self._history_names |= {f"{account} - {label}" for label in self._history_names}
        self._history_names.add(account)
        self._end_markers = {"已无更多", "没有更多了", "已到底", "没有更多内容", "已加载全部"}

    @_safe
    def current(self):
        """只读微信内置网页，拒绝微信主窗口。不会点击、滚动或读取剪贴板。"""
        ref = self.session.front()
        _need(self.session.psutil.Process(ref[1]).name().casefold() == "wechatappex.exe",
              "请切换到微信内置浏览器中的公众号原文窗口")
        root = self.session.root(ref[0])
        doc = _only(root.descendants(control_type="Document"), "无法确认唯一的微信网页")
        _need(doc.is_visible() and doc.element_info.automation_id == "RootWebArea", "微信网页不可见")
        address = _url(doc.iface_value.CurrentValue)
        nodes = doc.descendants()
        def by_id(key):
            return _only((n for n in nodes if n.element_info.automation_id == key),
                         "未找到唯一的公众号文章控件 " + key)
        title = _name(by_id("activity-name"))
        account = _name(by_id("js_name"))
        _need(account == self.account and account in ACCOUNTS and _name(doc) == title, "文章署名或标题不符")
        article, body = by_id("js_article"), by_id("js_content")
        stamp = next((s for s in map(_name, article.children(control_type="Text"))
                      if re.fullmatch(r"\d{4}年\d{1,2}月\d{1,2}日 \d{1,2}:\d{2}", s)), "")
        # 正文子树包含屏幕以外的段落，不能按可见区域过滤。
        paragraphs = [_name(n) for n in body.descendants(control_type="Text")]
        from wechat_layout import preserve_layout
        post=current_post(address, _name(doc), title, account, stamp, paragraphs)
        post=preserve_layout(post,doc,body)
        _need(self.session.front() == ref and _url(doc.iface_value.CurrentValue) == address,
              "读取中页面已发生变化")
        return post

    def _front(self, allowed):
        hwnd, pid, title = self.session.front()
        _screening(title)
        # 微信主窗口或未知标题不得深入检查。
        _need(title in allowed and title not in {"微信", "WeChat", "Weixin"},
              "前台窗口不是指定的公众号历史页或文章")
        return hwnd, pid, title

    def _document(self, allowed):
        ref = self._front(allowed)
        root = self.session.root(ref[0])
        nodes = list(_walk(root))
        doc = _only((n for n in nodes if _role(n) == "Document"),
                    "微信没有暴露唯一的可读网页，请检查 UIA 支持")
        content = list(_walk(doc))
        _need(any(_role(n) in {"Text", "Hyperlink", "Button"} and _name(n) == self.account for n in content),
              "未核实指定公众号署名")
        _need(self._front(allowed) == ref, "页面已发生变化")
        return ref, nodes, content, doc

    def _web_doc(self, window):
        ref = self.session.front()
        _need(ref[:2] == window[:2] and self.session.is_web(ref), "微信内置网页窗口已切换")
        _screening(ref[2])
        root = self.session.root(ref[0])
        docs = root.descendants(control_type="Document")
        if not docs:
            return None
        doc = _only(docs, "微信没有暴露唯一的内置网页")
        _need(doc.is_visible() and doc.element_info.automation_id == "RootWebArea",
              "微信网页不可见")
        _screening(_name(doc))
        address = doc.iface_value.CurrentValue
        if not address or address == "about:blank":
            return None
        _need("wappoc_appmsgcaptcha" not in address, "微信要求访问验证")
        return ref, root, doc, address

    def _history(self):
        start = self.session.front()
        web = self.session.is_web(start)
        if web:
            ref, _, doc, address = _wait(lambda: self._web_doc(start), "等待历史页超时")
            if _resource(address):
                _need(_official_doc(doc,self.account),"内置公众号主页的名称或主体不匹配")
                links = _cards(doc)
                _need(links and self.session.front() == ref,"未确认稳定的公众号文章卡片")
                return ref, links, [], doc
            _need(_profile(address,self.account), f"未确认{self.account}公开账号标识，请使用微信内置公众号文章卡片列表")
            content = list(_walk(doc))
            nodes = content
            _need(self.session.front() == ref and _profile(doc.iface_value.CurrentValue,self.account),
                  "公众号列表已发生变化")
            _need(_name(doc) == self.account or any(_name(n) == self.account for n in content),
                  f"未确认{self.account}公众号名称")
        else:
            ref, nodes, content, doc = self._document(self._history_names)
            markers = self._history_names - {self.account}
            _need(ref[2] in markers or any(_name(n) in markers for n in content), "未确认公众号历史文章列表")
        _need(not any(_role(n) == "MenuItem" for n in nodes), "历史页仍有菜单未关闭")
        skip = self._history_names | self._end_markers | {
            "返回", "更多", "搜索", "关注", "查看公众号", "阅读原文", "公众号主页", "发消息", "隐私政策",
            "全部", "视频", "文章", "消息", "服务", "合集", "取消关注", "分享", "投诉"
        }
        links = {}
        for node in content:
            if _role(node) != "Hyperlink":
                continue
            title = _name(node)
            if not title or title in skip:
                continue
            if web:
                try:
                    href = node.iface_value.CurrentValue
                except Exception:
                    continue
                try:
                    u = urlsplit(_url(href))
                except (ValueError, _Pause):
                    continue
                if self.account==ACCOUNTS[0] and u.path == "/s" and parse_qs(u.query).get("__biz") != [_BIZ]:
                    continue
            _need(title not in links, "当前页有重名文章，无法安全区分")
            links[title] = node
        _need(links, "未识别到可见的历史文章链接")
        return ref, links, content, doc

    def _same_window(self, ref):
        if self.session.is_web(ref):
            return self.session.front() == ref
        return self._front({ref[2]}) == ref

    def _click(self, node, ref):
        _need(node.is_enabled() and node.is_visible(), "目标不可操作")
        action = node.iface_invoke
        _need(self._same_window(ref), "点击前窗口发生变化")
        action.Invoke()

    def _read_web_article(self, before, title, cards_mode=False):
        def opened():
            view = self._web_doc(before)
            if view is None or _profile(view[3],self.account) or _resource(view[3]):
                return None
            ref, root, doc, address = view
            parsed=urlsplit(address)
            if parsed.hostname!="mp.weixin.qq.com" or not parsed.path.startswith("/s"):
                if parsed.scheme=="weixin" or parsed.hostname=="mp.weixin.qq.com":
                    return None
                raise _Pause("微信网页尚未跳转至公众号文章")
            if " ".join(_name(doc).split()) != title:
                return None
            if parsed.path=="/s" and not all(k in parse_qs(parsed.query) for k in ("idx","__biz","mid","sn")):
                raise _Pause("微信原文缺少完整标识，已识别字段 " + " ".join(
                    k for k in ("idx","__biz","mid","sn") if k in parse_qs(parsed.query)))
            target = urlsplit(_url(address))
            if target.path == "/s" and self.account==ACCOUNTS[0]:
                _need(parse_qs(target.query).get("__biz") == [_BIZ], "目标公众号标识不匹配")
            ids = {n.element_info.automation_id for n in doc.descendants()}
            if not {"activity-name", "js_name", "js_article", "js_content"} <= ids:
                return None
            return ref, root

        ref, root = _wait(opened, "没有打开对应的微信原文，已暂停", timeout=12)
        post = self.current()
        _need(" ".join(post["Title"].split()) == title and self.session.front() == ref, "原文和历史标题不符")
        post["Title"] = title
        self.last_post = post
        print("已核对原文，正在返回公众号列表",flush=True)
        if cards_mode:
            # 此版微信的网页后退按钮不会返回公众号，使用已核实的署名入口。
            back = _only((n for n in root.descendants(control_type="Button")
                          if n.element_info.automation_id=="js_name" and _name(n)==self.account),
                         "未找到原文署名入口")
        else:
            back = _control(root.descendants(control_type="Button"), "Button", _BACK,
                            "未识别到唯一的微信网页返回按钮")
        self._click(back, ref)

        def restored():
            view = self._web_doc(before)
            if not view:
                return None
            if _resource(view[3]):
                if not _official_doc(view[2],self.account):
                    return None
                cards = _cards(view[2])
                if not cards or title not in cards:
                    return None
                length=min(len(cards),len(self._shown))
                _need(tuple(cards)[:length]==self._shown[:length],"返回后公众号卡片发生变化")
                self._shown=tuple(cards)
                return True
            if not _profile(view[3],self.account):
                return None
            if not view[2].descendants(control_type="Hyperlink"):
                return None
            active, again, _, _ = self._history()
            _need(active == before and tuple(again) == self._shown, "返回后历史列表位置发生变化")
            return True

        _wait(restored, "未能返回原公众号列表", timeout=12)
        self.last_post, self.last_text = post, post["Original"]
        return post["URL"]

    @_safe
    def page(self) -> list[str]:
        _, links, _, _ = self._history()
        self._shown = tuple(links)
        return list(self._shown)

    @_safe
    def copy_link(self, title: str) -> str:
        self.last_text = ""
        self.last_post = None
        before, links, _, doc = self._history()
        _need(tuple(links) == self._shown and title in links and title not in self._history_names,
              "文章列表已变化或目标不在当前页")
        web = self.session.is_web(before)
        cards_mode = web and _resource(doc.iface_value.CurrentValue)
        if cards_mode:
            print("读取公众号文章",title,flush=True)
            node=links[title]
            _need(node.is_enabled() and self._same_window(before),"公众号窗口已切换")
            # 原生文章列表可通过 Invoke 直接打开已加载的屏外文章。
            node.iface_invoke.Invoke()
        else:
            self._click(links[title], before)
        if web:
            return self._read_web_article(before, title, cards_mode)

        def opened():
            now = self._front({before[2], title})
            if now == before:
                return None
            return self._document({title})

        ref, nodes, content, _ = _wait(opened, "打开文章超时")
        _need(any(_name(n) == title for n in content), "文章标题未能核实")
        body = _body(content)
        more = _control(nodes, "Button", {"更多", "更多操作"}, "未识别到唯一的更多菜单")
        self._click(more, ref)

        def menu():
            active, visible, _, _ = self._document({title})
            _need(active == ref, "文章窗口发生变化")
            if not any(_role(n) == "MenuItem" for n in visible):
                return None
            return _control(visible, "MenuItem", {"复制链接", "复制文章链接"}, "未找到唯一的复制链接菜单项")

        item = _wait(menu, "微信没有暴露可识别的复制链接菜单")
        def verify():
            _need(self._front({title}) == ref, "复制时文章窗口发生变化")

        link = self.session.copy(lambda: self._click(item, ref), ref[1], verify)

        def closed():
            active, visible, _, _ = self._document({title})
            _need(active == ref, "操作后文章窗口发生变化")
            if any(_role(n) == "MenuItem" for n in visible):
                return None
            return _control(visible, "Button", {"返回", "后退"}, "无法确认唯一的返回按钮")

        self._click(_wait(closed, "复制后菜单未关闭"), ref)

        def restored():
            if self._front({before[2], title}) == ref:
                return None
            active, again, _, _ = self._history()
            _need(active == before and tuple(again) == self._shown, "返回后未找到原历史列表")
            return True

        _wait(restored, "未能返回公众号历史窗口")
        self.last_text = body
        return link

    def _scroll(self, ref, doc):
        scroll = doc.iface_scroll
        _need(scroll.CurrentVerticallyScrollable, "历史文档未暴露可滚动的垂直列表")
        pos = scroll.CurrentVerticalScrollPercent
        _need(math.isfinite(pos) and 0 <= pos <= 100, "滚动条位置不可识别")
        _need(self._same_window(ref), "滚动前窗口已变化")
        return scroll, pos

    @_safe
    def next_page(self) -> bool:
        ref, links, content, doc = self._history()
        _need(tuple(links) == self._shown, "请先确认当前页的文章")
        scroll, pos = self._scroll(ref, doc)
        if pos >= 99.99:
            _need(any(_name(n) in self._end_markers for n in content), "无法确认已到历史末尾")
            return False
        area = scroll.CurrentVerticalViewSize
        _need(0 < area < 100, "无法确认历史列表视区大小")
        scroll.SetScrollPercent(-1.0, min(100.0, pos + 0.65 * 100 * area / (100 - area)))

        def changed():
            now, again, current, newdoc = self._history()
            _need(now == ref, "滚动后窗口已切换")
            _, nextpos = self._scroll(now, newdoc)
            if set(again) - set(links):
                _need(set(again) & set(links), "滚动过远，无法确认列表连续性")
                return True
            if nextpos >= 99.99 and any(_name(n) in self._end_markers for n in current):
                return False
            return None

        return _wait(changed, "滚动后未发现新文章，无法确认已到底")

    @_safe
    def rewind(self):
        ref, _, _, doc = self._history()
        scroll, pos = self._scroll(ref, doc)
        self._shown = ()
        if pos > 0:
            scroll.SetScrollPercent(-1.0, 0.0)

        def top():
            active, _, _, doc = self._history()
            _need(active == ref, "回到顶部时历史页已切换")
            _, current = self._scroll(active, doc)
            return True if current == 0 else None

        _wait(top, "未确认公众号历史列表已回到顶部")
