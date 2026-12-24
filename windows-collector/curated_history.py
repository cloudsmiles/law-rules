"""已确认的微信内置公众号列表。按控件读取卡片，仅操作本次选中的原文。"""
from dataclasses import dataclass
import re
import time
from contextlib import contextmanager
from datetime import datetime
from urllib.parse import urlsplit,parse_qs

from accounts import ACCOUNTS
import collector as c
from wechat_layout import preserve_layout
from native import (NativeClient, _BIZ, _name, _role, _need, _Pause, _wait, _safe,
                    _screening, _official_doc, _resource, _only)


@contextmanager
def exclusive():
    import msvcrt
    c.HOME.mkdir(parents=True,exist_ok=True)
    with (c.HOME/"run.lock").open("a+b") as file:
        try:
            msvcrt.locking(file.fileno(),msvcrt.LK_NBLCK,1)
        except OSError:
            raise SystemExit("已有采集程序正在使用微信")
        yield


def normalize(text):
    return " ".join(text.split())


class AccessPrompt(_Pause):
    """页面或访问控件要求用户介入，保留原现场。"""


class HistoryCycle(_Pause):
    """微信在较早的日期之后返回了顶端同一批卡片。"""


def repeated_tail(previous,current):
    from curated_rules import day_text
    if len(previous)<20 or len(current)<=len(previous) or current[:len(previous)]!=previous:
        return False
    tail=current[len(previous):]
    if len(tail)<5 or not set(tail)<=set(previous):
        return False
    today=datetime.now().date()
    start=day_text(tail[0][0],today)
    end=day_text(previous[-1][0],today)
    return bool(start and end and (start-end).days>=7)


def check_access(nodes):
    for role,name,aid,_ in nodes:
        if role=="Button" and re.search(r"\s阅读\s*[\d.,+万亿]+\s+赞\s*[\d.,+万亿]*$",name):
            continue
        if (re.search(r"(?:captcha|wappoc_appmsgcaptcha)",aid or "",re.I) or
            re.fullmatch(r"(?:微信)?(?:访问验证|安全验证|登录确认|验证身份|请?完成验证|请登录|重新登录|"
                         r"请先登录|环境异常|验证码|访问受限|操作频繁|拖动滑块|去验证|开始验证|去登录)"
                         r"[\s！!。]*",name) or
            (role in ("Button","Edit","Window","Dialog") and
             re.search(r"验证码|滑块|扫码登录|安全验证|登录微信|访问验证|验证后继续",name)) or
            (len(name)<140 and re.search(r"当前环境异常|完成验证后(?:继续|即可)|请(?:进行|先完成|点击下方按钮进行)验证|"
                                         r"请拖动滑块|微信登录失效|访问过于频繁|操作过于频繁|需重新登录|"
                                         r"请(?:输入|填写)(?:(?:短信|手机|图片|图形)的?)?验证码|请.{0,16}完成安全验证",name))):
            raise AccessPrompt("微信出现登录、验证或访问限制，请人工检查")


def verified_article(account,title,address,stamp,paragraphs):
    # 登录页或验证码页面不具备完整原文控件。长篇裁判案例可能叙述当事人输入验证码的经过。
    body="\n".join(text.strip() for text in paragraphs if text.strip())
    if len(body)<400 or not stamp:
        try:
            _screening(body)
        except _Pause as exc:
            raise AccessPrompt(str(exc)) from None
    _need(40<=len(body)<=300000,"微信正文为空或超出限制")
    url=c.canonical(address)
    data=urlsplit(url)
    if data.path=="/s":
        _need((parse_qs(data.query)["__biz"]==[_BIZ])==(account==ACCOUNTS[0]),"原文标识与署名不符")
    published=datetime.strptime(stamp,"%Y年%m月%d日 %H:%M").strftime("%Y-%m-%d %H:%M:%S") if stamp else ""
    return dict(Title=title,Account=account,URL=url,Published=published,Original=body)


def is_nontext_page(nodes,address,account,known):
    # 仅供确认并关闭媒体卡片，绝不用此条件接受文章入库。
    ids={key for role,name,key,raw in nodes}
    if not known or "js_name" in ids or "activity-name" in ids or "js_article" not in ids:
        return False
    if not any(name==account for _,name,_,_ in nodes):
        return False
    try:
        return parse_qs(urlsplit(c.canonical(address)).query).get("__biz")==[known]
    except ValueError:
        return False


@dataclass
class Card:
    title: str
    label: str
    raw: object
    wrap: object = None

    @property
    def node(self):
        return self.wrap(self.raw) if self.wrap else self.raw


def public_page_close(root, title):
    """只匹配原文标签或内置页面工具条，不触碰窗口、正文和其他标签。"""
    matches=[]
    details=[]
    for node in root.descendants(control_type="Button",title="关闭"):
        if not node.is_visible() or not node.is_enabled():
            continue
        parent=node.parent()
        roles=[]
        tab=False
        pointer=parent
        for _ in range(14):
            if pointer is None:
                break
            role=_role(pointer)
            roles.append(role)
            if role=="TabItem" and normalize(_name(pointer))==title:
                tab=True
            if role in ("Document","Window"):
                break
            pointer=pointer.parent()
        if "Document" in roles:
            continue
        names={_name(other) for other in parent.children(control_type="Button")}
        controls=names & {"更多","最大化","最小化","还原","关闭","后退","返回","前进","刷新","菜单"}
        details.append((roles[:5],sorted(controls),tab))
        if not (controls & {"最大化","最小化","还原"}) and (tab or "更多" in controls):
            matches.append(node)
    return _only(matches,"无法唯一确认文章标签的关闭按钮 "+str(details))


def web_nodes(doc, text_only=False):
    """一次调用获取公开页面的控件快照，避免长列表为每个字段跨进程访问。"""
    try:
        from pywinauto.uia_defines import IUIA
        from pywinauto.uia_element_info import UIAElementInfo
        from pywinauto.controls.uiawrapper import UIAWrapper
        api=IUIA()
        client=api.iuia
        request=client.CreateCacheRequest()
        for field in ("Name","ControlType","AutomationId"):
            request.AddProperty(getattr(api.UIA_dll,"UIA_"+field+"PropertyId"))
        condition=api.build_condition(control_type="Text") if text_only else api.true_condition
        values=doc.element_info.element.FindAllBuildCache(api.tree_scope["descendants"],condition,request)
        result=[]
        for i in range(values.Length):
            item=values.GetElement(i)
            role=api.known_control_type_ids.get(item.CachedControlType,"")
            name=(item.CachedName or "").strip()
            result.append((role,name,item.CachedAutomationId or "",item))
        return result,lambda raw:UIAWrapper(UIAElementInfo(raw))
    except (ImportError,AttributeError,TypeError,ValueError):
        nodes=doc.descendants(control_type="Text") if text_only else doc.descendants()
        return [(_role(n),_name(n),n.element_info.automation_id,n) for n in nodes],lambda node:node


def cards(doc):
    stamp = ""
    items = []
    nodes,wrap=web_nodes(doc)
    check_access(nodes)
    for role,name,_,item in nodes:
        if role=="Text":
            if re.fullmatch(r"(?:今[天日]|昨天|前天|(?:星期|周)[一二三四五六日天]|[\d年月日./-]+)(?:\s+\d{1,2}:\d{2})?",name):
                stamp = name
        if role=="Button":
            match = re.fullmatch(r"(.+?)\s+阅读\s*[\d.,+万亿]+\s*赞\s*[\d.,+万亿]*",name)
            if match:
                items.append(Card(normalize(match[1]),stamp,item,wrap))
    return items


class History(NativeClient):
    def __init__(self,account):
        super().__init__(account)
        self.anchor = None
        self.last_doc = None

    def transition(self,before):
        try:
            return self._web_doc(before)
        except _Pause as exc:
            if str(exc) in ("微信网页不可见","微信没有暴露唯一的内置网页"):
                return None
            raise

    @_safe
    def use_article_tab(self):
        ref=self.session.front()
        now=self._web_doc(ref)
        _need(now and _resource(now[3]) and _name(now[2])==self.account and self.anchor==ref,
              "切换文章分类前未确认公众号")
        def article_tab(doc):
            return _only((t for t in doc.descendants(control_type="TabItem") if _name(t)=="文章"),
                         "没有唯一的文章分类")
        tab=article_tab(now[2])
        if tab.iface_selection_item.CurrentIsSelected:
            return
        self.pace.before("加载历史")
        _need(self.session.front()==ref and tab.is_enabled() and tab.is_visible() and
              _name(tab)=="文章" and _name(now[2])==self.account and _resource(now[2].iface_value.CurrentValue),
              "公众号文章分类暂不可用")
        tab.iface_selection_item.Select()
        self.pace.mark("加载历史")
        time.sleep(2)
        def ready():
            current=self.transition(ref)
            if not current or not _resource(current[3]) or _name(current[2])!=self.account:
                return None
            if article_tab(current[2]).iface_selection_item.CurrentIsSelected:
                self.last_doc=current[3]
                return True
        _wait(ready,"微信未切换至文章分类",timeout=8)
        print("已选中",self.account,"文章分类",flush=True)

    @_safe
    def pending_state(self,pending):
        """仅检查程序本轮打开的窗口，输出布尔判断和固定的控件标识。"""
        author,day,title,hwnd,pid,stamp=pending
        ref=self.session.front()
        if ref[:2]!=(hwnd,pid) or author!=self.account or not self.session.is_web(ref):
            print("当前窗口与待处理的原文窗口不同")
            return
        current=self._web_doc(ref)
        if not current:
            print("当前微信页面未加载完毕")
            return
        doc,address=current[2:]
        link=urlsplit(address)
        official=link.hostname=="mp.weixin.qq.com" and link.scheme=="https"
        print("原文域名",official,"内置资源",_resource(address),"文章路径",link.path.startswith("/s"),
              "标题相符",normalize(_name(doc))==title)
        if not official:
            return
        nodes,_=web_nodes(doc)
        check_access(nodes)
        matches={key for _,_,key,_ in nodes if key in {"js_name","js_content","activity-name",
                                                       "js_article","js_author_name","js_video","js_audio"}}
        print("控件",sorted(matches),"署名相符",any(name==author for _,name,_,_ in nodes),
              "正文标题相符",any(normalize(name)==title for _,name,_,_ in nodes),
              "长链接字段",sorted(set(parse_qs(link.query))&{"__biz","sn","mid","idx"}))

    @_safe
    def recover(self,title,accept):
        try:
            ref=self.session.front()
        except _Pause:
            return False
        if not self.session.is_web(ref):
            return False
        now=self._web_doc(ref)
        if not now or normalize(_name(now[2]))!=title:
            return False
        self.anchor=ref
        return self.finish(ref,Card(title,"",None),accept,True)

    @_safe
    def capture(self, card, accept):
        before=self.session.front()
        _need(before==self.anchor and card.node.is_enabled(),"打开原文前窗口已切换")
        _need(normalize(_name(card.node)).startswith(card.title+" 阅读"),"文章卡片发生变化")
        card.node.iface_invoke.Invoke()
        self.pace.mark("打开原文")
        time.sleep(.6)
        return self.finish(before,card,accept)

    def finish(self,before,card,accept,recovery=False):
        started=time.monotonic()
        def opened():
            now=self.transition(before)
            if not now or _resource(now[3]):
                return None
            ref,root,doc,address=now
            parsed=urlsplit(address)
            if parsed.scheme!="https" or parsed.hostname!="mp.weixin.qq.com":
                return None
            nodes,wrap=web_nodes(doc)
            check_access(nodes)
            if not parsed.path.startswith("/s") or normalize(_name(doc))!=card.title:
                return None
            found={key for role,name,key,raw in nodes}
            if not {"js_name","js_article","activity-name","js_content"}<=found:
                if (time.monotonic()-started>3 and
                        is_nontext_page(nodes,address,self.account,getattr(self,"known_publisher",""))):
                    return (*now,None,None)
                return None
            def unique(key):
                return _only(((name,raw) for _,name,k,raw in nodes if k==key),"原文控件不唯一")
            _need(unique("js_name")[0]==self.account and normalize(unique("activity-name")[0])==card.title,
                  "原文署名或标题不符")
            article=wrap(unique("js_article")[1])
            body=wrap(unique("js_content")[1])
            return (*now,article,body)
        ref,root,doc,address,article,body=_wait(opened,"没有打开匹配的微信原文",timeout=14)
        clean=c.canonical(address)
        def confirm():
            now=self._web_doc(before)
            _need(now and now[0]==ref and normalize(_name(now[2]))==card.title and
                  c.canonical(now[3])==clean,"原文已切换，未执行关闭")
            return now[1]
        # 预先识别关页入口，以免批处理累积已打开的标签。
        public_page_close(root,card.title)
        post=None
        if body is not None:
            stamp=next((s for s in map(_name,article.children(control_type="Text"))
                        if re.fullmatch(r"\d{4}年\d{1,2}月\d{1,2}日 \d{1,2}:\d{2}",s)),"")
            paragraphs=[name for role,name,_,_ in web_nodes(body,True)[0] if role=="Text"]
            confirm()
            try:
                post=verified_article(self.account,card.title,address,stamp,paragraphs)
                post=preserve_layout(post,doc,body)
                confirm()
            except AccessPrompt:
                raise
            except _Pause as exc:
                if str(exc)!="微信正文为空或超出限制":
                    raise
        try:
            if not post:
                print("非图文卡片或没有可用正文，不入库",flush=True)
                return "无可用文字"
            return accept(post)
        finally:
            closer=public_page_close(confirm(),card.title)
            self._click(closer,ref)
            def restored():
                now=self.transition(before)
                if not now or not _resource(now[3]) or _name(now[2])!=self.account:
                    return None
                if recovery:
                    self.last_doc=now[3]
                if not now[2].descendants(control_type="TabItem"):
                    return None
                try:
                    return self.view()
                except _Pause as exc:
                    if str(exc)=="文章列表为空或窗口已改变":
                        return None
                    raise
            restored_page=_wait(restored,"原文已请求关闭，未回到原公众号列表",timeout=10)
            print("已关页并返回",self.account,"列表",len(restored_page[2]),flush=True)

    def view(self):
        # 页面切换后微信可能销毁上一组控件。仅重读列表，不重放开页、关页或输入。
        for attempt in range(4):
            try:
                return self._read_view()
            except _Pause as exc:
                if attempt==3 or not any(reason in str(exc) for reason in
                    ("COMError","ElementNotFoundError","NoPatternInterfaceError","微信网页不可见",
                     "文章列表为空或窗口已改变","没有打开公众号内置网页")):
                    raise
                time.sleep(.5*(attempt+1))

    @_safe
    def _read_view(self):
        ref = self.session.front()
        if self.anchor:
            _need(ref[:2]==self.anchor[:2],"公众号窗口已切换")
        current = self._web_doc(ref)
        _need(current is not None,"没有打开公众号内置网页")
        ref,root,doc,address = current
        if not _official_doc(doc,self.account):
            state=(_resource(address),_name(doc)==self.account,
                   self.last_doc == address,any(_name(n)=="文章" for n in doc.descendants(control_type="TabItem")))
            _need(self.anchor is not None and all(state),f"公众号主页特征发生变化，停止采集 {state}")
        data=cards(doc)
        _need(data and self.session.front()==ref,"文章列表为空或窗口已改变")
        self.anchor=ref
        self.last_doc=address
        return ref,doc,data

    def page(self):
        data = self.view()[2]
        return [card.title for card in data]

    @_safe
    def advance(self):
        ref,doc,old=self.view()
        before = [(x.label,x.title) for x in old]
        def check():
            _,page,items = self.view()
            keys = [(x.label,x.title) for x in items]
            if repeated_tail(before,keys):
                raise HistoryCycle("已返回重复的近期卡片，最后连续日期 "+old[-1].label)
            if keys != before and set(keys)-set(before):
                _need(set(before) & set(keys),"新旧两屏没有交集，无法确认文章连续性")
                return items
            if any(_name(n) in self._end_markers for n in page.descendants(control_type="Text")):
                return []
            return None
        try:
            scroll=old[-1].node.iface_scroll_item
        except Exception:
            scroll=None
        attempted=scroll is not None and not old[-1].node.is_visible()
        if attempted:
            _need(self.session.front()==ref,"滚动前微信窗口已变化")
            try:
                scroll.ScrollIntoView()
            except Exception as exc:
                if type(exc).__name__!="COMError":
                    raise
            self.pace.mark("加载历史")
            time.sleep(1.6)
            data=check()
            if data is not None:
                return data
        from pywinauto import mouse
        for attempt in range(7):
            # 控件滚动未加载出新卡片时，首个滚轮动作也算一次重试。
            if attempted or attempt:
                self.pace.before("加载历史")
            rect=doc.rectangle()
            point = ((rect.left+rect.right)//2,rect.top+int((rect.bottom-rect.top)*.78))
            gui=self.session.gui
            win=gui.WindowFromPoint(point)
            _need(win and gui.GetAncestor(win,2)==ref[0] and self.session.front()==ref,
                  "公众号列表被遮挡，停止滚动")
            mouse.scroll(coords=point,wheel_dist=-5)
            self.pace.mark("加载历史")
            time.sleep(1.4)
            data=check()
            if data is not None:
                return data
        raise _Pause("滚动后未发现新卡片，不能确认历史列表已到底")
