package main

import (
	"database/sql"
	"github.com/PuerkitoBio/goquery"
	"html"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var savedFrom = regexp.MustCompile(`(?i)<!--\s*saved from url=\([0-9]+\)(https://mp\.weixin\.qq\.com/s[^\s<>]+)\s*-->`)

func savedURL(raw string) string {
	if m := savedFrom.FindStringSubmatch(raw); m != nil {
		u := html.UnescapeString(m[1])
		if valid(u) {
			return u
		}
	}
	doc, e := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if e != nil {
		return ""
	}
	for _, u := range []string{doc.Find("meta[property='og:url']").AttrOr("content", ""), doc.Find("link[rel='canonical']").AttrOr("href", "")} {
		if valid(u) {
			return u
		}
	}
	return ""
}

var seenFiles = map[string]time.Time{}

func importSavedPages() {
	f := os.Getenv("FEED_FILE")
	if f == "" {
		return
	}
	dir := filepath.Dir(f)
	entries, e := os.ReadDir(dir)
	if os.IsNotExist(e) {
		return
	}
	check(e)
	for _, entry := range entries {
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if !entry.Type().IsRegular() || (ext != ".html" && ext != ".htm") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		info, e := entry.Info()
		if e != nil || info.Size() > 8<<20 || time.Since(info.ModTime()) < 3*time.Second || seenFiles[path].Equal(info.ModTime()) {
			continue
		}
		b, e := os.ReadFile(path)
		if e != nil {
			continue
		}
		raw := string(b)
		u := strings.SplitN(savedURL(raw), "#", 2)[0]
		a, reason := parse(raw, u)
		if reason == "" && u != "" && len(u) <= 4096 {
			transaction(func(tx *sql.Tx) {
				enqueueManual(tx, "本地网页", []string{u})
				var id int
				var status string
				check(tx.QueryRow("SELECT id,status FROM articles WHERE source_id=1 AND url_hash=? FOR UPDATE", hash(u)).Scan(&id, &status))
				if status == "已入库" {
					return
				}
				a.ID = id
				a.URL = u
				save(tx, &a, false)
				exec(tx, "INSERT INTO captures(article_id,final_url,html,parser,result) VALUES(?,?,?,'local-wechat-v1','本地网页')", id, u, raw)
				exec(tx, "UPDATE jobs SET state='已完成',reason='本地网页' WHERE article_id=?", id)
				exec(tx, "UPDATE sources SET last_ok=NOW() WHERE id=1")
			})
		} else {
			log.Print("网页未导入：", entry.Name(), " ", first(reason, "缺失有效微信原文链接"))
		}
		seenFiles[path] = info.ModTime()
		return
	}
}
