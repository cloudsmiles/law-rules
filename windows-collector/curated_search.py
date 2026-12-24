"""优先复用已登记的公众号主页，找不到时由微信主窗口打开搜一搜。"""
import re
import time
from accounts import ACCOUNTS
from native import (_safe,_name,_need,_trusted,_screening,_resource,
                    _official_doc,_wait,_Pause)
from auto_start import _finish_history,_launch,_search


def input_available():
    """Windows 锁屏、权限对话框等非交互桌面期间只等待，不操作。"""
    import ctypes as ct
    user=ct.windll.user32
    get_input=user.OpenInputDesktop
    get_input.restype=ct.c_void_p
    handle=get_input(0,False,1)
    if not handle:
        return False
    name=ct.create_unicode_buffer(128)
    needed=ct.c_uint()
    try:
        ok=user.GetUserObjectInformationW(ct.c_void_p(handle),2,name,ct.sizeof(name),ct.byref(needed))
        return bool(ok and name.value.casefold()=="default")
    finally:
        user.CloseDesktop(ct.c_void_p(handle))


def search_ready(session,ref):
    """只检查搜索栏所在矩形的窗口归属，不读取其他应用的内容。"""
    from local_labels import bounds
    left,top,width,height=bounds(session,ref)
    gui=session.gui
    _need(input_available(),"当前不是可交互的 Windows 用户桌面")
    _need(width>=560 and height>=360,"微信主窗口过小或尚未登录")
    import win32api
    from collections import Counter
    def state(x,y):
        point=left+x,top+y
        if not win32api.MonitorFromPoint(point,0):
            return "屏幕外"
        h=gui.WindowFromPoint(point)
        if not h:
            return "无法检测"
        if gui.GetAncestor(h,2)==ref[0]:
            return "正常"
        if session._pid(h)==ref[1]:
            return "微信附属区域"
        try:
            if _trusted(session.psutil.Process(session._pid(h)))==session.main_pid:
                return "微信子窗口"
        except (session.psutil.Error,_Pause):
            pass
        return "被遮挡"
    status=Counter(state(x,y) for x in range(65,285,30) for y in (16,38,59))
    _need(status["正常"]==24,"微信搜索栏当前不可用 "+str(dict(status)))


@_safe
def preflight(ui):
    """只读确认已登录客户端是否就绪，不激活窗口，不输入文字。"""
    from auto_start import MAIN
    from local_labels import search_box
    session=ui.session
    windows=public_windows(session,ui.account)
    print("已打开目标公众号网页",len(windows))

    try:
        ref=session.front()
    except _Pause:
        print("当前前台不是可读的微信窗口")
        return
    _screening(ref[2])
    if session.is_web(ref):
        target=next((w[0] for w in windows if w[2]==ref[0]),None)
        print("前台为微信网页，当前是目标公众号或其搜索页",target is not None)
        if target==1:
            inspect_result(ui)
        elif target in (0,2):
            from curated_history import cards,web_nodes,check_access
            page=ui._web_doc(ref)
            _need(page and _resource(page[3]) and _name(page[2])==ui.account,"公众号资料页发生变化")
            doc=page[2]
            listing=cards(doc)
            nodes,_=web_nodes(doc)
            check_access(nodes)
            print("当前卡片",len(listing),"末条日期",listing[-1].label if listing else "未识别")
            selected=[_name(t) for t in doc.descendants(control_type="TabItem") if
                      _name(t) in ("全部","文章","贴图") and t.iface_selection_item.CurrentIsSelected]
            print("所选分类",selected)
            print("折叠文章组",sum(role=="Button" and name.startswith("余下")
                                  for role,name,_,_ in nodes))
        return
    if ref[2] not in MAIN:
        print("前台不是微信主界面")
        return
    _,_,width,height=session.gui.GetClientRect(ref[0])
    if width<560 or height<360:
        from auto_start import _executable
        from pathlib import Path
        large=[]
        def visit(hwnd,_):
            if not session.gui.IsWindowVisible(hwnd):
                return
            try:
                process=session.psutil.Process(session._pid(hwnd))
                if process.name().casefold() not in ("weixin.exe","wechat.exe") or Path(process.exe())!=_executable():
                    return
                if session.gui.GetWindowText(hwnd).strip() not in MAIN:
                    return
                _,_,w,h=session.gui.GetClientRect(hwnd)
                if w>=560 and h>=360:
                    large.append(hwnd)
            except (OSError,session.psutil.Error):
                return
        session.gui.EnumWindows(visit,None)
        print("当前微信窗口尺寸",width,height,"可用主界面数量",len(large))
        if not large and 240<=width<550 and 200<=height<750 and input_available():
            from local_labels import labels
            from curated_history import AccessPrompt
            for scale,ct in ((2,"ink"),(3,False),(4,True)):
                available=labels(session,ref,(0,0,width,height),scale,ct)
                detected=[p for p in ("登录","退出","重新扫码","手机确认","安全验证","扫码进入","解锁",
                          "二维码已失效","网络异常","访问受限","使用限制","异常行为","违规","操作频繁","安全提醒",
                          "连接失败","更新微信","已断开","已停止运行","重新启动","限制登录","微信安全中心","账号安全")
                          if any(p in n.name for n in available)]
                if detected:
                    print("微信状态提示",detected)
                    raise AccessPrompt("微信出现登录、验证或解锁提示，请人工检查")
        return
    search_ready(session,ref)
    print("微信主窗口的搜索区域未被遮挡")
    search_box(session,ref)
    print("已识别微信搜索栏，未输入任何文字")


def inspect_result(ui):
    from curated_history import check_access,web_nodes
    now=ui._web_doc(ui.session.front())
    if not now or not _resource(now[3]) or "搜一搜" not in _name(now[2]) or ui.account not in _name(now[2]):
        return
    doc=now[2]
    nodes,_=web_nodes(doc)
    check_access(nodes)
    print("已定位检索页，搜索词与公众号一致",
          re.sub(r"\s+","",query_name(doc))==ui.account+"公众号")


def query_name(doc):
    return re.sub(r"\s*[-－–]\s*搜一搜\s*$","",_name(doc)).strip()


def correct_suggestion(ui,ref,doc):
    """搜一搜自动补全了其他词，只在公众号检索网页内纠正原检索词。"""
    from curated_history import web_nodes,check_access,normalize
    from pywinauto.keyboard import send_keys
    session=ui.session
    account=ui.account
    term=account+"公众号"
    original=query_name(doc)
    _need(re.sub(r"\s+","",original).startswith(term) and len(original)<65,
          "无法确认待纠正的公众号检索词")
    ui.pace.before("公众号搜索")
    _need(input_available() and session.front()==ref,"等待搜索期间微信已切换")
    now=ui._web_doc(ref)
    _need(now and _resource(now[3]) and query_name(now[2])==original and "搜一搜" in _name(now[2]),
          "搜一搜页面已改变")
    doc=now[2]
    check_access(web_nodes(doc)[0])
    candidates=[n for n in doc.descendants(control_type="Edit") if n.is_visible() and n.is_enabled()
                and not n.iface_value.CurrentIsReadOnly and normalize(n.iface_value.CurrentValue)==normalize(original)]
    _need(len(candidates)==1,"未确认唯一的公众号检索框")
    field=candidates[0]
    rect=field.rectangle()
    p=((rect.left+rect.right)//2,(rect.top+rect.bottom)//2)
    gui=session.gui
    _need(rect.width()>80 and rect.height()>=12 and gui.GetAncestor(gui.WindowFromPoint(p),2)==ref[0]
          and session.front()==ref,"公众号检索框被遮挡")
    field.element_info.element.SetFocus()
    time.sleep(.3)
    def same_box():
        return session.front()==ref and session.is_web(ref) and field.has_keyboard_focus() and (
               _resource(doc.iface_value.CurrentValue) and "搜一搜" in _name(doc))
    _need(same_box(),"公众号检索框未获焦点")
    field.iface_value.SetValue(term)
    time.sleep(.35)
    _need(same_box() and field.iface_value.CurrentValue==term,"未确认公众号检索词")
    send_keys("{ENTER}",turn_off_numlock=False)
    ui.pace.mark("公众号搜索")
    print("已在微信搜一搜内检索",account,flush=True)
    time.sleep(2)
    return _finish_history(ui)


def public_suggestion(data,box,account):
    # 仅匹配“搜一搜”下完整搜索词紧邻的公众号检索建议，不把它当作公众号身份凭证。
    # 进入搜一搜页后仍须由微信的文本控件精确给出完整检索词、公众号名称和分类。
    merged=[n for n in data if 55<=n.y-box.y<=188 and n.name.endswith("公众号") and
            any(account in r.name and abs(r.y-n.y)<=6 and abs(r.x-n.x)<70 for r in data)]
    if merged and max(n.y for n in merged)-min(n.y for n in merged)<8:
        return merged[0]
    headings=[n for n in data if 35<=n.y-box.y<=110 and re.fullmatch(
        r"[^一-龥]{0,3}"+re.escape(account)+r"[^一-龥]{0,2}",n.name)]
    if len(account)<4:
        return None
    candidate=[]
    for n in data:
        if not n.name.endswith("公众号"):
            continue
        split=(len(account)>=5 and 80<=n.y-box.y<=138 and
               any(r.name.endswith(account[-3:]+"公众号") and abs(n.y-r.y)<7 for r in data))
        if not split and not any(23<=n.y-first.y<=45 for first in headings):
            continue
        stem=re.sub(r"^[^一-龥]{0,3}","",n.name[:-3])
        if len(stem) not in (len(account)-1,len(account),len(account)+1):
            continue
        if len(stem)==len(account)-1 and not any(r.name.endswith(account[-2:]+"公众号") and
                                                abs(n.y-r.y)<7 for r in data):
            continue
        if stem.startswith(account[:-1]):
            candidate.append(n)
    if not candidate or max(n.y for n in candidate)-min(n.y for n in candidate)>=9:
        return None
    selected=candidate[0]
    if len(candidate)<2 and not any(n.name.endswith(account[-2:]+"公众号") and
                                   abs(n.y-selected.y)<7 for n in data):
        return None
    if any(abs(n.y-selected.y)<9 and "公众号" in n.name and
           not n.name.endswith("公众号") for n in data):
        return None
    return selected


def query_suggestion(data,box,account):
    """识别顶部检索词和紧邻的“公众号”检索建议，不从同名联系人/账号列表里挑选。"""
    visible=[n for n in data if 20<n.y-box.y<146]
    if any(re.search(r"联系人|群聊|聊天记录|订阅号|已关注|视频号|服务号",n.name) for n in visible):
        return None
    def matches(row,term):
        return re.fullmatch(r"[^一-龥]{0,3}"+re.escape(term)+r"[^一-龥]{0,2}",row.name)
    first=[n for n in visible if 65<=n.y-box.y<=96 and matches(n,account)]
    full=[n for n in visible if re.fullmatch(
        r"[^一-龥]{0,3}"+re.escape(account)+r"[^一-龥]{0,2}公众号[^一-龥]{0,2}",n.name)]
    possible=[r for r in full if any(24<=r.y-n.y<=44 for n in first)]
    if not possible and any(abs(n.y-box.y)<12 and matches(n,account+"公众号") for n in data):
        possible=[r for r in full if 65<=r.y-box.y<=96]
    if possible and max(n.y for n in possible)-min(n.y for n in possible)<8:
        return possible[0]
    return None


def from_main(ui):
    from local_labels import bounds,labels,activate,official_row
    account,session=ui.account,ui.session
    ui.pace.before("公众号搜索")
    _need(input_available(),"当前不是可交互的 Windows 用户桌面")
    ref=_launch(session)
    try:
        search_ready(session,ref)
    except _Pause as exc:
        if not str(exc).startswith("微信搜索栏当前不可用"):
            raise
        # 只把微信放到普通窗口的前面。绝不设置置顶，不改动或最小化其他应用。
        import win32con
        from auto_start import MAIN
        _need(ref[2] in MAIN and session.front()==ref and session.gui.IsWindowEnabled(ref[0])
              and input_available(),"微信主窗口不可用，未进行搜索")
        session.gui.SetWindowPos(ref[0],win32con.HWND_TOP,0,0,0,0,
                                 win32con.SWP_NOMOVE|win32con.SWP_NOSIZE)
        time.sleep(.7)
        search_ready(session,ref)
    box=_search(session,ref,account)
    ui.pace.mark("公众号搜索")
    _need(box is not None,"没有识别到顶部搜索框")
    time.sleep(1.3)
    active=session.front()
    _need(active[1]==ref[1],"搜索框不再属于微信")
    left,top,w,h=bounds(session,active)
    region=(max(0,box.x-left-64),max(0,box.y-top-22),
            min(w,box.x-left+333),min(h,box.y-top+600))
    def locate():
        data=[]
        def add(area,scale,contrast):
            for n in labels(session,active,area,scale,contrast):
                if not any(abs(n.y-prev.y)<7 and n.name==prev.name for prev in data):
                    data.append(n)
        for scale,contrast in [(2,"ink"),(3,False),(3,"ink"),(4,"ink"),(3,True),(2,False)]:
            add(region,scale,contrast)
        rows=[]
        for n in data:
            if n.y<box.y+17:
                continue
            if ("公众号" in n.name or "搜一搜" in n.name or account in n.name or account[:3] in n.name):
                if not any(abs(n.y-r)<9 for r in rows):
                    rows.append(n.y)
        for y in rows[:5]:
            band=(region[0],max(0,y-top-16),region[2],min(h,y-top+16))
            for s,ct in [(3,"ink"),(4,"ink"),(4,False),(5,True)]:
                add(band,s,ct)
        for shift in (80,114,148):
            if not any((n.name.endswith("公众号") or account[:3] in n.name) and abs(n.y-box.y-shift)<9 for n in data):
                continue
            for span,scale,ct in ((190,4,"ink"),(184,3,False),(217,5,False),(228,4,True),
                                  (230,3,"ink"),(202,6,"ink"),(226,2,False),(278,5,"ink")):
                cy=box.y-top+shift
                add((max(0,box.x-left-5),cy-15,min(w,box.x-left+span),cy+15),scale,ct)
        query=query_suggestion(data,box,account)
        if query:
            return query
        try:
            result=official_row(data,box,account)
        except _Pause as exc:
            if "同名公众号" not in str(exc):
                raise
            print("出现多个建议，暂不选择候选项")
            return None
        if result:
            return result
        explicit=[n for n in data if n.y>box.y+16 and re.fullmatch(
            r"[^一-龥]{0,4}(?:搜一搜)?[^一-龥]{0,3}"+re.escape(account)+r"[^一-龥]{0,4}公众号[^一-龥]{0,4}",n.name)]
        if explicit and max(n.y for n in explicit)-min(n.y for n in explicit)<8:
            return explicit[0]
        suggestion=public_suggestion(data,box,account)
        if suggestion:
            return suggestion
        safe=[n for n in data if n.y>box.y+16 and re.fullmatch(
            r"[^一-龥]{0,2}搜一搜[^一-龥]{0,3}"+re.escape(account)+r"[^一-龥]{0,3}(?:公众号)?[^一-龥]{0,3}", n.name)]
        if safe and max(n.y for n in safe)-min(n.y for n in safe)<8:
            return safe[0]
        return None
    item=locate()
    if not item:
        from local_labels import _blinking_caret,Label
        from pywinauto.keyboard import send_keys
        top_band=(region[0],region[1],region[2],min(h,box.y-top+22))
        evidence=[n for scale,ct in ((3,"ink"),(2,False),(4,False),(3,False),(4,"ink"))
                  for n in labels(session,active,top_band,scale,ct)
                  if abs(n.y-box.y)<12 and re.fullmatch(r"[^一-龥]{0,2}"+re.escape(account),n.name)]
        if evidence:
            caret=Label("查询",evidence[0].x+len(account)*7,box.y,16)
            ui.pace.before("公众号搜索")
            _need(_blinking_caret(session,active,caret) and session.front()==active,
                  "未确认公众号查询文字之后的光标")
            send_keys("公众号",pause=.06,turn_off_numlock=False,vk_packet=True)
            ui.pace.mark("公众号搜索")
            print("已补全公众号检索词",flush=True)
            time.sleep(1)
            item=locate()
    _need(item is not None,"没有识别到指定账号的唯一公众号搜索入口")
    again=locate()
    _need(again and abs(again.y-item.y)<5 and abs(again.x-item.x)<12,"公众号搜索结果发生变化")
    activate(session,active,again)
    ui.pace.mark("公众号搜索")
    return _finish_history(ui)


def origin_doc(root):
    docs=root.descendants(control_type="Document")
    if len(docs)!=1:
        return None
    doc=docs[0]
    url=doc.iface_value.CurrentValue or ""
    if not _resource(url):
        return None
    name=_name(doc)
    if name in ACCOUNTS and any(_name(n)=="文章" for n in doc.descendants(control_type="TabItem")):
        return doc
    if "搜一搜" in name and "公众号" in name and any(a in name for a in ACCOUNTS):
        return doc
    return None


def public_windows(session,account):
    candidates=[]
    gui=session.gui
    def find(hwnd,_):
        try:
            if not gui.IsWindowVisible(hwnd):
                return
            process=session.psutil.Process(session._pid(hwnd))
            if process.name().casefold()!="wechatappex.exe":
                return
            owner=_trusted(process)
            if session.main_pid not in (None,owner):
                return
            doc=origin_doc(session.root(hwnd))
            if doc is not None:
                name=_name(doc)
                exact=account==name and _official_doc(doc,account)
                if account==name or (account in name and "搜一搜" in name):
                    candidates.append((0 if exact else 1 if "搜一搜" in name else 2,
                                       hwnd!=gui.GetForegroundWindow(),hwnd))
        except (OSError,session.psutil.Error):
            return
    gui.EnumWindows(find,None)
    return sorted(candidates)


@_safe
def enter(ui):
    session,account=ui.session,ui.account
    _need(account in ACCOUNTS,"公众号未登记")
    try:
        start=session.front()
    except _Pause:
        start=None
    if start:
        _screening(start[2])
        if session.is_web(start):
            ui.transition(start)
    windows=public_windows(session,account)
    if not windows:
        return from_main(ui)
    priority,_,hwnd=windows[0]
    if session.gui.IsIconic(hwnd):
        session.gui.ShowWindow(hwnd,9)
    root=session.root(hwnd)
    if session.gui.GetForegroundWindow()!=hwnd:
        root.set_focus()
    _wait(lambda:True if session.gui.GetForegroundWindow()==hwnd else None,"无法切回公众号网页")
    ref=session.front()
    doc=origin_doc(root)
    _need(doc is not None and ref[0]==hwnd,"公众号来源发生变化")
    if priority==1 and re.sub(r"\s+","",query_name(doc))!=account+"公众号":
        return correct_suggestion(ui,ref,doc)
    if priority<=1:
        return _finish_history(ui)
    if _name(doc)==account:
        # 固定到所选账号后，头部主体信息可能因列表向下滚动而隐藏。
        ui.anchor=ref
        ui.last_doc=doc.iface_value.CurrentValue
        ui.view()
        return
    return from_main(ui)
