"""微信没有 UIA 搜索框时，在本机识别搜索栏标签。无网络、无图像文件。"""
import asyncio
from dataclasses import dataclass
import re
import time

from native import _need, _Pause
from accounts import ACCOUNTS


@dataclass(frozen=True)
class Label:
    name: str
    x: int
    y: int
    height: int


async def _read(image, offset, scale):
    from winrt.windows.globalization import Language
    from winrt.windows.media.ocr import OcrEngine
    from winrt.windows.graphics.imaging import BitmapPixelFormat, SoftwareBitmap
    from winrt.windows.storage.streams import DataWriter
    engine = OcrEngine.try_create_from_language(Language("zh-CN"))
    _need(engine is not None,"本机没有 Windows 中文 OCR")
    writer = DataWriter()
    writer.write_bytes(image.convert("RGBA").tobytes("raw","BGRA"))
    bmp = SoftwareBitmap.create_copy_from_buffer(writer.detach_buffer(),BitmapPixelFormat.BGRA8,
                                                image.width,image.height)
    try:
        result = await engine.recognize_async(bmp)
        labels = []
        for line in result.lines:
            words = list(line.words)
            if not words:
                continue
            boxes = [word.bounding_rect for word in words]
            x1, y1 = min(b.x for b in boxes), min(b.y for b in boxes)
            x2, y2 = max(b.x+b.width for b in boxes),max(b.y+b.height for b in boxes)
            name = re.sub(r"\s+", "", line.text)
            labels.append(Label(name,round(offset[0]+(x1+x2)/2/scale),
                                round(offset[1]+(y1+y2)/2/scale),round((y2-y1)/scale)))
        return labels
    finally:
        bmp.close()
        writer.close()


def bounds(session,ref):
    gui = session.gui
    _need(session.front() == ref,"前台微信窗口发生变化")
    left,top = gui.ClientToScreen(ref[0],(0,0))
    _,_,w,h = gui.GetClientRect(ref[0])
    return left,top,w,h


def labels(session,ref,region,scale=3,contrast=False):
    from PIL import ImageGrab, ImageOps
    left,top,w,h = bounds(session,ref)
    x,y,right,bottom = region
    _need(0 <= x < right <= w and 0 <= y < bottom <= h,"微信可见区域不足")
    box = (left+x,top+y,left+right,top+bottom)
    image = ImageGrab.grab(bbox=box,all_screens=True)
    _need(bounds(session,ref)==(left,top,w,h),"识别时微信窗口已移动")
    image = ImageOps.grayscale(image)
    if image.resize((1,1)).getpixel((0,0)) < 125:
        image = ImageOps.invert(image)
    if contrast == "ink":
        from PIL import ImageFilter, ImageChops
        background = image.filter(ImageFilter.MaxFilter(9))
        image = ImageOps.invert(ImageChops.subtract(background,image,scale=0.25))
    elif contrast:
        bg = image.resize((1,1)).getpixel((0,0))
        image = image.point(lambda pixel: max(0,min(255,(pixel-bg+45)*6)))
    image = ImageOps.autocontrast(image).resize((image.width*scale,image.height*scale))
    try:
        return asyncio.run(_read(image,box[:2],scale))
    except _Pause:
        raise
    except Exception as exc:
        raise _Pause("Windows 本地文字识别失败 "+type(exc).__name__) from None


def activate(session,ref,item):
    from pywinauto import mouse
    point = (item.x,item.y)
    gui = session.gui
    handle = gui.WindowFromPoint(point)
    _need(handle and gui.GetAncestor(handle,2)==ref[0] and session.front()==ref,
          "识别位置被遮挡，未点击")
    mouse.click(coords=point)


def _lens(image):
    """在搜索栏前端检测带右下斜柄的空心圆，避免盲点固定位置。"""
    width,height=image.size
    pixels=image.load()
    # 限定微信顶部输入框的图标尺寸、位置及周围留白。
    points={(x,y) for x in range(width) for y in range(height) if pixels[x,y]<155}
    lenses=[]
    while points:
        part={points.pop()}
        todo=list(part)
        while todo:
            x,y=todo.pop()
            for dx in (-1,0,1):
                for dy in (-1,0,1):
                    nxt=(x+dx,y+dy)
                    if nxt in points:
                        part.add(nxt)
                        points.remove(nxt)
                        todo.append(nxt)
        if len(part)<16:
            continue
        x0,y0=map(min,zip(*part))
        x1,y1=map(max,zip(*part))
        w,h=x1-x0+1,y1-y0+1
        if not (9<=w<=28 and 9<=h<=28 and abs(w-h)<=2 and .12<=len(part)/(w*h)<=.52):
            continue
        def inside(a,b,c,d):
            return sum(a<=(x-x0)/w<c and b<=(y-y0)/h<d for x,y in part)
        if (inside(.25,.25,.55,.55)==0 and inside(.8,.8,1,1)>=2
                and inside(0,.8,.23,1)==0 and inside(.8,0,1,.23)==0
                and inside(0,.25,.2,.55)>0 and inside(.25,0,.55,.2)>0
                and inside(.6,.25,.88,.55)>0 and inside(.25,.6,.55,.88)>0):
            lenses.append((x0+w//2,y0+h//2,h))
    return lenses


def _search_icon(session,ref):
    from PIL import ImageGrab,ImageOps
    left,top,w,h=bounds(session,ref)
    area=(left+58,top+8,left+min(264,w//2),top+85)
    image=ImageGrab.grab(bbox=area,all_screens=True).convert("L")
    if image.resize((1,1)).getpixel((0,0))<125:
        image=ImageOps.invert(image)
    marks=_lens(ImageOps.autocontrast(image))
    if len(marks)==1:
        x,y,size=marks[0]
        if 12<=x<=image.width-12 and 10<=y<=image.height-10:
            return Label("搜索图标",area[0]+x,area[1]+y,size)
    return None


def search_box(session,ref):
    left,top,w,h = bounds(session,ref)
    _need(w>=560 and h>=360,"未确认微信已登录主界面")
    areas = [(0,0,min(w//2,450),min(112,h//6)),(55,0,min(w//2,300),min(80,h//6)),
             (72,10,min(w//2,238),min(69,h//6))]
    print(f"微信客户区 {w}×{h}，正在检查顶部搜索栏",flush=True)
    for area,scale,contrast in [(areas[0],3,False),(areas[1],4,True),(areas[2],3,False),
                                (areas[2],5,True),(areas[1],2,False), (areas[1],4,"ink"),
                                ((50,0,min(w//2,350),120),4,"ink")]:
        def locate():
            rows = labels(session,ref,area,scale,contrast)
            found = [n for n in rows if re.fullmatch(r"[QqO〇0○🔍|丨。]?(?:搜(?:索|一搜)|Search)[+＋]?",n.name)
                     and n.x-left > 45 and n.y-top < min(100,h//6)]
            _need(len(found)<=1,"出现多个搜索栏")
            return found[0] if found else None
        box = locate()
        if box is not None:
            time.sleep(.3)
            _need(box == locate(),"微信搜索栏位置不稳定")
            return box
    icon=_search_icon(session,ref)
    if icon:
        time.sleep(.3)
        _need(icon==_search_icon(session,ref),"搜索图标位置变化")
        return icon
    raise _Pause("未能唯一识别顶部搜索栏，未输入文字")


def _blinking_caret(session,ref,box):
    from PIL import ImageChops,ImageGrab
    left,top,w,h=bounds(session,ref)
    rect=(max(left,box.x-28),max(top,box.y-20),min(left+w,box.x+64),min(top+h,box.y+21))
    first=ImageGrab.grab(bbox=rect,all_screens=True).convert("L")
    for _ in range(7):
        time.sleep(.18)
        _need(bounds(session,ref)==(left,top,w,h),"焦点检查时窗口已变化")
        nxt=ImageGrab.grab(bbox=rect,all_screens=True).convert("L")
        diff=ImageChops.difference(first,nxt).point(lambda v:255 if v>=40 else 0)
        r=diff.getbbox()
        if r and 1<=r[2]-r[0]<=3 and 10<=r[3]-r[1]<=36 and abs(rect[1]+(r[1]+r[3])/2-box.y)<9:
            return True
    return False


def type_search(session, ref, account):
    from pywinauto.keyboard import send_keys
    _need(account in ACCOUNTS,"未登记公众号")
    box = search_box(session,ref)
    print("已通过本机识别确认搜索位置",flush=True)
    left,top,w,h = bounds(session,ref)
    activate(session,ref,box)
    time.sleep(.5)
    # 点击后再次确认搜索栏仍在原处，拒绝向不明编辑区域输入。
    active = session.front()
    _need(active[1] == ref[1],"搜索栏切换到了其他进程")
    left,top,w,h = bounds(session,active)
    _need(left<=box.x<left+w and top<=box.y<top+h,"搜索弹窗位置不符")
    region = (max(0,box.x-left-20),max(0,box.y-top-22),
              min(w,box.x-left+220),min(h,box.y-top+22))
    for scale,contrast in ((2,"ink"),(3,"ink"),(3,False),(3,True),(2,False)):
        if any(account == n.name and abs(n.y-box.y)<14 for n in labels(session,active,region,scale,contrast)):
            print(f"已有{account}搜索词，继续核对结果",flush=True)
            return box
    focus = _blinking_caret(session,active,box)
    _need(focus and session.front()==active, "未确认搜索框的闪烁光标，没有输入文字")
    # 不按 Enter、不使用剪贴板，且只发送固定的公众号名称。
    send_keys(account, pause=.04, turn_off_numlock=False, vk_packet=True)
    return box


def official_row(rows, box, account):
    _need(account in ACCOUNTS,"未登记公众号")
    sections = {"公众号","已关注的公众号","订阅号","联系人","群聊","聊天记录","小程序","视频号","服务号"}
    section = None
    candidates = []
    for row in sorted(rows,key=lambda label: label.y):
        if row.y <= box.y+16:
            continue
        label = row.name.strip("·>›﹥＞〉∨∧↑↓:：")
        if label in sections:
            section = label
        if section in {"联系人","群聊","聊天记录","小程序","视频号","服务号"}:
            continue
        # 微信有时将头像图标、公众号名和分类徽标识别成同一行。
        if re.fullmatch(r"[^一-龥a-zA-Z0-9]?" + re.escape(account) + r"[^一-龥a-zA-Z0-9]?公众号",row.name):
            candidates.append(row)
            continue
        # 两种缩放在同一行分别完整识别前四字和后五字，重叠三字也必须一致。
        if (account == ACCOUNTS[0] and row.name.endswith(account[1:]+"公众号") and len(row.name)==len(account)+4
                and any(abs(n.y-row.y)<6 and abs(n.x-row.x)<18 and n.name.endswith("公众号")
                        and n.name[1:5]==account[:4] and len(n.name) in {10,11} for n in rows)):
            candidates.append(row)
            continue
        if section in {"公众号","已关注的公众号","订阅号"} and row.name == account:
            candidates.append(row)
    _need(not candidates or max(n.y for n in candidates)-min(n.y for n in candidates)<8,
          "搜索结果含多个同名公众号，未选择")
    return candidates[0] if candidates else None


def select_official(session, box, account):
    ref = session.front()
    left,top,w,h = bounds(session,ref)
    area = (max(0,box.x-left-65),max(0,box.y-top-24),
            min(w,box.x-left+275),min(h,box.y-top+680))
    def locate():
        merged = []
        for scale,contrast in ((2,"ink"),(3,"ink"),(2,False),(3,False),(3,True),(4,"ink")):
            rows = labels(session,ref,area,scale,contrast)
            for row in rows:
                if not any(abs(n.y-row.y)<8 and n.name==row.name for n in merged):
                    merged.append(row)
        relevant = []
        for row in merged:
            if row.y<=box.y+20 or "公众号" not in row.name:
                continue
            if any(abs(row.y-r.y)<9 for r in relevant):
                continue
            relevant.append(row)
        for r in relevant[:3]:
            band = (area[0],max(0,r.y-top-18),area[2],min(h,r.y-top+18))
            for s,ct in ((3,"ink"),(4,False),(4,"ink"),(5,True)):
                for n in labels(session,ref,band,s,ct):
                    if abs(r.y-n.y)<8 and not any(abs(n.y-v.y)<8 and n.name==v.name for v in merged):
                        merged.append(n)
        return official_row(merged,box,account)
    time.sleep(1)
    item = locate()
    if item:
        time.sleep(.35)
        again = locate()
        _need(again and abs(item.y-again.y)<4 and abs(item.x-again.x)<10,"微信搜索结果发生变化，未选择")
        activate(session,ref,item)
        return
    raise _Pause(f"没有识别到公众号分类下唯一的{account}，未点击联系人或聊天")
