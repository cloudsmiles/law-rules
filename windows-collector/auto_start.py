"""从微信主窗口进入指定公众号。仅使用客户端公开的搜索控件。"""
import os
import re
from pathlib import Path
import subprocess
import time
from urllib.parse import urlsplit, parse_qs
from accounts import ACCOUNTS

from native import (_BIZ, _Pause, _need, _only, _profile, _registered_dirs, _safe, _official_doc, _url,
                    _screening, _trusted, _wait)

ACCOUNT = ACCOUNTS[0]
MAIN = {"微信", "Weixin", "WeChat"}
SEARCH = {"搜索", "搜一搜", "搜索框", "搜索联系人、群聊、聊天记录", "Search"}
PUBLIC = {"公众号", "已关注的公众号", "公众号搜索结果", "订阅号", "企业与公众号"}
HISTORY = {"历史消息", "历史文章", "全部文章", "查看历史消息", "查看全部文章"}


def _executable():
    candidates = [os.environ.get("WECHAT_INSTALL_DIR", ""), *_registered_dirs()]
    candidates.extend(str(Path(os.environ[k])/"Tencent"/app)
                      for k in ("ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA")
                      if k in os.environ for app in ("Weixin", "WeChat"))
    for directory in candidates:
        base = Path(directory)
        if not base.is_absolute() or base == base.parent:
            continue
        for name in ("Weixin.exe", "WeChat.exe"):
            path = base/name
            if path.is_file():
                return path
    raise _Pause("未找到微信安装程序，请设置 WECHAT_INSTALL_DIR")


def _launch(session):
    exe = _executable()
    # 再次启动已运行的微信有可能出现多开界面，优先恢复现有的主窗口。
    def find():
        targets = []
        def visit(hwnd, _):
            try:
                if not session.gui.IsWindowVisible(hwnd):
                    return
                proc = session.psutil.Process(session._pid(hwnd))
                if proc.name().lower() != exe.name.lower() or Path(proc.exe()) != exe:
                    return
                title = session.gui.GetWindowText(hwnd).strip()
                if title not in MAIN:
                    return
                _trusted(proc)
                targets.append(hwnd)
            except (session.psutil.Error, OSError):
                return
        session.gui.EnumWindows(visit, None)
        if len(targets)>1:
            # 搜索弹窗也可能叫“微信”。过滤小型附属窗口，决不在两个主窗口中猜测。
            large = [hwnd for hwnd in targets if session.gui.GetClientRect(hwnd)[2] >= 560
                     and session.gui.GetClientRect(hwnd)[3] >= 360]
            _need(len(large)==1,"微信主窗口不唯一，未选择账号")
            targets=large
        return targets[0] if targets else None

    hwnd = find()
    if not hwnd:
        subprocess.Popen([str(exe)], cwd=exe.parent, shell=False)
        hwnd = _wait(find, "没有找到可用微信主窗口，请确认已完成登录", timeout=18)
    if session.gui.IsIconic(hwnd):
        session.gui.ShowWindow(hwnd, 9)  # SW_RESTORE
    if session.gui.GetForegroundWindow() != hwnd:
        session.root(hwnd).set_focus()
    _wait(lambda: True if session.gui.GetForegroundWindow() == hwnd else None,
          "系统未将微信切到前台，未执行搜索")
    ref = session.front()
    _need(ref[0] == hwnd and ref[2] in MAIN and not session.is_web(ref), "未确认微信主窗口")
    return ref


def _matches(root, roles, labels):
    # 在 UIA 提供方按名称筛选。不导出窗口树或读取其他聊天的内容。
    for label in sorted(labels):
        for node in root.descendants(title=label):
            if node.element_info.control_type in roles and node.is_visible() and node.is_enabled():
                yield node


def _invoke(session, ref, node):
    action = node.iface_invoke
    _need(session.front() == ref and node.is_visible() and node.is_enabled(),
          "微信窗口变化，停止操作")
    action.Invoke()


def _search(session, ref, account=ACCOUNT):
    _need(account in ACCOUNTS, "未登记公众号")
    root = session.root(ref[0])
    def ready():
        controls = list(_matches(root, {"Edit"}, SEARCH))
        if controls:
            return _only(controls, "搜索框不唯一，已停止")
        return None
    try:
        box = _wait(ready, "搜索框不可用", timeout=4)
    except _Pause as exc:
        if str(exc) != "搜索框不可用":
            raise
        edits = len(root.descendants(control_type="Edit"))
        buttons = len(root.descendants(control_type="Button"))
        if edits==0 and buttons==0:
            from local_labels import type_search
            print("微信未提供搜索控件，尝试本机中文标签识别",flush=True)
            return type_search(session,ref,account)
        raise _Pause(f"未找到已命名的微信搜索框（编辑框 {edits}，按钮 {buttons}），未输入内容")
    value = box.iface_value
    _need(not value.CurrentIsReadOnly and value.CurrentValue in ("", account),
          "搜索框被占用，未覆盖已有文字")
    _need(session.front() == ref, "搜索前窗口已切换")
    box.set_focus()
    _need(session.front() == ref and box.has_keyboard_focus(), "搜索框没有获得焦点")
    value.SetValue(account)
    _need(value.CurrentValue == account, "未确认搜索文字")


def _account_result(root, account=ACCOUNT):
    # 不能只按名称匹配，微信中可能有同名联系人、群聊或历史消息。
    found = []
    for node in _matches(root, {"Button","ListItem","Hyperlink","Text"}, {account}):
        action = node
        parent = node.parent()
        for _ in range(4):
            if not parent or parent.element_info.control_type == "Window":
                break
            role = parent.element_info.control_type
            if role in {"Button","ListItem","Hyperlink"}:
                action = parent
            if (role in {"Group","List","ListItem","Pane"} and
                    (parent.element_info.name in PUBLIC or
                     (role == "ListItem" and any(_matches(parent, {"Text"}, PUBLIC))))):
                if action.element_info.control_type != "Text":
                    found.append(action)
                break
            parent = parent.parent()
    return _only(found, "有多个同名公众号，未自动选择") if found else None


def _enter(session, account=ACCOUNT):
    ref = session.front()
    _screening(ref[2])
    root = session.root(ref[0])
    if session.is_web(ref):
        docs = root.descendants(control_type="Document")
        if len(docs) == 1 and (_profile(docs[0].iface_value.CurrentValue or "",account) or _official_doc(docs[0],account)):
            return True
    if ref[2] == account:
        if list(_matches(root, {"Hyperlink"}, HISTORY)):
            return "open"
        if root.descendants(control_type="Document") and list(_matches(root, {"Text"}, HISTORY)):
            return True
        return "open"
    if ref[2] in HISTORY:
        return True
    return None




def _resume_web(session, account=ACCOUNT):
    try:
        ref=session.front()
    except _Pause:
        return False
    if not session.is_web(ref):
        return False
    docs=session.root(ref[0]).descendants(control_type="Document")
    if len(docs)!=1:
        return False
    name=docs[0].element_info.name or ""
    return account in name and (("搜一搜" in name and "公众号" in name)
                               or _profile(docs[0].iface_value.CurrentValue,account) or _official_doc(docs[0],account))


def _existing_profile(session, account=ACCOUNT):
    """仅恢复已核实的公众号列表或目标搜索页，不切换私人会话。"""
    targets=[]
    def check(hwnd,_):
        try:
            if not session.gui.IsWindowVisible(hwnd):
                return
            process=session.psutil.Process(session._pid(hwnd))
            if process.name().casefold()!="wechatappex.exe":
                return
            owner=_trusted(process)
            if session.main_pid not in (None,owner):
                return
            root=session.root(hwnd)
            docs=root.descendants(control_type="Document")
            if len(docs)!=1:
                return
            doc=docs[0]
            name=doc.element_info.name or ""
            source=urlsplit(doc.iface_value.CurrentValue or "")
            verified = (account == ACCOUNT and source.hostname=="mp.weixin.qq.com" and source.path=="/s"
                        and parse_qs(source.query).get("__biz")==[_BIZ] and any(
                n.element_info.automation_id=="js_name" and n.element_info.name==ACCOUNT
                for n in doc.descendants(control_type="Button")))
            if verified:
                _url(source.geturl())
                targets.append((2,hwnd))
                return
            if account not in name:
                return
            if _official_doc(doc,account):
                targets.append((0,hwnd))
            elif "搜一搜" in name and "公众号" in name and urlsplit(doc.iface_value.CurrentValue).scheme=="weixin":
                targets.append((1,hwnd))
        except Exception:
            return
    session.gui.EnumWindows(check,None)
    if not targets:
        return False
    targets.sort()
    _need(len(targets)==1 or targets[0][0]!=targets[1][0],"存在多个相同的公众号窗口")
    hwnd=targets[0][1]
    if session.gui.IsIconic(hwnd):
        session.gui.ShowWindow(hwnd,9)
    session.root(hwnd).set_focus()
    _wait(lambda: True if session.gui.GetForegroundWindow()==hwnd else None,"无法切回公众号网页")
    if targets[0][0]==2:
        ref=session.front()
        docs=session.root(hwnd).descendants(control_type="Document")
        doc=_only(docs,"目标文章已发生变化")
        address=urlsplit(_url(doc.iface_value.CurrentValue))
        _need(parse_qs(address.query).get("__biz")==[_BIZ],"公众号标识发生变化")
        card=_only((n for n in doc.descendants(control_type="Button")
                    if n.element_info.automation_id=="js_name" and n.element_info.name==ACCOUNT),
                    "缺少已核实的公众号署名")
        _invoke(session,ref,card)
        time.sleep(2)
    return _resume_web(session,account)


def _web_result(session, account=ACCOUNT):
    ref=session.front()
    if not session.is_web(ref):
        return False
    root=session.root(ref[0])
    docs=root.descendants(control_type="Document")
    if len(docs)!=1:
        return False
    doc=docs[0]
    title=doc.element_info.name or ""
    _screening(title)
    if not all(word in title for word in (account,"公众号","搜一搜")):
        return False
    _need(urlsplit(doc.iface_value.CurrentValue).scheme=="weixin","未确认微信内置搜索页")
    def card():
        buttons=doc.descendants(control_type="Button")
        choices=[n for n in buttons if re.match("^"+re.escape(account)+r"[\s,，、·:：]+公众号(?:[\s,，、·:：]|$)",
                                                (n.element_info.name or "").strip())
                 and n.is_enabled() and n.is_visible()]
        return _only(choices,"有多个同名公众号卡片") if choices else None
    button=_wait(card,"未找到目标公众号的直接入口",timeout=5)
    print(f"微信内置搜索页已确认唯一的{account}公众号卡片",flush=True)
    _invoke(session,ref,button)
    time.sleep(2)
    return True


@_safe
def open_history(client):
    account = client.account
    _need(account in ACCOUNTS, "未登记公众号")
    session = client.session
    if _resume_web(session,account) or _existing_profile(session,account):
        print("已定位目标公众号的微信内置网页，继续确认历史列表",flush=True)
        return _finish_history(client)
    print("1/4 启动或恢复微信", flush=True)
    main = _launch(session)
    print("2/4 已定位微信主窗口，检查搜索控件", flush=True)
    box = _search(session, main, account)
    print(f"3/4 已输入{account}，核对公众号分类", flush=True)
    def result():
        ref = session.front()
        _screening(ref[2])
        _need(ref[1] == main[1] and ref[2] in MAIN, "微信搜索窗口已切换")
        node = _account_result(session.root(ref[0]),account)
        return (ref,node) if node is not None else None
    if box:
        from local_labels import select_official
        _need(session.front()[1] == main[1], "微信搜索进程已切换")
        select_official(session,box,account)
    else:
        ref, node = _wait(result, f"搜索结果没有唯一且带公众号分类的{account}",timeout=10)
        _invoke(session,ref,node)
    return _finish_history(client)


def _finish_history(client):
    session=client.session
    account=client.account
    print("4/4 正在确认历史文章列表",flush=True)
    time.sleep(1.5)
    _web_result(session,account)
    if _resume_web(session,account) and _enter(session,account) is None:
        raise _Pause("仅确认到微信搜索页面，未进入该公众号")
    state = _wait(lambda:_enter(session,account), f"未找到{account}独立公众号窗口",timeout=5)
    if state == "open":
        def history():
            ref = session.front()
            _need(ref[2] == account, "公众号窗口发生变化")
            choices = list(_matches(session.root(ref[0]), {"Button","Hyperlink","TabItem"}, HISTORY))
            return (ref,_only(choices,"历史列表入口不唯一")) if choices else None
        ref, button = _wait(history,"没有找到历史消息或全部文章入口")
        _invoke(session,ref,button)
        _wait(lambda:True if _enter(session,account) is True else None,"进入公众号历史列表超时")
    client.page()
    print(f"已确认{account}历史列表",flush=True)
