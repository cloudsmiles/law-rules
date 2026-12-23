package main

import (
	"database/sql"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestAccessAndAccountStatus(t *testing.T) {
	t.Setenv("LAW_PUBLIC_ACCESS", "1")
	r := httptest.NewRequest("GET", "/api/auth", nil)
	w := httptest.NewRecorder()
	handler("private")(w, r)
	if w.Code != 204 {
		t.Fatal(w.Code)
	}
	token := strings.Repeat("t", 40)
	for _, ok := range []bool{true, false} {
		w = httptest.NewRecorder()
		r = httptest.NewRequest("POST", "/api/collector/wechat/status", strings.NewReader(`{"Account":"人民法院报","Ready":2,"Pending":1,"Paused":false}`))
		r.Header.Set("Content-Type", "application/json")
		if ok {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		wechatIngest(token)(w, r)
		if ok && w.Code != 200 || !ok && w.Code != 401 {
			t.Fatal(w.Code)
		}
	}
}
func TestIndexCourt(t *testing.T) {
	for _, s := range []string{"本案是人民法院", "彰显了人民法院", "季某向人民法院"} {
		if inferredCourt(s) != "" {
			t.Fatal(s)
		}
	}
	if got := inferredCourt("程序向湖南省长沙市中级人民法院申请破产"); got != "湖南省长沙市中级人民法院" {
		t.Fatal(got)
	}
}

func TestLibraryDB(t *testing.T) {
	dsn := os.Getenv("JOB_TEST_DSN")
	if dsn == "" {
		t.Skip("专用测试库")
	}
	if !strings.Contains(dsn, "/law_jobs_test_") {
		t.Fatal("仅限独立库")
	}
	initDB(dsn)
	defer db.Close()
	if len(accountOverview()) != 8 {
		t.Fatal("账号缺失")
	}
	sample := strings.Repeat("这是一段只用于测试的案情。", 8)
	body := "案例一：甲案\n【基本案情】\n" + sample + "\n【典型意义】\n某机电设备公司适用《民法典》第一条。\n案例二：乙案\n【基本案情】\n另一案" + sample
	p := wechatPost{Title: "测试两案", URL: "https://mp.weixin.qq.com/s/test_news", Published: "2026-05-15 00:00:00", Account: "人民法院报", Original: body}
	if receiveWechat(p.article()) != "inserted" {
		t.Fatal("写入失败")
	}
	if v := findPage(Filter{Account: p.Account}); v.Total != 2 || v.Items[0]["account"] != p.Account {
		t.Fatal(v)
	}
	if v := findPage(Filter{Account: "山东高法"}); v.Total != 0 {
		t.Fatal(v)
	}
	for _, q := range []string{"某机电设备公司", "甲案", "《中华人民共和国民法典》第一条", "《民法典》第1条"} {
		v := findPage(Filter{Query: q})
		if v.Total != 1 || v.Items[0]["title"] != "案例一：甲案" {
			t.Fatal(q, v)
		}
	}
	transaction(func(tx *sql.Tx) {
		a := p.article()
		a.Title = "另一来源的合辑标题"
		a.Published = "2026-08-12"
		a.URL = "https://www.court.gov.cn/zixun/xiangqing/123.html"
		a.ID = insert(tx, "INSERT INTO articles(source_id,url,url_hash) VALUES(2,?,?)", a.URL, hash(a.URL))
		save(tx, &a, false)
	})
	for _, q := range []string{"", "测试两案", "另一来源的合辑标题", "一段只用于测试"} {
		v := findPage(Filter{Query: q})
		if v.Total != 2 || v.Items[0]["alternate"] == "" || v.Items[0]["copies"] != "2" {
			t.Fatal(v)
		}
		if q == "" && v.Items[0]["source_id"] != "2" || q == "测试两案" && v.Items[0]["article"] != q {
			t.Fatal("首页优先官网，标题检索保留匹配的来源", q, v)
		}
	}
	if v := citationCoverage(); v.Total != 1 || len(v.Gaps) != 1 || v.Gaps[0].Reason != "等待下载" || v.Gaps[0].Count != 2 {
		t.Fatal("缺失条文按法规和条号聚合", v)
	}
	exec(db, "DELETE FROM reading_index")
	indexMissing()
	if findPage(Filter{Query: "甲案"}).Total != 1 {
		t.Fatal("重建索引")
	}
	sea := Article{Title: "海上救助", Original: "《中华人民共和国海商法》第一百七十二条第二项规定的财产，同时援引《中华人民共和国海商法》第一百八十一条。"}
	extract(&sea)
	transaction(func(tx *sql.Tx) { save(tx, &sea, false) })
	for q, want := range map[string]int{"《中华人民共和国海商法（1992年通过）》第172条": 1, "《中华人民共和国海商法》第172条": 0, "《中华人民共和国海商法》第181条": 1} {
		if got := findPage(Filter{Query: q, StrictEdition: true}).Total; got != want {
			t.Fatal("反查时不能混用版本", q, got)
		}
	}
	if got := findPage(Filter{Query: "《中华人民共和国海商法》第172条"}).Total; got != 1 {
		t.Fatal("按原文检索仍应命中", got)
	}
	if len(visibleDetail(sea.ID).LawNames) != 1 {
		t.Fatal("缺少按条号指定的历史版本")
	}
}
