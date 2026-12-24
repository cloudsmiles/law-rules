import unittest

from article import parse_page

URL = "https://mp.weixin.qq.com/s/test-public"
HTML = """<html><head><title>测试</title></head>
<body><h1 id="activity-name">司法 &amp; 案例</h1>
<a id="js_name">最高人民法院</a>
<span id="publish_time">2026-12-24 11:22</span>
<div id="js_content"><p>甲<span>乙</span>。</p><div>内层<br>下一行</div>
<script>不可见</script><style>隐藏</style><p>扫码关注</p>结尾。</div>
<div>正文外的文本</div></body></html>"""


class ArticleTest(unittest.TestCase):
    def test_structure(self):
        page = HTML.replace('甲<span>乙</span>。', '<h2><span>标题</span></h2><b>重点</b>内容')
        item = parse_page(page.encode(), URL)
        self.assertIn('标题\n重点内容', item['Original'])
        self.assertIn('<h2>标题</h2><b>重点</b>内容', item.get('Structure', ''))

    def test_plain(self):
        item = parse_page(HTML.encode(), URL+"#rd")
        self.assertEqual(item, {"Account": "最高人民法院", "URL": URL,
                                "Title": "司法 & 案例", "Published": "2026-12-24 11:22:00",
                                "Original": "甲乙。\n内层\n下一行\n扫码关注\n结尾。"})

    def test_script(self):
        data = """<meta property="og:title" content="标题"><script>
        var nickname = "最高人民法院";
        var ct = "1700000000";</script><div id="js_content">正文</div>"""
        long = "https://mp.weixin.qq.com/s?__biz=abc&mid=42&idx=1&sn=xyz"
        item = parse_page(data.encode(), long)
        self.assertEqual(item["Published"], "2023-11-15 06:13:20")
        self.assertEqual(item["URL"], long)
        self.assertEqual(parse_page(data.replace("1700000000", "").encode(), URL)["Published"], "")

    def test_wrong_account(self):
        for data in [HTML.replace("最高人民法院", "最高人民法院新闻局"),
                     HTML.replace("js_name", "author"),
                     HTML + '<script>var nickname="其他";</script>',
                     HTML + '<div id="js_content">第二正文</div>']:
            with self.assertRaises(RuntimeError):
                parse_page(data.encode(), URL)

    def test_blocked(self):
        for data in ["请先登录", "<title>环境异常</title>", "访问验证", "wappoc_appmsgcaptcha",
                     HTML.replace("<title>测试", "<title>安全验证")]:
            with self.assertRaisesRegex(RuntimeError, "验证"):
                parse_page(data.encode(), URL)

    def test_wrong_link(self):
        for url in ["http://mp.weixin.qq.com/s/example", "https://evil.invalid/s/example",
                    "https://mp.weixin.qq.com.evil.invalid/s/test-public",
                    "https://mp.weixin.qq.com/s?mid=121", "https://mp.weixin.qq.com/login"]:
            with self.assertRaises(RuntimeError):
                parse_page(HTML.encode(), url)


if __name__ == "__main__":
    unittest.main()
