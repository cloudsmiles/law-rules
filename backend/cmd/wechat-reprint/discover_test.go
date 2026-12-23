package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type mockTransport func(*http.Request) (*http.Response, error)

func (m mockTransport) RoundTrip(r *http.Request) (*http.Response, error) { return m(r) }

const testRoll = `<li><div class="s-list--title"><a href="//news.bjd.com.cn/2026/01/27/123.shtml">测试</a></div><div class="s-list--source">最高人民法院微信公众号</div></li>`
const testByline = `<div class="article-title">测试</div><div class="article-meta"><div class="source"><a href="https://xinwen.bjd.com.cn/content/s123.html">最高人民法院微信公众号</a></div></div>`

func TestRollValidation(t *testing.T) {
	n, links, e := headlines([]byte(testRoll + testRoll + strings.ReplaceAll(testRoll, account, "其他公众号")))
	if e != nil || n != 3 || len(links) != 1 {
		t.Fatal(n, links, e)
	}
	for _, bad := range []string{strings.ReplaceAll(testByline, account, "其他公众号"), strings.ReplaceAll(testByline, "测试", "另一篇"), strings.ReplaceAll(testByline, "xinwen.bjd.com.cn", "example.com")} {
		if _, e := resolve(links[0], []byte(bad)); e == nil {
			t.Fatal("不应接受错误的来源或标题")
		}
	}
	if _, _, e := headlines([]byte("<html>访问验证</html>")); e == nil {
		t.Fatal("未识别到列表时不应报告零命中")
	}
}

func TestRollAutomation(t *testing.T) {
	t.Setenv("ADMIN_PASSWORD", "local-test")
	t.Setenv("REPRINT_API_PORT", "8080")
	previous := client.Transport
	defer func() { client.Transport = previous }()
	saved := ""
	calls := 0
	client.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		local := r.URL.Host == "127.0.0.1:8080"
		if local != (r.Header.Get("Authorization") != "") {
			t.Fatal("认证头范围错误")
		}
		var data string
		switch r.URL.String() {
		case rollURL:
			data = testRoll
		case "https://news.bjd.com.cn/2026/01/27/123.shtml":
			data = testByline
		case "https://xinwen.bjd.com.cn/content/s123.html":
			data = `<div class="title">测试</div><div class="infomation"><span>最高人民法院微信公众号</span><p><span>2026-01-27 11:22</span></p></div><div class="storyContent"><p>` + strings.Repeat("示例正文", 30) + `</p></div>`
		case "http://127.0.0.1:8080/api/search":
			data = "[]"
			if saved != "" {
				data = `[{"article":"【转载】测试","url":"https://xinwen.bjd.com.cn/content/s123.html"}]`
			}
		case "http://127.0.0.1:8080/api/extract", "http://127.0.0.1:8080/api/saveReprint":
			var input struct{ Article article }
			if e := json.NewDecoder(r.Body).Decode(&input); e != nil {
				t.Fatal(e)
			}
			if input.Article.URL != "https://xinwen.bjd.com.cn/content/s123.html" || input.Article.Title != "【转载】测试" {
				t.Fatal("缺少可追溯的转载来源")
			}
			input.Article.Cleaned = input.Article.Original
			raw, _ := json.Marshal(input.Article)
			data = string(raw)
			if r.URL.Path == "/api/saveReprint" {
				saved = data
				data = "9"
			}
		case "http://127.0.0.1:8080/api/detail":
			data = saved
		default:
			t.Fatalf("意外请求 %v", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data)), Request: r}, nil
	})
	result, e := checkRoll(false, 0)
	if e != nil || result.Matched != 1 || result.Added != 0 || saved != "" {
		t.Fatal(result, e)
	}
	result, e = checkRoll(true, 0)
	if e != nil || result.Matched != 1 || result.Added != 1 || saved == "" {
		t.Fatal(result, e)
	}
	calls = 0
	result, e = checkRoll(true, 0)
	if e != nil || result.Skipped != 1 || result.Added != 0 || calls != 2 {
		t.Fatal(result, e, calls)
	}
}
