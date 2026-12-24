"""只用本地合成数据测试历史筛选，不触碰真实桌面或站点。"""
from datetime import date
import unittest
from contextlib import closing
from unittest.mock import patch
from types import SimpleNamespace

import collector as c
from curated_rules import cutoff,day_text,decide,rank
from curated_batch import Batch,Pace
from curated_history import (Card, History, public_page_close, check_access, verified_article,
                             is_nontext_page, repeated_tail, AccessPrompt)
from curated_search import public_suggestion,query_suggestion
from native import _Pause
from local_labels import Label


def source():
    return dict(Account=c.ACCOUNT,Published="2023-12-24 09:00:00",Title="典型案例：买卖合同纠纷",
                URL="https://mp.weixin.qq.com/s/curation-test",
                Original="基本案情\n"+"买卖合同纠纷案件的合成资料。"*18+"\n裁判结果\n依法驳回上诉，维持原判。")


class Rules(unittest.TestCase):
    now=date(2026,12,24)

    def test_rate_limits_survive_restart(self):
        db=c.connect(":memory:")
        self.addCleanup(db.close)
        with patch("curated_batch.time.time",return_value=1000),patch("curated_batch.time.sleep") as delay:
            Pace(db).before("公众号搜索")
            delay.assert_not_called()
            Pace(db).before("公众号搜索")
            delay.assert_called_with(300)
            Pace(db).before("打开原文")
            delay.assert_called_with(35)
            Pace(db).before("打开原文")
            delay.assert_called_with(60)
        with patch("curated_batch.time.time",return_value=1100),patch("curated_batch.time.sleep") as delay:
            Pace(db).before("加载历史")
            delay.assert_not_called()
            Pace(db).before("加载历史")
            delay.assert_called_with(15)
            c.set_value(db,"access_pause","人工检查")
            with self.assertRaises(_Pause):
                Pace(db).before("公众号搜索")

    def test_pause_during_wait_prevents_next_search(self):
        with closing(c.connect(":memory:")) as db:
            pace=Pace(db)
            with patch("curated_batch.time.time",return_value=1000):
                pace.before("公众号搜索")
                with patch("curated_batch.time.sleep",side_effect=lambda _:c.pause(db,c.ACCOUNT,"请登录")):
                    with self.assertRaises(_Pause):
                        pace.before("公众号搜索")
                with patch("curated_batch.time.sleep") as sleep:
                    with self.assertRaises(_Pause):
                        Pace(db).before("公众号搜索")
                    sleep.assert_not_called()

    def test_cooldown_starts_after_search_completes(self):
        with closing(c.connect(":memory:")) as db:
            with patch("curated_batch.time.time",return_value=1000):
                Pace(db).before("公众号搜索")
            with patch("curated_batch.time.time",return_value=1020):
                Pace(db).mark("公众号搜索")
            with patch("curated_batch.time.time",return_value=1050),patch("curated_batch.time.sleep") as sleep:
                Pace(db).before("公众号搜索")
                sleep.assert_called_once_with(270)

    def test_first_wheel_retry_is_paced_after_scroll_into_view(self):
        # 用虚拟时钟和内存数据库模拟慢窗口，绝不导入真实的鼠标控制模块。
        clock=SimpleNamespace(now=1000.)
        clock.time=lambda:clock.now
        clock.sleep=lambda seconds:setattr(clock,"now",clock.now+seconds)
        actions=[]
        def slow_scroll():
            clock.sleep(4)
            actions.append(clock.now)
        fake_mouse=SimpleNamespace(scroll=lambda **kwargs:actions.append(clock.now))
        gui=SimpleNamespace(WindowFromPoint=lambda p:1,GetAncestor=lambda h,n:1)
        ref=(1,2,"公众号窗口")
        ui=object.__new__(History)
        ui.session=SimpleNamespace(gui=gui,front=lambda:ref)
        rect=SimpleNamespace(left=0,top=0,right=100,bottom=100)
        doc=SimpleNamespace(rectangle=lambda:rect,descendants=lambda **kwargs:[])
        node=SimpleNamespace(is_visible=lambda:False,iface_scroll_item=SimpleNamespace(ScrollIntoView=slow_scroll))
        first=Card("第一篇","昨天",node)
        second=Card("第二篇","前天",node)
        ui.view=lambda:(ref,doc,[first] if len(actions)<3 else [first,second])
        with closing(c.connect(":memory:")) as db,patch("curated_batch.time",clock),\
             patch("curated_history.time",clock),patch.dict("sys.modules",{"pywinauto":SimpleNamespace(mouse=fake_mouse)}):
            ui.pace=Pace(db)
            ui.pace.before("加载历史")
            self.assertEqual(ui.advance(),[first,second])
            self.assertEqual(actions,[1004,1019,1034])

    def test_days(self):
        self.assertEqual(cutoff(date(2024,2,29)),date(2021,2,28))
        for text,day in [("昨天",date(2026,12,23)),("前天",date(2026,12,22)),
                         ("星期二",date(2026,12,22)),("周四",date(2026,12,17)),
                         ("2024年1月1日",date(2024,1,1)),("12月30日",date(2025,12,30))]:
            self.assertEqual(day_text(text,self.now),day)
        for text in ("未显示","2024年13月99日",""):
            self.assertIsNone(day_text(text,self.now))

    def test_dates(self):
        post=source()
        self.assertEqual(decide(post,cutoff(self.now),self.now),"入选")
        for value in ("2023-12-23","2026-12-25",""):
            post["Published"]=value
            self.assertNotEqual(decide(post,cutoff(self.now),self.now),"入选")

    def test_policy(self):
        for title in ("司法解释理解与适用高研班","典型案例征集","劳动纠纷案例征文","招聘","第23期目录",
                      "某法院2025年拟聘用劳动合同制审判辅助人员公示","劳动合同制书记员培训报名公告"):
            self.assertEqual(rank(title),0)
        self.assertGreater(rank("收到录用通知后辞职，入职被拒如何索赔？"),0)
        for title in ("入库案例：确权之诉","法释〔2026〕21号！","行政处罚的价值定位思考",
                      "融资账户司法处置法律问题解析","公司以岗位消亡为由辞退员工，合法吗？"):
            self.assertGreater(rank(title),0)
        post=source()
        for body in ("基本案情，裁判结果","总结会议精神，做好各项安排。"*30):
            post["Original"]=body
            self.assertNotEqual(decide(post,cutoff(self.now),self.now),"入选")

    def test_event_requires_legal_detail(self):
        post=source()
        post["Title"]="校园普法活动，开学季"
        post["Original"]="本次活动现场介绍了《民法典》，学生们学习了相关法律规定。"*20
        self.assertEqual(decide(post,cutoff(self.now),self.now),"活动报道缺少实务内容")
        post["Original"]+="\n基本案情\n法院经审理认为，侵权人应当承担赔偿责任。"
        self.assertEqual(decide(post,cutoff(self.now),self.now),"入选")

    def test_cases_and_normative_titles(self):
        for title in ("广东高院发布2025年度商事金融十大案例","最高法印发植物新品种案件技术事实查明工作指引",
                      "最高人民法院发布《关于事业单位工作人员脱产参加全日制学历教育后违反服务期约定有关问题的批复》",
                      "最高法明确：缺席审判是否属于程序违法？","修订后的《中华人民共和国审计法实施条例》公布（附全文）"):
            self.assertEqual(rank(title),2,title)
        for title in ("电子送达后不点开短信算送达吗？","保险公司是否理赔？","能退吗？","法院：协议显失公平！"):
            self.assertEqual(rank(title),1,title)
        for title in ("年度十大案件宣传活动启动","【中国审判】南宁法院：数字赋能司法护航通商兴业",
                      "讲话（全文）","广东法院工作报告"):
            self.assertEqual(rank(title),0,title)

    def test_nontext_verifies_brand_and_publisher(self):
        self.assertEqual(rank("AI普法歌曲《合成标题》上线！"),0)
        self.assertGreater(rank("网络歌曲传播构成侵权吗？"),0)
        source_id="public123"
        url="https://mp.weixin.qq.com/s?mid=7&idx=3&sn=abc&__biz="+source_id
        nodes=[("Text",c.ACCOUNTS[1],"",None),("Group","","js_article",None)]
        self.assertTrue(is_nontext_page(nodes,url,c.ACCOUNTS[1],source_id))
        self.assertFalse(is_nontext_page(nodes,url,c.ACCOUNTS[0],source_id))
        self.assertFalse(is_nontext_page(nodes,url,c.ACCOUNTS[1],"other"))
        self.assertFalse(is_nontext_page(nodes,url,c.ACCOUNTS[1],""))
        nodes.append(("Button",c.ACCOUNTS[1],"js_name",None))
        self.assertFalse(is_nontext_page(nodes,url,c.ACCOUNTS[1],source_id))

    def test_repeated_history_is_not_coverage(self):
        history=[("2025年12月1日",str(i)) for i in range(10)]
        history.extend(("2025年5月1日",str(i)) for i in range(10,23))
        self.assertTrue(repeated_tail(history,history+history[:8]))
        self.assertFalse(repeated_tail(history,history+history[-7:]))
        self.assertFalse(repeated_tail(history,history+[("2025年4月2日","向前翻页")]))

    def test_targeted_delivery(self):
        with closing(c.connect(":memory:")) as db:
            batch=Batch(db,"https://site.test","mock",self.now)
            data=source()
            c.save(db,dict(data,Title="招聘公告",URL="https://mp.weixin.qq.com/s/other"))
            with patch.object(c,"upload",return_value="inserted") as send:
                self.assertEqual(batch.send(data),"inserted")
                self.assertEqual(batch.send(data),"duplicate")
                batch.send(dict(data,Title="招聘公告",URL="https://mp.weixin.qq.com/s/skipped"))
                send.assert_called_once_with(batch.target,batch.token,data)
            self.assertEqual(db.execute("select count(*) from posts").fetchone()[0],2)
            self.assertEqual(db.execute("select count(*) from receipts").fetchone()[0],1)
            self.assertEqual(batch.added,1)

    def test_fail_does_not_confirm(self):
        db=c.connect(":memory:")
        self.addCleanup(db.close)
        batch=Batch(db,"https://site.test","mock",self.now)
        with patch.object(c,"upload",return_value="HTTP 503"),self.assertRaises(_Pause):
            batch.send(source())
        self.assertGreater(db.execute("select due from receipts").fetchone()[0],0)
        self.assertEqual(batch.added,0)

    def test_retries_only_the_filtered_queue(self):
        db=c.connect(":memory:")
        self.addCleanup(db.close)
        batch=Batch(db,"https://site.test","mock",self.now)
        post=source()
        key=(c.ACCOUNT,post["Published"][:10],post["Title"])
        c.save(db,dict(post,Title="无关缓存",URL="https://mp.weixin.qq.com/s/old"))
        with patch.object(c,"upload",side_effect=["HTTP 502","duplicate"]) as send:
            with patch("curated_batch.time.time",return_value=400):
                self.assertEqual(batch.send(post,key),"等待补传")
                batch.retry_pending()
                self.assertEqual(send.call_count,1)
            with patch("curated_batch.time.time",return_value=600):
                batch.retry_pending()
                batch.retry_pending()
                self.assertEqual(send.call_count,2)
            self.assertEqual(db.execute("select outcome from curated").fetchone()[0],"duplicate")
            self.assertEqual(db.execute("select count(*) from receipts").fetchone()[0],1)
            self.assertEqual(batch.added,0)

    def test_biz_binding(self):
        db=c.connect(":memory:")
        self.addCleanup(db.close)
        batch=Batch(db,"https://site.test","mock",self.now)
        url="https://mp.weixin.qq.com/s?mid=7&idx=3&sn=abc&__biz="
        batch.check_publisher(c.ACCOUNTS[2],url+"publicA")
        batch.check_publisher(c.ACCOUNTS[2],url+"publicA")
        with self.assertRaises(_Pause):
            batch.check_publisher(c.ACCOUNTS[2],url+"publicB")
        with self.assertRaises(_Pause):
            batch.check_publisher(c.ACCOUNTS[3],url+"publicA")

    def test_prompt_vs_judgment(self):
        for role,label,aid in [("Text","当前环境异常，请完成验证后继续访问",""),
                               ("Edit","请输入验证码",""),("Text","","captcha_container"),
                               ("Button","开始验证",""),("Text","请登录","")]:
            with self.assertRaises(AccessPrompt):
                check_access([(role,label,aid,None)])
        paragraph="本案中，原告收到的验证码经审理查明系他人冒用。"
        check_access([("Text",paragraph,"",None)])
        args=(c.ACCOUNT,"典型案例","https://mp.weixin.qq.com/s/example?scene=discard","2025年12月4日 06:00")
        result=verified_article(*args,[paragraph]*25)
        self.assertEqual(result["URL"],"https://mp.weixin.qq.com/s/example")
        self.assertEqual(result["Original"],"\n".join([paragraph]*25))
        self.assertEqual(result["Published"],"2025-12-04 06:00:00")
        with self.assertRaises(AccessPrompt):
            verified_article(*args,["请输入验证码"])

    def test_on_verification_global_stop(self):
        db=c.connect(":memory:")
        self.addCleanup(db.close)
        c.pause(db,c.ACCOUNT,"微信要求访问验证")
        batch=Batch(db,"https://site.test","mock",self.now)
        with patch("curated_batch.History") as window:
            for account in c.ACCOUNTS:
                with self.assertRaises(_Pause):
                    batch.scan(account,1,1)
            window.assert_not_called()

    def test_core_pass_can_resume_general_candidates(self):
        db=c.connect(":memory:")
        self.addCleanup(db.close)
        batch=Batch(db,"https://site.test","mock",self.now)
        ordinary=Card("借款合同纠纷如何处理","昨天",None)
        core=Card("某地十件典型案例","昨天",None)
        items=[ordinary,core]
        ui=SimpleNamespace(view=lambda:(None,None,items),anchor=(5,6,""),account=c.ACCOUNT)
        seen=[]
        def capture(card,accept):
            seen.append(card.title)
            return accept(dict(source(),Title=card.title,Published="2026-12-23 09:00:00",
                               URL=source()["URL"]+str(len(seen))))
        ui.capture=capture
        with patch("curated_batch.History",return_value=ui),patch("curated_batch.enter"),\
             patch("curated_batch.time.sleep"),patch.object(c,"upload",return_value="inserted"):
            batch.scan(c.ACCOUNT,1,10,core=True)
            self.assertEqual(seen,[core.title])
            self.assertEqual(db.execute("select count(*) from curated where outcome='其他实务候选'").fetchone()[0],1)
            batch.scan(c.ACCOUNT,1,10)
            self.assertEqual(seen,[core.title,ordinary.title])
            self.assertEqual(db.execute("select count(*) from curated where outcome='其他实务候选'").fetchone()[0],0)

    def test_upgraded_titles_are_checked_once(self):
        with closing(c.connect(":memory:")) as db:
            batch=Batch(db,"https://site.test","mock",self.now)
            cards=[Card("最高人民法院发布关于某问题的批复","2026年12月23日",None),
                   Card("广东高院发布十大案例","2026年12月23日",None)]
            for card,state in zip(cards,("标题初筛排除","其他实务候选")):
                batch.record((c.ACCOUNT,"2026-12-23",card.title),state)
            ui=SimpleNamespace(view=lambda:(None,None,cards),anchor=(5,6,""),account=c.ACCOUNT)
            def capture(card,accept):
                return accept(dict(source(),Title=card.title,Published="2026-12-23 09:00:00",
                                   URL=source()["URL"]+str(cards.index(card))))
            ui.capture=capture
            with patch("curated_batch.History",return_value=ui),patch("curated_batch.enter"),\
                 patch("curated_batch.time.sleep"),patch.object(c,"upload",return_value="inserted") as send:
                batch.scan(c.ACCOUNT,1,10,core=True)
                batch.scan(c.ACCOUNT,1,10,core=True)
                self.assertEqual(send.call_count,2)
                self.assertEqual(batch.opened,2)
                self.assertEqual(db.execute("select count(*) from curated where outcome='inserted'").fetchone()[0],2)

    def test_replay_history_stop_and_resume(self):
        db=c.connect(":memory:")
        self.addCleanup(db.close)
        batch=Batch(db,"https://site.test","mock",self.now)
        accepted=Card("第一篇典型案例","2026年11月10日",None)
        pending=Card("第二篇典型案例","2026年11月9日",None)
        retry=Card("第三篇典型案例","2026年11月8日",None)
        previous=[Card("更早的案例"+str(i),"2023年12月23日",None) for i in range(3)]
        pages=[[accepted,Card("招聘公告","2026年11月10日",None)],
               [accepted,pending,retry],[retry,*previous]]
        opened=[]
        class Replay:
            account=c.ACCOUNT
            anchor=(1234,5678,"公众号")
            index=0
            session=SimpleNamespace(front=lambda:(2345,9999,"公众号"))
            def view(self):
                return self.anchor,None,pages[self.index]
            def advance(self):
                self.index+=1
                return pages[self.index]
            def capture(self,card,accept):
                opened.append(card.title)
                if card is pending and len(opened)==2:
                    raise AccessPrompt("微信要求访问验证")
                return accept(dict(source(),Title=card.title,Published=day_text(card.label,self_date).isoformat()+
                           " 10:00:00",URL=source()["URL"]+str(len(opened))))
        self_date=self.now
        with patch("curated_batch.History",side_effect=lambda _:Replay()),patch("curated_batch.enter"),\
             patch("curated_batch.time.sleep"),patch.object(c,"upload",return_value="inserted") as send:
            with self.assertRaises(AccessPrompt):
                batch.scan(c.ACCOUNT,8,10)
            self.assertEqual(send.call_count,1)
            batch.scan(c.ACCOUNT,8,10)
            self.assertEqual(send.call_count,3)
            self.assertEqual(opened,[accepted.title,pending.title,pending.title,retry.title])
            self.assertEqual(db.execute("select count(*) from curated").fetchone()[0],4)
            self.assertEqual(db.execute("select count(*) from posts").fetchone()[0],3)


class Control:
    def __init__(self,name,role="Button",parent=None):
        self.element_info=SimpleNamespace(name=name,control_type=role)
        self.container=parent
        self.nodes=[]
        if parent:
            parent.nodes.append(self)

    def parent(self):
        return self.container

    def children(self,control_type=None):
        return [n for n in self.nodes if not control_type or n.element_info.control_type==control_type]

    def descendants(self,control_type=None,title=None):
        nodes=[]
        for n in self.nodes:
            if (not title or n.element_info.name==title) and (not control_type or n.element_info.control_type==control_type):
                nodes.append(n)
            nodes.extend(n.descendants(control_type,title))
        return nodes

    def is_enabled(self):
        return True

    def is_visible(self):
        return True


class Controls(unittest.TestCase):
    def test_safe_close(self):
        root=Control("微信","Window")
        window=Control("","Pane",root)
        doc=Control("案例","Document",root)
        for panel in (window,doc):
            Control("关闭",parent=panel)
            Control("更多",parent=panel)
        Control("最小化",parent=window)
        with self.assertRaises(_Pause):
            public_page_close(root,"案例")
        page=Control("","Pane",root)
        button=Control("关闭",parent=page)
        Control("更多",parent=page)
        self.assertIs(public_page_close(root,"案例"),button)
        Control("关闭",parent=page)
        with self.assertRaises(_Pause):
            public_page_close(root,"案例")

    def test_ocr_matches_only_search_suggestion(self):
        box=Label("搜索",30,50,16)
        result=Label("上海一中法_公众号",80,164,15)
        items=[Label("上海一中法院",75,130,15),result,Label("中法院公众号",100,165,18)]
        self.assertIs(public_suggestion(items,box,"上海一中法院"),result)
        self.assertIsNone(public_suggestion(items,box,"最高人民法院"))
        self.assertIsNone(public_suggestion([Label("上海一中法院",70,180,16)],box,"上海一中法院"))

    def test_search_query_never_chooses_contact(self):
        box=Label("搜索",80,35,12)
        title=Label("最高人民法院",115,115,16)
        target=Label("·最高人民法院公众号",125,149,16)
        choices=[title,target,Label("最高人民法院公众号典型案例",110,183,16)]
        self.assertIs(query_suggestion(choices,box,c.ACCOUNT),target)
        self.assertIsNone(query_suggestion(choices+[Label("联系人",56,75,16)],box,c.ACCOUNT))
        self.assertIsNone(query_suggestion(choices,box,"人民法院报"))
        self.assertIsNone(query_suggestion(choices[1:],box,c.ACCOUNT))

    def test_transient_only(self):
        ui=object.__new__(History)
        with patch.object(ui,"_web_doc",side_effect=_Pause("微信网页不可见")):
            self.assertIsNone(ui.transition(None))
        with patch.object(ui,"_web_doc",side_effect=_Pause("微信要求访问验证")),self.assertRaises(_Pause):
            ui.transition(None)


if __name__=="__main__":
    unittest.main()
