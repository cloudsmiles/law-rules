package main

import (
	"strings"
	"testing"
)

func TestReprint(t *testing.T) {
	const src = "https://xinwen.bjd.com.cn/content/s123.html"
	const wx = "https://mp.weixin.qq.com/s/test"
	const title = "典型案例"
	page := `<div class="title">典型案例</div><div class="infomation"><span>最高人民法院微信公众号</span><p><span>2026-01-02 09:30</span></p></div><div class="storyContent"><p>案例一</p><script>隐藏字段</script><p>` + strings.Repeat("正文", 50) + `</p></div><p>页脚</p>`
	a, err := parse(strings.NewReader(page), title, src, wx)
	if err != nil || a.Title != "【转载】典型案例" || a.URL != wx || a.Published != "2026-01-02 09:30" ||
		!strings.Contains(a.Author, "转载") || a.Original != "案例一\n"+strings.Repeat("正文", 50) {
		t.Fatalf("转载识别或正文边界失败 %+v %v", a, err)
	}
	for _, bad := range []struct{ html, title, src, wx string }{
		{page, "未核对的其他文章", src, wx},
		{page, title, src, "https://mp.weixin.qq.com.evil.test/s/test"},
		{page, title, "https://example.com/content/s123.html", wx},
		{strings.Replace(page, "最高人民法院微信公众号", "其他公众号", 1), title, src, wx},
		{strings.Replace(page, strings.Repeat("正文", 50), "摘要", 1), title, src, wx},
	} {
		if _, err := parse(strings.NewReader(bad.html), bad.title, bad.src, bad.wx); err == nil {
			t.Fatalf("应拒绝不匹配或不完整的文章")
		}
	}
}
