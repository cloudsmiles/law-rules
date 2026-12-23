package main

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestJobLifecycle(t *testing.T) {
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
	var urls []string
	for i := 0; i < 22; i++ {
		urls = append(urls, fmt.Sprintf("https://mp.weixin.qq.com/s/item%d", i))
	}
	dispatch("enqueue", Request{URLs: strings.Join(urls, "\n")})
	exec(db, "UPDATE jobs SET state='待处理' WHERE article_id=1")
	exec(db, "UPDATE jobs SET state='采集中' WHERE article_id=2")
	exec(db, "UPDATE batches SET paused=1")
	page := func(state string, source, offset int) map[string]any {
		return dispatch("jobs", Request{State: state, SourceID: source, Page: offset, WithCounts: true}).(map[string]any)
	}
	c := page("已暂停", 1, 0)["Counts"].(map[string]int)
	if c[""] != 22 || c["已暂停"] != 20 || c["待处理"] != 1 || c["采集中"] != 1 {
		t.Fatal(c)
	}
	if len(page("待处理", 2, 0)["Items"].([]map[string]string)) != 0 {
		t.Fatal("来源混入")
	}
	dispatch("retry", Request{ID: 1})
	if len(page("待采集", 1, 1)["Items"].([]map[string]string)) != 1 {
		t.Fatal("筛选应先于分页")
	}
	exec(db, "INSERT INTO captures(article_id,result) VALUES(1,'失败')")
	dispatch("deleteJob", Request{ID: 1})
	if page("待采集", 1, 1)["Page"] != 0 || len(rows(db, "SELECT id FROM captures")) != 0 {
		t.Fatal("删除没有同步更新")
	}
	transaction(func(tx *sql.Tx) {
		if enqueue(tx, "自动发现", urls) != 0 {
			panic("删除后自动回流")
		}
	})
	if dispatch("enqueue", Request{URLs: urls[0]}) != 1 {
		t.Fatal("无法手动重加")
	}
	for _, state := range []string{"采集中", "已完成", "人工完成"} {
		exec(db, "UPDATE jobs SET state=? WHERE article_id=2", state)
		func() {
			defer func() {
				if _, ok := recover().(problem); !ok {
					t.Fatal("未拦截删除", state)
				}
			}()
			dispatch("deleteJob", Request{ID: 2})
		}()
	}
	exec(db, "UPDATE jobs SET state='待处理' WHERE article_id=23")
	dispatch("deleteJob", Request{ID: 23})
	if len(rows(db, "SELECT id FROM batches")) != 1 {
		t.Fatal("空批次未清理")
	}

	calls := 0
	check := func() (string, error) { calls++; return "检查 10 条", nil }
	checkReprints(check)
	checkReprints(check)
	if calls != 1 {
		t.Fatal("检查尚未到期却重复运行")
	}
	a := Article{Title: "【转载】示例", URL: "https://xinwen.bjd.com.cn/content/s123abc.html", Author: "最高人民法院微信公众号（北京日报客户端转载）", Cleaned: "正文"}
	id := dispatch("saveReprint", Request{Article: a}).(int)
	if page("已完成", 3, 0)["Counts"].(map[string]int)["已完成"] != 1 || detail(id).URL != a.URL {
		t.Fatal("转载来源或状态错误")
	}
	dispatch("disable", Request{ID: 3})
	exec(db, "UPDATE discovery SET due=NULL WHERE source_id=3")
	checkReprints(check)
	if calls != 1 {
		t.Fatal("暂停后仍采集")
	}
	t.Run("从入库的汇编中按审级案号定位", testDocketLookup)
}
