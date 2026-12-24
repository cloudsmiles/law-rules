"""从已核对的 js_content 子树读取段落。版式不能引入正文以外的文字。"""
from dataclasses import dataclass
from html import escape
import re
import time


def compact(text):
    return re.sub(r"\s+", "", text)


@dataclass(frozen=True)
class Run:
    text: str
    tag: str = ""
    strong: bool = False
    block: int = 0


def _snapshot(content, pattern):
    """一次缓存正文子树。通用 Group/Pane 和行内 span 不构成段落边界。"""
    from pywinauto.uia_defines import IUIA
    api=IUIA()
    ids=api.UIA_dll
    request=api.iuia.CreateCacheRequest()
    request.TreeScope=ids.TreeScope_Subtree
    for name in ("Name","ControlType","AriaRole","HeadingLevel","LocalizedControlType"):
        request.AddProperty(getattr(ids,"UIA_"+name+"PropertyId"))
    tree=content.BuildUpdatedCache(request)
    runs=[]
    serial=0
    failures=0
    deadline=time.monotonic()+3

    def visit(node,tag="",bold=False,block=0,depth=0):
        nonlocal serial,failures
        if depth>100 or len(runs)>15000:
            raise ValueError("正文结构过大")
        control=node.CachedControlType
        role=str(node.GetCachedPropertyValue(ids.UIA_AriaRolePropertyId)).casefold()
        local=str(node.GetCachedPropertyValue(ids.UIA_LocalizedControlTypePropertyId)).casefold()
        level=node.GetCachedPropertyValue(ids.UIA_HeadingLevelPropertyId)
        if isinstance(level,int) and ids.HeadingLevel1<=level<ids.HeadingLevel1+6:
            tag="h"+str(level-ids.HeadingLevel1+1)
        elif role=="heading" or local in ("标题","heading"):
            tag="h2"
        elif role=="blockquote" or local in ("块引用","引用","blockquote"):
            tag="blockquote"
        elif role=="listitem" or control==ids.UIA_ListItemControlTypeId:
            tag="li"
        elif role=="paragraph" or local in ("段落","paragraph"):
            tag=tag or "p"
        else:
            tag=tag or ""
        if tag and (not block or role in ("paragraph","heading","listitem","blockquote")
                    or local in ("段落","paragraph","标题","heading")):
            serial+=1
            block=serial
        bold=bold or role in ("strong","bold")
        if control==ids.UIA_TextControlTypeId:
            text=node.CachedName or ""
            if not compact(text):
                return
            if not bold and pattern is not None and failures<3 and time.monotonic()<deadline:
                try:
                    weight=pattern.RangeFromChild(node).GetAttributeValue(ids.UIA_FontWeightAttributeId)
                    bold=isinstance(weight,(int,float)) and weight>=600
                except Exception:
                    failures+=1
            runs.append(Run(text,tag,bold,block))
            return
        children=node.GetCachedChildren()
        if children:
            for i in range(children.Length):
                visit(children.GetElement(i),tag,bold,block,depth+1)
    visit(tree)
    return runs


def _tree_lines(runs):
    if not runs or not all(r.block for r in runs):
        return []
    lines=[]
    last=None
    for run in runs:
        if last!=run.block:
            lines.append([])
            last=run.block
        lines[-1].append(run.text)
    return ["".join(line).strip() for line in lines]


def _markup(lines,runs):
    # 利用非空白字符偏移映射粗体范围，段落原有的中英文间距保持不变。
    tags=[]
    bold=[]
    for run in runs:
        width=len(compact(run.text))
        tags.extend([run.tag]*width)
        bold.extend([run.strong]*width)
    offset=0
    markup=[]
    for line in lines:
        width=len(compact(line))
        roles=set(tags[offset:offset+width])
        tag=next(iter(roles)) if len(roles)==1 else "p"
        if tag not in {"p","blockquote","li","h1","h2","h3","h4","h5","h6"}:
            tag="p"
        is_bold=False
        pieces=[]
        for char in line:
            if not char.isspace():
                active=bool(bold and bold[offset])
                if active!=is_bold:
                    pieces.append("<strong>" if active else "</strong>")
                    is_bold=active
                offset+=1
            pieces.append(escape(char,quote=False))
        if is_bold:
            pieces.append("</strong>")
        markup.append(f"<{tag}>{''.join(pieces)}</{tag}>")
    return "".join(markup)


def with_layout(post, ranged="", runs=()):
    """优先使用正文文本范围的段落，只接受与控件逐字相符的结果。"""
    original=post["Original"]
    expected=compact(original)
    if not expected or len(expected)>300000:
        return post
    if compact("".join(run.text for run in runs))!=expected:
        runs=()
    lines=[s.strip() for s in ranged.replace("\ufffc","").splitlines() if s.strip()]
    if compact("".join(lines))!=expected or (len(lines)<2 and "\n" in original):
        lines=_tree_lines(runs)
    if not lines or (len(lines)<2 and "\n" in original and len(expected)>180):
        return post
    lines=[s.strip() for line in lines for s in line.splitlines() if s.strip()]
    body="\n".join(lines)
    if not 40<=len(body)<=300000 or compact(body)!=expected:
        return post
    structure=_markup(lines,runs)
    if len(structure.encode())+len(body.encode())>3000000:
        return dict(post,Original=body)
    return dict(post,Original=body,Structure=structure)


def preserve_layout(post,doc,body):
    """只读取已验明的正文，不复制网页、不读取整窗文字。缺少接口时沿用已验明的文本。"""
    try:
        content=body.element_info.element
    except AttributeError:
        return post
    pattern=None
    ranged=""
    try:
        pattern=doc.iface_text
        ranged=pattern.RangeFromChild(content).GetText(300001) or ""
    except Exception:
        pass
    try:
        runs=_snapshot(content,pattern)
    except Exception:
        runs=()
    return with_layout(post,ranged,runs)
