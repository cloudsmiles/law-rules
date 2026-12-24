"""全部为内存中的合成正文与模拟控件。"""
from contextlib import closing
from datetime import date
from types import SimpleNamespace
import unittest
from unittest.mock import Mock,patch

from article import parse_page
import collector as c
from curated_batch import Batch, PENDING
from wechat_layout import Run, compact, preserve_layout, with_layout


TITLE="买卖合同典型案例"
URL="https://mp.weixin.qq.com/s/public-test"
BODY="2025年7月1日，买方只支付了2000元，卖方要求补齐剩余款项。法院经审理认为，应当依照约定履行合同。"
SAMPLE=dict(Title=TITLE,URL=URL,Account=c.ACCOUNT,Published="2025-08-01 12:00:00",
            Original="基本\n案情\n2025\n年\n7\n月\n1\n"+BODY.split("1",1)[1])
RUNS=[Run("基本","h2",block=1),Run("案情","h2",block=1),
      Run(BODY.split("2000")[0],"p",block=2),Run("2000元","p",True,2),
      Run(BODY.split("2000元")[1],"p",block=2)]


class LayoutTest(unittest.TestCase):
    def test_gets_only_verified_content_range(self):
        content=object()
        data=Mock()
        data.RangeFromChild.return_value.GetText.return_value="基本案情\r\n"+BODY
        doc=SimpleNamespace(iface_text=data)
        body=SimpleNamespace(element_info=SimpleNamespace(element=content))
        with patch("wechat_layout._snapshot",return_value=RUNS):
            post=preserve_layout(SAMPLE,doc,body)
        data.RangeFromChild.assert_called_once_with(content)
        self.assertEqual(post["Original"],"基本案情\n"+BODY)
        self.assertIn("<h2>基本案情</h2>",post["Structure"])
        self.assertIn("<strong>2000元</strong>",post["Structure"])
        self.assertEqual(compact(post["Original"]),compact(SAMPLE["Original"]))
        self.assertIn("2025\n年",SAMPLE["Original"])

    def test_tree_fallback_and_no_new_text(self):
        self.assertEqual(with_layout(SAMPLE,"其他页面的文字",RUNS)["Original"],"基本案情\n"+BODY)
        self.assertIs(with_layout(SAMPLE,"不是正文",[Run("其他内容","h2")]),SAMPLE)
        self.assertIs(with_layout(SAMPLE,"",[Run(SAMPLE["Original"])]),SAMPLE)
        post=with_layout(SAMPLE,"基本案情\n"+BODY,[Run("恶意内容","h2")])
        self.assertEqual(post["Structure"],"<p>基本案情</p><p>"+BODY+"</p>")

    def test_untrusted_markup_escaped(self):
        text="证据中记载 <script> 和 & 字符。"+BODY
        post=with_layout(dict(SAMPLE,Original=text),"",[Run(text,"script",block=1)])
        self.assertIn("&lt;script&gt;",post["Structure"])
        self.assertIn("&amp;",post["Structure"])
        self.assertNotIn("<script>",post["Structure"])
        self.assertEqual(post["Original"],text)

    def test_html_inline_title_and_bold(self):
        page=('<h1 id="activity-name">标题</h1><a id="js_name">最高人民法院</a>'
              '<div id="js_content"><section role="heading" aria-level="3">典型意义</section>'
              '<p><span>2025</span>\n  <span>年</span><span style="font-weight: 700 !important; color:red" '
              'onclick="alert(1)"><b>7月1日</b></span>，<span style="display: none">广告</span>开庭。<br>第二行</p></div>')
        parsed=parse_page(page.encode(),URL)
        self.assertEqual(parsed["Original"],"典型意义\n2025年7月1日，开庭。\n第二行")
        self.assertIn("<h3>典型意义</h3>",parsed["Structure"])
        self.assertIn("2025年<strong>7月1日</strong>，开庭。",parsed["Structure"])
        self.assertNotIn("onclick",parsed["Structure"])
        self.assertNotIn("广告",parsed["Structure"])

    def test_retry_keeps_only_saved_layout(self):
        with closing(c.connect(":memory:")) as db:
            batch=Batch(db,"https://example.test","mock",date(2026,12,24))
            post=with_layout(SAMPLE,"",RUNS)
            post["Original"]+="\n"+BODY*4+"裁判结果：判决驳回诉讼请求。"
            post["Structure"]+="<p>"+post["Original"].splitlines()[-1]+"</p>"
            key=(c.ACCOUNT,post["Published"][:10],TITLE)
            with patch.object(c,"upload",side_effect=["HTTP 503","inserted"]) as upload:
                with patch("curated_batch.time.time",return_value=500):
                    self.assertEqual(batch.send(post,key),PENDING)
                with patch("curated_batch.time.time",return_value=800):
                    batch.retry_pending()
                self.assertEqual(upload.call_count,2)
                self.assertEqual(upload.call_args.args[-1],post)


if __name__=="__main__":
    unittest.main()
