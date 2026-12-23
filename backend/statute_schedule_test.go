package main

import (
	"database/sql"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestStatuteSchedule(t *testing.T) {
	dsn := os.Getenv("TEST_DSN")
	if dsn == "" {
		t.Skip("可选，使用专用 MySQL 测试库")
	}
	if !strings.HasSuffix(dsn, "/law_test") {
		t.Fatal("需 law_test 库")
	}
	oldDB, oldTransport, oldPublications := db, publicClient.Transport, publications
	defer func() { db, publicClient.Transport, publications = oldDB, oldTransport, oldPublications }()
	var e error
	db, e = sql.Open("mysql", dsn)
	if e != nil {
		t.Fatal(e)
	}
	db.SetMaxOpenConns(1)
	defer db.Close()
	for _, name := range []string{"statute_cache", "statute_checks"} {
		for _, stmt := range strings.Split(schema, ";") {
			if strings.HasPrefix(strings.TrimSpace(stmt), "CREATE TABLE IF NOT EXISTS "+name+" ") {
				exec(db, strings.Replace(stmt, "CREATE TABLE IF NOT EXISTS", "CREATE TEMPORARY TABLE", 1))
			}
		}
		if len(rows(db, "SELECT * FROM "+name)) != 0 {
			t.Fatal("isolation")
		}
	}
	src := publication{Name: "测试", URL: "https://example.org/sample", Edition: "测试版本", Total: 1, anchor: "测试版本", last: "第一条", tail: 1}
	publications = []publication{src}
	calls := 0
	publicClient.Transport = transport(func(r *http.Request) (*http.Response, error) {
		calls++
		status := 200
		body := "<p>测试版本</p><p>第一条 本地条文</p>"
		if calls == 2 {
			status = 503
		}
		if calls == 3 {
			body = "<p>测试版本</p><p>第一条 修改正文</p>"
		}
		return &http.Response{Request: r, StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	for i, days := range []string{"7", "1", "7"} {
		if i > 0 {
			exec(db, "UPDATE statute_checks SET due=NOW() WHERE cache_key=?", src.key())
		}
		syncStatutes()
		syncStatutes()
		r := rows(db, "SELECT DATEDIFF(due,checked) days,issue FROM statute_checks WHERE cache_key=?", src.key())[0]
		if calls != i+1 || r["days"] != days || (i > 0) != (r["issue"] != "") || statute("测试").Clauses[0].Body != "本地条文" {
			t.Fatal(r)
		}
	}
}
