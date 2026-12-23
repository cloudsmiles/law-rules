package main

import (
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

const sample = `<meta property="og:title" content="典型案例"><strong id="js_name">最高人民法院</strong><script>var ct="1700000000";</script>
<div id="js_content"><p>扫码关注</p><div>案例一：合同纠纷</div><p>案号：（2024）粤01民终123号</p>
<p>审理法院：某中级人民法院</p><p>基本案情：通过微信发送广告</p><p>争议焦点：合同是否有效</p>
<p>裁判要旨：测试内容</p><p>法律依据：《民法典》第十条</p><p>案例二：侵权纠纷</p><img data-src="test"></div>`
const link = "https://mp.weixin.qq.com/s/test"

func TestParse(t *testing.T) {
	a, msg := parse(sample, link)
	if msg != "" || len(a.Cases) != 2 || a.Published == "" || len(a.Images) != 1 || a.Cases[0].Focus != "合同是否有效" || len(a.Cases[0].Laws) != 1 || strings.Contains(a.Cleaned, "扫码关注") || !strings.Contains(a.Cleaned, "微信发送广告") {
		t.Fatalf("%+v %s", a, msg)
	}
	for _, s := range []string{"访问验证", "环境异常"} {
		if _, m := parse(s, link); m != "访问验证" {
			t.Fatal(m)
		}
	}
	if _, m := parse(strings.ReplaceAll(sample, account, "其他"), link); m != "来源待核实" {
		t.Fatal(m)
	}
	for _, s := range []string{"http://mp.weixin.qq.com/s/a", "https://mp.weixin.qq.com@example.com/s/a", "https://other/s/a"} {
		if valid(s) {
			t.Fatal(s)
		}
	}
}
func TestAuth(t *testing.T) {
	w := httptest.NewRecorder()
	handler("test")(w, httptest.NewRequest("POST", "/api/search", nil))
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
}

// 只在空的专用测试库运行。
func TestIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DSN")
	if dsn == "" {
		t.Skip("需独立测试库")
	}
	if !strings.HasSuffix(dsn, "/law_test") {
		t.Fatal("需 law_test 库")
	}
	initDB(dsn)
	defer db.Close()
	if len(rows(db, "SELECT id FROM articles LIMIT 1")) > 0 {
		t.Fatal("需空库")
	}
	count := dispatch("enqueue", Request{URLs: link + "\n" + link + "\n" + link + "2"})
	if count != 2 {
		t.Fatal(count)
	}
	jobs := rows(db, "SELECT * FROM jobs")
	if len(jobs) != 2 {
		t.Fatal(jobs)
	}
	exec(db, "UPDATE jobs SET state='采集中'")
	a, _ := parse(sample, link)
	finish(1, a, sample, link, "")
	finish(2, Article{}, "访问验证", link, "访问验证")
	if rows(db, "SELECT enabled FROM sources")[0]["enabled"] != "0" {
		t.Fatal("未暂停")
	}
	for _, q := range []string{"民终12", "合同", "测试内容", "第十条", "粤", ""} {
		res := search(Filter{Query: q, Record: true}).([]map[string]string)
		if len(res) == 0 {
			t.Fatal(q)
		}
	}
	b := detail(1)
	if len(b.Cases) != 2 || len(b.Cases[0].Laws) != 1 {
		t.Fatal(b)
	}
	b.Cases[0].Verified = true
	b.Reviewed = true
	b.Cleaned = "修订"
	dispatch("save", Request{Article: b})
	c := detail(2)
	c.Title = "补录"
	c.Cleaned = "补录正文"
	c.Cases = a.Cases[:1]
	dispatch("save", Request{Article: c})
	if detail(1).Original != a.Original || !detail(2).Cases[0].Verified || len(rows(db, "SELECT * FROM cases")) != 2 {
		t.Fatal("关联或修订错误")
	}
	transaction(func(tx *sql.Tx) { enqueue(tx, "批量", []string{link + "3"}) })
	dispatch("overview", Request{})
	dispatch("jobs", Request{})
	old := client.Transport
	defer func() { client.Transport = old }()
	calls := 0
	client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{Request: r, StatusCode: 200, Body: io.NopCloser(strings.NewReader(sample))}, nil
	})
	collect()
	if calls != 0 {
		t.Fatal("来源暂停无效")
	}
	dispatch("enable", Request{})
	dispatch("pause", Request{ID: 2})
	collect()
	if calls != 0 {
		t.Fatal("批次暂停无效")
	}
	dispatch("resume", Request{ID: 2})
	collect()
	if calls != 1 || detail(3).Title != "典型案例" {
		t.Fatal("采集失败")
	}
	path := t.TempDir() + "/feed.txt"
	check(os.WriteFile(path, []byte("2000-01-01 "+link+"4\n"+link+"5"), 0600))
	t.Setenv("FEED_FILE", path)
	discover()
	discover()
	collect()
	if calls != 1 || len(rows(db, "SELECT * FROM jobs")) != 4 {
		t.Fatal("定时发现、去重或限频失败")
	}
	dispatch("save", Request{Article: Article{Title: "单篇文章", Cleaned: "案例以外的独立资料"}})
	if len(search(Filter{Query: "独立资料"}).([]map[string]string)) != 1 {
		t.Fatal("无案例文章检索失败")
	}
	htmlFile := path + ".html"
	check(os.WriteFile(htmlFile, []byte("<!-- saved from url=(0032)"+link+"5 -->"+sample), 0600))
	oldTime := time.Now().Add(-time.Minute)
	check(os.Chtimes(htmlFile, oldTime, oldTime))
	importSavedPages()
	importSavedPages()
	if len(rows(db, "SELECT id FROM articles WHERE status='已入库' AND url=?", link+"5")) != 1 {
		t.Fatal("网页补录失败")
	}
	exec(db, "UPDATE sources SET enabled=0,failure='访问验证' WHERE id=1")
	oldHTTP := publicClient.Transport
	defer func() { publicClient.Transport = oldHTTP }()
	t.Setenv("WECHAT_FEED_URL", "https://example.org/rss")
	publicClient.Transport = transport(func(r *http.Request) (*http.Response, error) {
		raw := `<rss><channel><item><link>https://mp.weixin.qq.com/s/fresh</link></item></channel></rss>`
		if r.URL.Host == "www.court.gov.cn" {
			raw = `<li><a href="/zixun/xiangqing/123.html">案例</a><i class="date">` + time.Now().Format("2006-01-02") + `</i></li>`
		}
		return &http.Response{Request: r, StatusCode: 200, Body: io.NopCloser(strings.NewReader(raw))}, nil
	})
	scanSource(1)
	scanSource(2)
	scanSource(1)
	if len(rows(db, "SELECT id FROM articles WHERE url LIKE '%/fresh' OR source_id=2")) != 2 {
		t.Fatal("独立查新失败")
	}
	dispatch("overview", Request{})
	dispatch("jobs", Request{})
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
