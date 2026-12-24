"""核对本站公众号计数和本机筛选记录。只读，不接触微信窗口。"""
import argparse
import json
import sqlite3
import time
from collections import Counter
from contextlib import closing
from urllib.request import Request,build_opener
from urllib.error import HTTPError,URLError
import collector as c
from curated_rules import rank

_last_read=0.

def call(site, api, payload, retry=True):
    global _last_read
    wait=_last_read+3-time.monotonic()
    if wait>0:
        time.sleep(wait)
    _last_read=time.monotonic()
    body=json.dumps(payload,ensure_ascii=False).encode()
    request=Request(site+"/api/"+api,body,{"Content-Type":"application/json"})
    try:
        with build_opener(c.NoRedirect).open(request,timeout=15) as response:
            return json.load(response)
    except HTTPError as exc:
        if retry and exc.code in (502,503,504):
            print(f"站点短暂不可用 HTTP {exc.code}，60 秒后重试当前记录",flush=True)
            time.sleep(60)
            return call(site,api,payload,False)
        raise SystemExit(f"站点核对暂停 HTTP {exc.code}，没有重复请求") from None
    except (URLError,TimeoutError,ConnectionError):
        if retry:
            print("站点回读网络中断，30 秒后只重试当前记录")
            time.sleep(30)
            return call(site,api,payload,False)
        raise SystemExit("网络暂不可用，站点核对已停止") from None


def verify(db,site,name,samples,offset=0):
    url_rows={}
    for page in range(max(1,samples)):
        library=call(site,"library",{"Filter":{"Account":name,"Record":False,"Page":page}})
        for row in library["Items"]:
            if row["account"]!=name:
                raise RuntimeError("站点署名筛选异常")
            url_rows.setdefault(c.canonical(row["url"]),row)
        if len(url_rows)>=samples or library["Total"]<=20*(page+1):
            break
    count=0
    for index,(url,row) in enumerate(list(url_rows.items())[offset:samples],offset):
        try:
            detail=call(site,"detail",{"ID":int(row["id"])})
        except SystemExit:
            print("未完成的记录",name,"序号",index+1,"文章",row["id"],"本段通过",count)
            raise
        source=db.execute("SELECT title,published,body FROM posts WHERE url=?",(url,)).fetchone()
        if (not source or detail["Author"]!=name or c.canonical(detail["URL"])!=url
             or tuple(source)!=(detail["Title"],detail["Published"],detail["Original"])):
            print("待排查原文差异",name,row["id"],row["article"][:55])
            continue
        count+=1
    return count


def main():
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--verify",type=int,default=0,help="每个公众号比对最新的 N 篇详情")
    ap.add_argument("--only",nargs="+",choices=c.ACCOUNTS,help="限定需要回读全文的公众号")
    ap.add_argument("--offset",type=int,default=0,help="账号记录顺序未变时，从此位置继续比对")
    params=ap.parse_args()
    if params.offset and (not params.only or len(params.only)!=1 or not 0<=params.offset<params.verify):
        ap.error("--offset 仅用于继续核对一个账号")
    site,_=c.settings(False)
    remote=call(site,"overview",{})
    accounts={r["name"]:int(r["total"]) for r in remote["accounts"]}
    matched=0
    with closing(sqlite3.connect((c.HOME/"cache.db").as_uri()+"?mode=ro",uri=True)) as db:
        print("公众号 | 已筛选 | 本批新增 | 已有 | 站点文章数 | 最早筛选日 | 最早入库原文日期")
        for name in c.ACCOUNTS:
            total,added,old,earliest,published=db.execute("""SELECT count(*),sum(outcome='inserted'),
                    sum(outcome='duplicate'),min(NULLIF(day,'')),
                    min(CASE WHEN outcome IN ('inserted','duplicate') THEN substr(p.published,1,10) END)
                    FROM curated LEFT JOIN posts p USING(url) WHERE account=?""",(name,)).fetchone()
            print(name,total,added or 0,old or 0,accounts.get(name,"未知"),earliest or "—",
                  published or "—",sep=" | ")
            if params.verify>0 and accounts.get(name,0) and (not params.only or name in params.only):
                passed=verify(db,site,name,params.verify,params.offset)
                matched+=passed
                print(name,"已逐篇比对一致",passed,"篇",flush=True)
        print("站点共",sum(accounts.get(a,0) for a in c.ACCOUNTS),"篇")
        held=list(db.execute("SELECT account,count(*) FROM curated WHERE outcome='其他实务候选' GROUP BY account"))
        if held:
            print("已初筛、尚未读取的其他实务候选",dict(held))
        reconsider=Counter(account for account,title in db.execute(
            "SELECT account,title FROM curated WHERE outcome='标题初筛排除'") if rank(title))
        if reconsider:
            print("按现行规则需要重新查看的标题",dict(reconsider))
        pending=list(db.execute("SELECT account,count(*) FROM curated WHERE outcome='等待补传' GROUP BY account"))
        if pending:
            print("本机已选、站点待确认",dict(pending))
        for key,status in db.execute("SELECT k,v FROM meta WHERE k LIKE 'curated_end:%'"):
            _,kind,name=key.split(":",2)
            print(name, "重点栏目" if kind=="core" else "普通批次",status)
        if params.verify>0:
            print("本机与站点署名、日期、标题、链接、全文完全一致",matched,"篇")
        if c.value(db,"access_pause"):
            print("全局暂停",c.value(db,"access_pause"))


if __name__=="__main__":
    main()
