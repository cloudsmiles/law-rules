package main

import (
	"bufio"
	"database/sql"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func enqueue(tx *sql.Tx, label string, urls []string) int {
	return enqueueSource(tx, 1, label, urls)
}
func enqueueManual(tx *sql.Tx, label string, urls []string) int {
	var wechat, court []string
	for _, raw := range urls {
		u := strings.TrimSpace(strings.SplitN(raw, "#", 2)[0])
		if u == "" {
			continue
		}
		switch {
		case valid(u):
			require(!receiveOnly(), "本机公众号只接收 Windows 上送，请在 Windows 端添加链接")
			wechat = append(wechat, u)
		case courtURL.MatchString(u):
			court = append(court, u)
		default:
			panic(problem("请填写微信文章或最高法官网案例链接"))
		}
		exec(tx, "DELETE FROM dismissed_links WHERE url_hash=?", hash(u))
	}
	return enqueueSource(tx, 1, label, wechat) + enqueueSource(tx, 2, label, court)
}
func enqueueSource(tx *sql.Tx, source int, label string, urls []string) int {
	batch, count := 0, 0
	for _, u := range urls {
		u = strings.TrimSpace(strings.SplitN(u, "#", 2)[0])
		if u == "" {
			continue
		}
		require(((source == 1 && valid(u)) || (source == 2 && courtURL.MatchString(u))) && len(u) <= 4096, "请每行填写一个 https://mp.weixin.qq.com/s 微信文章链接")
		if len(rows(tx, "SELECT id FROM articles WHERE url_hash=?", hash(u))) > 0 || len(rows(tx, "SELECT 1 FROM dismissed_links WHERE url_hash=?", hash(u))) > 0 {
			continue
		}
		if batch == 0 {
			batch = insert(tx, "INSERT INTO batches(label) VALUES(?)", label)
		}
		id := insert(tx, "INSERT INTO articles(source_id,url,url_hash) VALUES(?,?,?)", source, u, hash(u))
		exec(tx, "INSERT INTO jobs(article_id,batch_id) VALUES(?,?)", id, batch)
		count++
	}
	return count
}

// 每小时读取公开链接清单。可选日期用于限定滚动一年。
func discover() {
	path := os.Getenv("FEED_FILE")
	if path == "" {
		return
	}
	f, e := os.Open(path)
	if os.IsNotExist(e) {
		return
	}
	check(e)
	defer f.Close()
	scan := bufio.NewScanner(f)
	var urls []string
	now := time.Now()
	for scan.Scan() {
		parts := strings.Fields(scan.Text())
		if len(parts) == 0 {
			continue
		}
		if len(parts) == 2 {
			date, e := time.ParseInLocation("2006-01-02", parts[0], time.Local)
			if e != nil || date.Format("2006-01-02") < now.AddDate(-1, 0, 0).Format("2006-01-02") || date.After(now) {
				continue
			}
		}
		if u := parts[len(parts)-1]; valid(u) {
			urls = append(urls, u)
		}
	}
	check(scan.Err())
	transaction(func(tx *sql.Tx) { enqueue(tx, "定时发现", urls) })
}

var client = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if !wechat(req.URL.String()) || len(via) >= 4 {
		return http.ErrUseLastResponse
	}
	return nil
}}

func download(u string) (a Article, raw, final, reason string) {
	resp, e := client.Get(u)
	if e != nil {
		return a, "", u, "网络请求失败"
	}
	defer resp.Body.Close()
	final = resp.Request.URL.String()
	b, e := io.ReadAll(io.LimitReader(resp.Body, 8<<20+1))
	if e != nil || len(b) > 8<<20 {
		return a, "", final, "读取失败或页面过大"
	}
	raw = string(b)
	a, reason = parse(raw, final)
	if resp.StatusCode != 200 && reason != "访问验证" {
		reason = resp.Status
	}
	return
}
func finish(id int, a Article, raw, final, reason string) {
	transaction(func(tx *sql.Tx) {
		var source int
		var state string
		check(tx.QueryRow("SELECT state,source_id FROM jobs JOIN articles ON articles.id=article_id WHERE article_id=? FOR UPDATE", id).Scan(&state, &source))
		exec(tx, "INSERT INTO captures(article_id,final_url,html,parser,result) VALUES(?,?,?,IF(?=2,'court-v1','wechat-v1'),?)", id, final, raw, source, first(reason, "成功"))
		if state != "采集中" {
			return
		}
		state = "待处理"
		if reason == "" {
			a.ID = id
			check(tx.QueryRow("SELECT url FROM articles WHERE id=?", id).Scan(&a.URL))
			save(tx, &a, false)
			state = "已完成"
			exec(tx, "UPDATE sources SET last_ok=NOW(),failure='',failures=0 WHERE id=?", source)
			if !receiveOnly() && os.Getenv("FOLLOW_LINKS") == "1" {
				for _, link := range a.Links[:min(len(a.Links), 10)] {
					if len(link) <= 4096 {
						enqueue(tx, "文章关联链接", []string{link})
					}
				}
			}
		} else {
			exec(tx, "UPDATE articles SET status='待处理',fetched=NOW() WHERE id=?", id)
			exec(tx, "UPDATE sources SET failure=?,enabled=IF(?='访问验证' OR failures>=2,0,enabled),failures=failures+1 WHERE id=?", reason, reason, source)
		}
		exec(tx, "UPDATE jobs SET state=?,reason=? WHERE article_id=?", state, reason, id)
	})
}
func collect() {
	var id, source int
	var u string
	transaction(func(tx *sql.Tx) {
		e := tx.QueryRow(`SELECT j.article_id,a.url,s.id FROM jobs j JOIN articles a ON a.id=j.article_id JOIN batches b ON b.id=j.batch_id JOIN sources s ON s.id=a.source_id
 WHERE s.enabled AND NOT b.paused AND j.state='待采集' AND (?=0 OR s.id<>1) AND (s.next_fetch IS NULL OR s.next_fetch<=NOW()) ORDER BY j.article_id LIMIT 1 FOR UPDATE`, receiveOnly()).Scan(&id, &u, &source)
		if e == sql.ErrNoRows {
			return
		}
		check(e)
		exec(tx, "UPDATE sources SET next_fetch=NOW()+INTERVAL 2 MINUTE WHERE id=?", source)
		exec(tx, "UPDATE jobs SET state='采集中',attempts=attempts+1 WHERE article_id=?", id)
	})
	if id == 0 {
		return
	}
	defer func() {
		if e := recover(); e != nil {
			log.Print(e)
			finish(id, Article{}, "", u, "解析或保存失败")
		}
	}()
	if source == 2 {
		if !courtURL.MatchString(u) {
			finish(id, Article{}, "", u, "官网地址异常")
			return
		}
		raw, err := readPage(u)
		if err != nil {
			finish(id, Article{}, "", u, err.Error())
			return
		}
		a, reason := parseCourt(raw)
		finish(id, a, raw, u, reason)
		return
	}
	a, raw, final, reason := download(u)
	finish(id, a, raw, final, reason)
}
func safe(f func()) {
	defer func() {
		if e := recover(); e != nil {
			log.Print(e)
		}
	}()
	f()
}
func worker() {
	for _, src := range []int{1, 2} {
		if src == 1 && receiveOnly() {
			continue
		}
		go func() {
			for {
				safe(func() { scanSource(src) })
				time.Sleep(time.Minute)
			}
		}()
	}
	var next time.Time
	for {
		if !receiveOnly() && time.Now().After(next) {
			safe(discover)
			next = time.Now().Add(time.Hour)
		}
		if !receiveOnly() {
			safe(importSavedPages)
		}
		safe(collect)
		time.Sleep(10 * time.Second)
	}
}
