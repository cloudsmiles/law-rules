import html
import re
from dataclasses import dataclass
from datetime import datetime, timezone
from html.parser import HTMLParser
from typing import List


@dataclass
class Article:
    title: str = ""
    author: str = ""
    publish_timestamp: int = 0
    content: str = ""
    captcha_required: bool = False


class ContentParser(HTMLParser):
    def __init__(self) -> None:
        super().__init__()
        self.in_content = False
        self.in_script = False
        self.content_parts: List[str] = []
        self.scripts: List[str] = []
        self.forms: List[str] = []
        self.in_form = False
        self.form_parts: List[str] = []
        self.meta: dict = {}

    def handle_starttag(self, tag: str, attrs: list) -> None:
        attributes = dict(attrs)
        if tag == "meta":
            key = attributes.get("property") or attributes.get("name")
            value = attributes.get("content")
            if key and value:
                self.meta[key.lower()] = value
        if tag == "div" and attributes.get("id") == "js_content":
            self.in_content = True
        if tag == "script":
            self.in_script = True
        if tag == "form":
            self.in_form = True
            self.form_parts = []

    def handle_endtag(self, tag: str) -> None:
        if tag == "div" and self.in_content:
            self.in_content = False
        if tag == "script":
            self.in_script = False
        if tag == "form" and self.in_form:
            self.forms.append("".join(self.form_parts))
            self.in_form = False

    def handle_data(self, data: str) -> None:
        if self.in_content:
            self.content_parts.append(data)
        if self.in_script:
            self.scripts.append(data)
        if self.in_form:
            self.form_parts.append(data)


def parse_article(page_html: str) -> Article:
    parser = ContentParser()
    parser.feed(page_html)
    scripts = "\n".join(parser.scripts)
    page_lower = page_html.lower()
    captcha_required = (
        "wappoc_appmsgcaptcha" in page_lower
        or "访问验证" in page_html
        or "环境异常" in page_html
    )

    return Article(
        title=_extract_string(scripts, "msg_title") or parser.meta.get("og:title", ""),
        author=_extract_string(scripts, "nickname") or parser.meta.get("author", ""),
        publish_timestamp=_extract_int(scripts, "ct"),
        content=clean_text("\n".join(parser.content_parts)),
        captcha_required=captcha_required,
    )


def clean_text(raw_text: str) -> str:
    text = html.unescape(raw_text)
    text = re.sub(r"\s+", " ", text)
    lines = [line.strip() for line in text.split(" ") if line.strip()]
    promotion_patterns = (
        "扫码关注",
        "添加微信",
        "关注公众号",
        "获取更多课程",
        "加微信",
    )
    cleaned = [
        line for line in lines if not any(pattern in line for pattern in promotion_patterns)
    ]
    return "\n".join(cleaned)


def _extract_string(script: str, name: str) -> str:
    pattern = rf"\b{re.escape(name)}\s*=\s*['\"](.*?)['\"]"
    match = re.search(pattern, script, re.DOTALL)
    if not match:
        return ""
    return html.unescape(match.group(1)).strip()


def _extract_int(script: str, name: str) -> int:
    pattern = rf"\b{re.escape(name)}\s*=\s*['\"]?(\d+)"
    match = re.search(pattern, script)
    if not match:
        return 0
    return int(match.group(1))


def format_date(timestamp: int) -> str:
    if timestamp <= 0:
        return ""
    return datetime.fromtimestamp(timestamp, tz=timezone.utc).strftime("%Y-%m-%d")
