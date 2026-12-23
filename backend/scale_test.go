package main

import (
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// 可重复的性能对照。仅使用指定的空测试库；不会启动任何采集任务。
func TestLibraryScale(t *testing.T) {
	dsn := os.Getenv("SCALE_TEST_DSN")
	if dsn == "" {
		t.Skip("仅在专用空测试库运行")
	}
	if !strings.Contains(dsn, "/law_jobs_test_") {
		t.Fatal("仅限专用测试库")
	}
	initDB(dsn)
	defer db.Close()
	if len(rows(db, "SELECT id FROM articles LIMIT 1")) != 0 {
		t.Fatal("测试库非空")
	}
	if !useBigrams {
		t.Fatal("需开启二元 ngram")
	}
	db.SetMaxOpenConns(6)
	exec(db, "CREATE TABLE digits(d int primary key)")
	exec(db, "INSERT INTO digits VALUES(0),(1),(2),(3),(4),(5),(6),(7),(8),(9)")
	exec(db, `INSERT INTO articles(id,title,source_id,status,fetched,published)
 SELECT n,CONCAT('案例合集',n),2,'已入库',DATE_SUB(NOW(),INTERVAL n MINUTE),'2026-01-01'
 FROM (SELECT 1+a.d+10*b.d+100*c.d AS n FROM digits a,digits b,digits c)z`)
	exec(db, `INSERT INTO cases(id,title,court,cause)
 SELECT n,CONCAT('损害赔偿案件',n),'上海市第一中级人民法院','合同纠纷'
 FROM (SELECT 1+a.d+10*b.d+100*c.d+1000*e.d AS n FROM digits a,digits b,digits c,digits e)z`)
	for k := 0; k < 10; k++ {
		transaction(func(tx *sql.Tx) {
			exec(tx, `INSERT INTO reading_index(article_id,case_id,fingerprint,body)
 SELECT CEIL(id/10),id,SHA2(id,256),CONCAT(REPEAT('经审理查明，当事人签订合同后，双方依照相关规定履行义务。法院结合案情认定如下。',18),
 IF(MOD(id,500)=0,'倒卖文物案',''),IF(MOD(id,20)=0,'预付消费',''),id)
 FROM cases WHERE id>? AND id<=?`, 1000*k, 1000*(k+1))
			exec(tx, `INSERT INTO reading_search(article_id,case_id,seq_no,content)
 SELECT i.article_id,i.case_id,MOD(i.case_id-1,10),CONCAT_WS(' ',a.title,c.title,c.court,c.cause,i.body)
 FROM reading_index i JOIN articles a ON i.article_id=a.id JOIN cases c ON c.id=i.case_id WHERE i.article_id>? AND i.article_id<=?`, 100*k, 100*(k+1))
		})
	}
	defer func() { useBigrams = true }()
	expected := map[string]int{"": 10000, "倒卖文物": 20, "预付消费": 500, "没有该词": 0, "损害赔偿": 10000}
	for _, q := range []string{"", "倒卖文物", "预付消费", "没有该词", "损害赔偿"} {
		for _, index := range []bool{false, true} {
			if !index && q == "" {
				continue
			}
			useBigrams = index
			var elapsed []time.Duration
			for page := 0; page < 5; page++ {
				start := time.Now()
				found := findPage(Filter{Query: q, Page: page})
				if found.Total != expected[q] {
					t.Fatalf("q=%s indexed=%v got %d", q, index, found.Total)
				}
				elapsed = append(elapsed, time.Since(start))
			}
			sort.Slice(elapsed, func(i, j int) bool { return elapsed[i] < elapsed[j] })
			t.Logf("query=%q indexed=%t n=%d median=%v max=%v", q, index, expected[q], elapsed[2], elapsed[4])
		}
	}
	var wg sync.WaitGroup
	times := make(chan time.Duration, 40)
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for k := range 10 {
				start := time.Now()
				q := []string{"倒卖文物", "预付消费", "没有该词", ""}[k%4]
				if findPage(Filter{Query: q, Page: k}).Total != expected[q] {
					t.Error(fmt.Sprintf("concurrent %q", q))
				}
				times <- time.Since(start)
			}
		}()
	}
	wg.Wait()
	close(times)
	var tms []time.Duration
	for v := range times {
		tms = append(tms, v)
	}
	sort.Slice(tms, func(i, j int) bool { return tms[i] < tms[j] })
	t.Logf("workers=4 requests=40 p50=%v p95=%v", tms[19], tms[37])
}
