package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	process "os/exec"
	"strings"
	"testing"
)

func TestWechatIngestGuard(t *testing.T) {
	token := strings.Repeat("k", 48)
	for _, tc := range []struct {
		secret, auth, body string
		status             int
	}{
		{"", token, "{}", 404},
		{token, "bad", "{}", 401},
		{token, token, `{"Account":"其他","URL":"https://mp.weixin.qq.com/s/example","Title":"example","Original":"` + strings.Repeat("a", 50) + `"}`, 400},
		{token, token, `{"Account":"最高人民法院","URL":"https://www.court.gov.cn/s/example","Title":"example","Original":"` + strings.Repeat("a", 50) + `"}`, 400},
		{token, token, `{"Account":"最高人民法院","URL":"https://mp.weixin.qq.com/s/example","Title":"example","Original":"` + strings.Repeat("a", 50) + `","Cookie":"test"}`, 400},
	} {
		r := httptest.NewRequest("POST", "/api/collector/wechat", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+tc.auth)
		w := httptest.NewRecorder()
		wechatIngest(tc.secret)(w, r)
		if w.Code != tc.status {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if publicArticleURL("https://mp.weixin.qq.com/s?__biz=abc&idx=1&mid=23&sn=ef&key=private") != "https://mp.weixin.qq.com/s?__biz=abc&idx=1&mid=23&sn=ef" {
		t.Fatal("query")
	}
}

func TestWechatUploadDB(t *testing.T) {
	dsn := os.Getenv("JOB_TEST_DSN")
	if dsn == "" {
		t.Skip("需要专用空库")
	}
	if !strings.Contains(dsn, "/law_jobs_test_") {
		t.Fatal("仅限专用测试库")
	}
	initDB(dsn)
	defer db.Close()
	if len(rows(db, "SELECT id FROM articles LIMIT 1")) != 0 {
		t.Fatal("需要空库")
	}
	t.Setenv("WECHAT_RECEIVE_ONLY", "1")
	token := strings.Repeat("k", 48)
	server := httptest.NewServer(wechatIngest(token))
	defer server.Close()
	p := wechatPost{Account: account, Title: "测试原文", URL: "https://mp.weixin.qq.com/s/example?key=private", Original: strings.Repeat("仅用于测试的合成正文。", 6), Published: "2025-02-03 04:05:06"}
	post := func(want string) {
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest("POST", server.URL+"/api/collector/wechat", strings.NewReader(string(raw)))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		res, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var v map[string]string
		if err := json.NewDecoder(res.Body).Decode(&v); err != nil || v["result"] != want {
			t.Fatal(res.StatusCode, err, v)
		}
	}
	post("inserted")
	p.Title = "不应覆盖"
	p.URL = "https://mp.weixin.qq.com/s/example"
	post("duplicate")
	got := rows(db, "SELECT url,title,source_id,state,reason FROM articles JOIN jobs ON articles.id=jobs.article_id")
	if len(got) != 1 || got[0]["title"] != "测试原文" || got[0]["source_id"] != "1" || got[0]["state"] != "已完成" || got[0]["url"] != p.URL {
		t.Fatal(got)
	}
	p.URL = "https://mp.weixin.qq.com/s/ignored"
	exec(db, "INSERT INTO dismissed_links(url_hash) VALUES(?)", hash(p.URL))
	post("dismissed")
	if len(rows(db, "SELECT id FROM articles")) != 1 {
		t.Fatal("已删除任务被恢复")
	}
	if py := os.Getenv("PYTHON_FOR_TEST"); py != "" {
		cmd := process.Command(py, "-X", "utf8", "-c", `import sys,collector as c
from article import parse_page
c.LOCAL=sys.argv[1]
db=c.connect(":memory:")
page='<h1 id="activity-name">客户端测试</h1><a id="js_name">最高人民法院</a><div id="js_content">'+("测试文本，仅供程序验证。"*6)+'</div>'
p=parse_page(page.encode(),"https://mp.weixin.qq.com/s/python?private=foo")
c.save(db,p)
c.flush(db,c.LOCAL,"k"*48,delay=0)
assert db.execute("select state from receipts").fetchone()[0]=="inserted"
assert c.upload(c.LOCAL,"k"*48,p)=="duplicate"
assert c.upload(c.LOCAL,"wrong",p)=="HTTP 401"`, server.URL)
		cmd.Dir = "../windows-collector"
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(err, string(out))
		}
		t.Log("Python -> Go -> MySQL", string(out))
		if len(rows(db, "SELECT id FROM articles WHERE title='客户端测试' AND url='https://mp.weixin.qq.com/s/python'")) != 1 {
			t.Fatal("客户端上送失败")
		}
	}
}
