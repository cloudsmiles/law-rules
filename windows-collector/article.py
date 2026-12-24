"""只解析调用者提供的公开微信文章 HTML，不请求网络。"""
from datetime import datetime, timedelta, timezone
from html import unescape, escape
from html.parser import HTMLParser
import re

from native import _url


from accounts import ACCOUNTS
_BLOCKS = {"p", "br", "div", "section", "li", "blockquote", "h1", "h2", "h3", "tr"}
_BLOCKS.update({'h4','h5','h6'})
_RICH = {'strong','b','blockquote','ul','ol','li','table','tr','td','th',*(f'h{i}' for i in range(1,7))}
_VOID = {"area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta",
         "param", "source", "track", "wbr"}
_VERIFY = re.compile(r"访问验证|安全验证|环境异常|请输入验证码|拖动滑块|请先登录|登录后查看|操作频繁|访问受限")


class _Page(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.stack = []
        self.fields = {"activity-name": [], "js_name": [], "publish_time": [],
                       "js_content": [], "page_title": []}
        self.meta = {}
        self.scripts = []
        self.count = {}
        self.challenge = False
        self.structure = []
        self.rich = False

    def handle_starttag(self, tag, attrs):
        attr = dict(attrs)
        parent, hidden = self.stack[-1][1:3] if self.stack else ("", False)
        style = dict(part.split(":",1) for part in re.sub(r"\s+|!important","",(attr.get("style") or "").lower()).split(";") if ":" in part)
        hidden = (hidden or tag in {"script", "noscript", "style", "template"} or
                  "hidden" in attr or style.get("display")=="none")
        if tag == "meta" and not hidden and not parent:
            key = (attr.get("property") or attr.get("name") or "").lower()
            self.meta[key] = (attr.get("content") or "").strip()
        if tag in {"iframe", "form"} and "wappoc_appmsgcaptcha" in (attr.get("src") or attr.get("action") or ""):
            self.challenge = True
        name = "page_title" if tag == "title" else attr.get("id")
        field = parent
        if not hidden and not parent and name in self.fields:
            field = name
            self.count[field] = self.count.get(field, 0) + 1
        # 只转换能确认的结构，不携带原网页的样式、事件、链接或脚本。
        markup = tag if tag in _BLOCKS | _RICH else ""
        if attr.get("role")=="heading" and tag not in _VOID:
            level=attr.get("aria-level") or "2"
            markup="h"+(level if re.fullmatch("[1-6]",level) else "2")
        inherited = self.stack[-1][4] if self.stack else False
        strong = not inherited and (tag in {"b","strong"} or
                     style.get("font-weight") in {"bold","bolder","600","700","800","900"})
        if inherited and markup in {"b","strong"}:
            markup=""
        emphasis = strong and tag not in _VOID and markup not in {"b","strong"}
        if not hidden and field == "js_content" and markup in _BLOCKS:
            self.fields[field].append("\n")
        if not hidden and field == 'js_content':
            if markup:
                self.structure.append(f'<{markup}>')
            if emphasis:
                self.structure.append('<strong>')
            self.rich |= markup in _RICH or emphasis
        if tag not in _VOID:
            if len(self.stack) >= 512:
                raise RuntimeError("微信页面嵌套异常")
            self.stack.append((tag, field, hidden, markup, inherited or strong, emphasis))

    def handle_endtag(self, tag):
        if tag in _VOID:
            return
        for i in range(len(self.stack)-1, -1, -1):
            if self.stack[i][0] == tag:
                for _,field,hidden,markup,_,emphasis in reversed(self.stack[i:]):
                    if not hidden and field == "js_content":
                        if emphasis:
                            self.structure.append('</strong>')
                        if markup:
                            self.structure.append(f'</{markup}>')
                        if markup in _BLOCKS:
                            self.fields[field].append("\n")
                del self.stack[i:]
                break

    def handle_data(self, data):
        if not self.stack:
            return
        tag, field, hidden = self.stack[-1][:3]
        if tag == "script" and not field:
            self.scripts.append(data)
        elif not hidden and field:
            # HTML 源码在行内标签之间的缩进不是段落。保留 <br> 与段落标签给出的换行。
            if field == "js_content" and ("\n" in data or "\r" in data) and not data.strip():
                return
            self.fields[field].append(data)
            if field == 'js_content':
                self.structure.append(escape(data, quote=False))

    def text(self, field):
        return "".join(self.fields[field]).strip()


def _published(page, script):
    zone = timezone(timedelta(hours=8))
    timestamp = re.search(r'''(?m)^\s*(?:(?:var|let|const)\s+)?ct\s*=\s*["']?(\d{10})\b''', script)
    if timestamp:
        return datetime.fromtimestamp(int(timestamp[1]), tz=zone).strftime("%Y-%m-%d %H:%M:%S")
    for stamp in (page.text("publish_time"), page.meta.get("article:published_time", "")):
        stamp = stamp.replace("年", "-").replace("月", "-").replace("日", "").strip()
        if not stamp:
            continue
        try:
            date = datetime.fromisoformat(stamp.replace("Z", "+00:00"))
        except ValueError:
            continue
        if date.tzinfo:
            date = date.astimezone(zone)
        return date.strftime("%Y-%m-%d %H:%M:%S")
    return ""


def parse_page(raw: bytes, url: str) -> dict:
    """账号、验证状态或正文不符合要求时抛出中文 RuntimeError。"""
    try:
        if isinstance(url, str) and "wappoc_appmsgcaptcha" in url:
            raise RuntimeError("微信要求访问验证，已暂停")
        source = _url(url)
        if not isinstance(raw, bytes) or not 0 < len(raw) <= 8 * 1024 * 1024:
            raise RuntimeError("微信页面为空或超过 8 MiB")
        html = raw.decode("utf-8-sig")
        page = _Page()
        page.feed(html)
        page.close()
        text = page.text("js_content")
        if (page.challenge or _VERIFY.search(page.text("page_title"))
                or (not text and (_VERIFY.search(html) or "wappoc_appmsgcaptcha" in html))
                or _VERIFY.fullmatch(text)):
            raise RuntimeError("微信要求登录或访问验证，已暂停")
        if not text or page.count.get("js_content") != 1:
            raise RuntimeError("微信页面没有唯一有效正文")
        script = "\n".join(page.scripts)
        names = set(re.findall(r'''(?:^|[;\n])\s*(?:(?:var|let|const)\s+)?nickname\s*=\s*["']([^'"\r\n]*)["']''', script))
        if page.text("js_name"):
            names.add(page.text("js_name"))
        if page.count.get("js_name", 0) > 1 or len(names) != 1 or not names.issubset(ACCOUNTS):
            raise RuntimeError("公众号署名缺失或不在已登记名单中")
        title = page.text("activity-name") or page.meta.get("og:title", "")
        if not title:
            match = re.search(r'''\bmsg_title\s*=\s*["']([^'"\r\n]+)["']''', script)
            title = unescape(match[1]).strip() if match else ""
        if not title or len(title) > 512 or page.count.get("activity-name", 0) > 1:
            raise RuntimeError("无法确认唯一的微信文章标题")
        if _VERIFY.fullmatch(title):
            raise RuntimeError("微信要求访问验证，已暂停")
        original = "\n".join(line.strip() for line in text.splitlines() if line.strip())
        extra = {'Structure': ''.join(page.structure)} if page.rich else {}
        return {**extra, "Account": next(iter(names)), "URL": source, "Title": title,
                "Published": _published(page, script), "Original": original}
    except RuntimeError:
        raise
    except Exception:
        raise RuntimeError("公众号网页编码或格式不可识别") from None
