import unittest

from parser import Article, clean_text, parse_article


class ParserTest(unittest.TestCase):
    def test_parse_article_metadata_and_content(self):
        html = """
        <html>
          <head><title>标题 - 公众号</title></head>
          <body>
            <script>var msg_title = '最高人民法院：典型案例';</script>
            <script>var nickname = '最高人民法院';</script>
            <script>var ct = '1760000000';</script>
            <div id="js_content">
              <p>这是案例正文。</p>
              <p>裁判要旨：依法审理。</p>
              <p>扫码关注公众号，获取更多课程。</p>
            </div>
          </body>
        </html>
        """

        article = parse_article(html)

        self.assertEqual(article.title, "最高人民法院：典型案例")
        self.assertEqual(article.author, "最高人民法院")
        self.assertEqual(article.publish_timestamp, 1760000000)
        self.assertEqual(article.content, "这是案例正文。\n裁判要旨：依法审理。")

    def test_captcha_page_is_not_treated_as_article(self):
        html = """
        <html><body>
          <form action="/mp/wappoc_appmsgcaptcha">
            <p>访问验证</p>
          </form>
        </body></html>
        """

        article = parse_article(html)

        self.assertTrue(article.captcha_required)
        self.assertEqual(article.title, "")

    def test_parse_meta_title_when_runtime_variables_are_missing(self):
        html = """
        <html>
          <head>
            <meta property="og:title" content="公开文章标题" />
            <meta name="author" content="最高人民法院" />
          </head>
          <body><div id="js_content"><p>正文</p></div></body>
        </html>
        """

        article = parse_article(html)

        self.assertEqual(article.title, "公开文章标题")
        self.assertEqual(article.author, "最高人民法院")

    def test_clean_text_removes_common_promotion_lines(self):
        raw = "案例正文\n扫码关注公众号\n添加微信领取资料\n法院认为"

        self.assertEqual(clean_text(raw), "案例正文\n法院认为")


if __name__ == "__main__":
    unittest.main()
