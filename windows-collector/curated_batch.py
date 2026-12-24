"""运行微信历史文章筛选与入库，不发送普通采集队列。"""
import argparse
import json
from math import ceil
from contextlib import closing
from datetime import date
import re
import time
from urllib.parse import urlsplit,parse_qs

import collector as c
from accounts import ACCOUNTS
from curated_history import History, exclusive, AccessPrompt, HistoryCycle
from curated_search import enter
from curated_rules import cutoff,day_text,rank,decide
from native import _Pause,_need

OK={"inserted","duplicate","dismissed"}
PENDING="等待补传"
WITH_LINK=OK|{PENDING}
TEMP_ERRORS={"网络或响应异常","HTTP 408","HTTP 429","HTTP 500","HTTP 502","HTTP 503","HTTP 504"}
ACCESS=re.compile("验证|登录|访问受限|操作频繁|环境异常|滑块")
INTERVALS={"公众号搜索":300, "打开原文":60, "加载历史":15}


class Pace:
    """在本机记录最早允许操作的时刻。切换账号、重启进程也沿用同一时间。"""
    def __init__(self,db):
        self.db=db

    def postpone(self,action,seconds):
        key="curated_due:"+action
        at=max(float(c.value(self.db,key,"0")),time.time()+seconds)
        c.set_value(self.db,key,at)

    def before(self,action):
        key="curated_due:"+action
        self.check_pause()
        delay=float(c.value(self.db,key,"0"))-time.time()
        if delay>0:
            print(action,"前等待",ceil(delay),"秒",flush=True)
            time.sleep(delay)
            self.check_pause()
        self.mark(action)

    def check_pause(self):
        _need(not c.value(self.db,"access_pause"),"微信已暂停，等待人工确认")
        _need(not c.value(self.db,"curated_stop"),"已按要求暂停，进度已保存")

    def mark(self,action):
        """操作前先占用间隔，控件响应后再从实际操作时间计时。"""
        self.postpone(action,INTERVALS[action])
        if action=="公众号搜索":
            self.postpone("打开原文",35)
            self.postpone("加载历史",30)
        elif action=="加载历史":
            self.postpone("打开原文",10)
        else:
            self.postpone("加载历史",15)


def publisher_id(url):
    return parse_qs(urlsplit(c.canonical(url)).query).get("__biz",[""])[0]


class Batch:
    def __init__(self,db,target,token,today):
        self.db=db
        self.target=target
        self.token=token
        self.today=today
        self.since=cutoff(today)
        self.opened=0
        self.added=0
        self.pace=Pace(db)
        self.db.execute("""CREATE TABLE IF NOT EXISTS curated (
            account TEXT,day TEXT,title TEXT,outcome TEXT,url TEXT,updated INTEGER,
            PRIMARY KEY(account,day,title))""")
        self.publishers={}
        for name,link in self.db.execute("SELECT account,url FROM curated WHERE url<>''"):
            self.check_publisher(name,link)

    def check_publisher(self,name,link):
        code=publisher_id(link)
        _need(name in ACCOUNTS,"公众号未登记")
        if name in self.publishers:
            _need(self.publishers[name]==code,"原文公开标识与该公众号历史记录不符")
        if code:
            _need(all(owner==name or known!=code for owner,known in self.publishers.items()),
                  "原文链接的公开标识已经属于其他公众号")
            self.publishers[name]=code

    def send(self,post,key=None):
        self.check_publisher(post["Account"],post["URL"])
        outcome=decide(post,self.since,self.today)
        if outcome!="入选":
            return outcome
        db=self.db
        c.save(db,post,post["Account"])
        url=c.canonical(post["URL"])
        result=db.execute("SELECT state,attempts,due FROM receipts WHERE target=? AND url=?",
                          (self.target,url)).fetchone()
        if result and result[0] in OK:
            return "dismissed" if result[0]=="dismissed" else "duplicate"
        if key:
            _need(key[0]==post["Account"] and key[2]==post["Title"],"待传记录与原文不符")
            self.record(key,PENDING,url)
            if (result and result[2]>time.time()) or float(c.value(db,"curated_upload_after","0"))>time.time():
                return PENDING
        state=c.upload(self.target,self.token,post)
        attempts=1 if not result else result[1]+1
        due=0 if state in OK else int(time.time())+min(1800,180*2**min(attempts-1,4))
        with db:
            db.execute("INSERT OR REPLACE INTO receipts VALUES(?,?,?,?,?)",
                       (self.target,url,state,attempts,due))
        if state=="inserted":
            self.added+=1
        if key and state in TEMP_ERRORS:
            c.set_value(db,"curated_upload_after",due)
            print("站点暂时不可用，已保留入选原文，稍后补传",state,flush=True)
            return PENDING
        if state not in OK:
            raise _Pause(f"上送异常 {state}，已保存入选文章")
        return state

    def retry_pending(self):
        if c.value(self.db,"access_pause") or c.value(self.db,"curated_stop"):
            return
        if max(float(c.value(self.db,key,"0")) for key in
               ("curated_upload_after","curated_retry_after"))>time.time():
            return
        row=self.db.execute("""SELECT q.account,q.day,p.title,q.url,p.body,p.published,l.structure
                FROM curated q JOIN posts p ON q.url=p.url AND p.title=q.title
                JOIN post_accounts a ON a.url=q.url AND a.account=q.account
                LEFT JOIN layouts l ON l.url=q.url
                LEFT JOIN receipts r ON q.url=r.url AND r.target=?
                WHERE q.outcome=? AND COALESCE(r.due,0)<=? ORDER BY q.updated LIMIT 1""",
                (self.target,PENDING,int(time.time()))).fetchone()
        if not row:
            return
        account,day,title,url,body,published,layout=row
        post=dict(Account=account,URL=url,Title=title,Original=body,Published=published)
        if layout and len(layout.encode())+len(body.encode())<3000000:
            post["Structure"]=layout
        c.set_value(self.db,"curated_retry_after",time.time()+60)
        outcome=self.send(post,row[:3])
        self.record(row[:3],outcome,url if outcome in WITH_LINK else "")
        print("筛选队列补传",account,title[:45],outcome,flush=True)

    def find_incomplete(self):
        # 旧版中断后只接回程序记录的这篇原文，不能发送普通队列中的其他缓存。
        active=c.value(self.db,"curated_active")
        if not active:
            return
        who,day,title,*_=json.loads(active)
        matches=list(self.db.execute("""SELECT p.url FROM posts p JOIN post_accounts a USING(url)
                 JOIN receipts r USING(url) WHERE a.account=? AND substr(p.published,1,10)=?
                 AND p.title=? AND r.target=? AND r.due>0 AND p.body<>''""",(who,day,title,self.target)))
        if len(matches)==1:
            self.check_publisher(who,matches[0][0])
            self.record((who,day,title),PENDING,matches[0][0])

    def process(self,ui,card,key):
        self.pace.before("打开原文")
        print("正在读取",ui.account,card.label,card.title,flush=True)
        self.opened+=1
        def accept(post):
            outcome=self.send(post,key)
            print(post["Published"],len(post["Original"]),"字",outcome,flush=True)
            self.record(key,outcome,post["URL"] if outcome in WITH_LINK else "")
            return outcome
        c.set_value(self.db,"curated_active",json.dumps([*key,*ui.anchor[:2],int(time.time())]))
        result=ui.capture(card,accept)
        c.set_value(self.db,"curated_active","")
        if result not in WITH_LINK:
            self.record(key,result)
        return result

    def record(self,key,outcome,url=""):
        with self.db:
            self.db.execute("INSERT OR REPLACE INTO curated VALUES(?,?,?,?,?,?)",
                           (*key,outcome,url,int(time.time())))

    def scan(self,account,pages,limit,core=False,articles=False):
        _need(not c.pause_reason(self.db,account),"采集已暂停 "+c.pause_reason(self.db,account))
        start=self.opened
        self.find_incomplete()
        self.retry_pending()
        ui=History(account)
        ui.pace=self.pace
        ui.known_publisher=self.publishers.get(account)
        recovered=False
        active=c.value(self.db,"curated_active")
        if active:
            author,day,title,hwnd,pid,stamp=json.loads(active)
            try:
                foreground=ui.session.front()[:2]
            except _Pause:
                foreground=None
            if author==account and time.time()-stamp<1800 and foreground==(hwnd,pid):
                def resume(post):
                    result=self.send(post,(account,day,title))
                    self.record((account,day,title),result,post["URL"] if result in WITH_LINK else "")
                    return result
                recovered=ui.recover(title,resume)
                if recovered and recovered not in WITH_LINK:
                    self.record((account,day,title),recovered)
                c.set_value(self.db,"curated_active","")
        if not recovered:
            enter(ui)
        if articles:
            ui.use_article_tab()
        page=1
        end_key="curated_end:"+("core:" if core else "standard:")+account
        keys={row[:3]:row[-1] for row in self.db.execute(
            "SELECT account,day,title,outcome FROM curated WHERE account=?",(account,))}
        prior={(account,published[:10],title):url for url,published,title in self.db.execute("""
            SELECT p.url,p.published,p.title FROM posts p JOIN receipts r USING(url)
            LEFT JOIN post_accounts a USING(url) WHERE coalesce(account,?)=? AND target=?
            AND state IN ('inserted','duplicate','dismissed')""",(ACCOUNTS[0],account,self.target))}
        end_seen=set()
        while True:
            self.retry_pending()
            current=ui.view()[2]
            calendar_day=date.today()
            chosen=[]
            older=0
            for card in current:
                day=day_text(card.label,calendar_day)
                if day and day<self.since:
                    older+=1
                    continue
                if day and day>self.today:
                    continue
                key=(account,day.isoformat() if day else card.label,card.title)
                previous=keys.get(key)
                if previous and previous not in {"其他实务候选","标题初筛排除"}:
                    continue
                priority=rank(card.title)
                if previous=="其他实务候选" and core and priority==1:
                    continue
                if previous=="标题初筛排除" and not priority:
                    continue
                prev=prior.get(key)
                if prev:
                    self.record(key,"duplicate",prev)
                    keys[key]="duplicate"
                    continue
                if not priority:
                    self.record(key,"标题初筛排除")
                    keys[key]="标题初筛排除"
                    continue
                if core and priority<2:
                    self.record(key,"其他实务候选")
                    keys[key]="其他实务候选"
                    continue
                chosen.append((priority,card,key))
            if chosen:
                _,card,key=max(chosen,key=lambda x:x[0])
                keys[key]=self.process(ui,card,key)
                if self.opened-start>=limit:
                    return
                continue
            print(account,"批次",page,"当前列表",len(current),"末条",current[-1].label,flush=True)
            tail=tuple((e.label,e.title) for e in current[-3:])
            _need(tail not in end_seen,"文章列表连续回到同一位置，未确认到底")
            end_seen.add(tail)
            if older>=min(3,len(current)) and all(
                    (day_text(e.label,calendar_day) or calendar_day)<self.since for e in current[-3:]):
                print(account,"已达到三年前的日期边界")
                c.set_value(self.db,end_key,"到达日期边界 "+self.since.isoformat())
                return
            if page>=pages:
                return
            self.pace.before("加载历史")
            try:
                more=ui.advance()
            except HistoryCycle as exc:
                print(account,str(exc),"没有达到三年前，保留断点")
                c.set_value(self.db,end_key,str(exc))
                return
            if not more:
                print(account,"历史列表到底")
                c.set_value(self.db,end_key,"列表到底 "+current[-1].label)
                return
            page+=1


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("accounts",nargs="+",choices=(*ACCOUNTS,"全部","暂停"))
    p.add_argument("--pages",type=int,default=1)
    p.add_argument("--limit",type=int,default=1)
    p.add_argument("--checked",action="store_true",help="仅在人工确认微信已正常后，解除首个公众号触发的暂停")
    p.add_argument("--settle",action="store_true",help="操作微信前先间隔 5 分钟")
    p.add_argument("--check-client",action="store_true",help="只读确认微信窗口是否就绪，不发起搜索")
    p.add_argument("--core",action="store_true",help="先回溯典型案例、裁判要旨、司法解释等明确栏目，其余实务候选留待普通批次")
    p.add_argument("--articles",action="store_true",help="选择微信公众号主页中的文章分类")
    p.add_argument("--as-of",type=date.fromisoformat,default=date.today(),
                   help="三年回溯的截止日期，跨日续采可以固定为第一次运行的日期")
    args=p.parse_args()
    if "暂停" in args.accounts:
        _need(args.accounts==["暂停"],"暂停须单独使用")
        with closing(c.connect(c.HOME/"cache.db")) as db:
            c.set_value(db,"curated_stop","1")
        print("已请求当前历史文章程序在下一步操作前暂停")
        return
    selected=list(dict.fromkeys(name for group in args.accounts for name in
                               (ACCOUNTS if group=="全部" else (group,))))
    _need(args.pages>0 and args.limit>0,"批次和篇数须为正数")
    _need(2000<=args.as_of.year and args.as_of<=date.today(),"回溯截止日期无效")
    if args.check_client:
        from curated_search import preflight
        with exclusive(),closing(c.connect(c.HOME/"cache.db")) as database:
            ui=History(selected[0])
            active=c.value(database,"curated_active")
            if active:
                try:
                    ui.pending_state(json.loads(active))
                except _Pause as error:
                    if ACCESS.search(str(error)):
                        c.pause(database,selected[0],str(error))
                    raise
            try:
                preflight(ui)
            except _Pause as exc:
                if isinstance(exc,AccessPrompt) or "要求访问验证" in str(exc) or "微信出现登录" in str(exc):
                    c.pause(database,selected[0],str(exc))
                raise
        return
    target,token=c.settings(False)
    _need(target and token,"未配置法研接收站点")
    with exclusive(),closing(c.connect(c.HOME/"cache.db")) as db:
        batch=Batch(db,target,token,args.as_of)
        print("范围",batch.since,batch.today,"站点",target)
        if args.checked:
            first=selected[0]
            _need(c.value(db,"access_pause").startswith(first+" "),"请核对触发暂停的公众号")
            with db:
                db.execute("UPDATE meta SET v='' WHERE k IN (?,?)",
                           ("access_pause",c.scoped("paused",first)))
        if args.settle:
            for kind in INTERVALS:
                batch.pace.postpone(kind,300)
        c.set_value(db,"curated_stop","")
        print("公众号搜索间隔至少 5 分钟，打开原文间隔至少 1 分钟，加载历史间隔至少 15 秒")
        for name in selected:
            try:
                batch.scan(name,args.pages,args.limit,core=args.core,articles=args.articles)
            except _Pause as exc:
                if isinstance(exc,AccessPrompt) or ACCESS.search(str(exc)):
                    c.pause(db,name,str(exc))
                raise
            finally:
                print("本次共打开",batch.opened,"新增",batch.added,flush=True)


if __name__=="__main__":
    try:
        main()
    except (RuntimeError,ValueError) as error:
        raise SystemExit(str(error)) from None
