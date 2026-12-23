package main

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// 只接收公开文章字段。客户端没有指定数据库 ID、修改文章和读取资料的权限。
type wechatPost struct {
	Account, URL, Title, Published, Original string
}

var publicPath = regexp.MustCompile("^/s/[a-zA-Z0-9_-]{1,180}$")
var publicNumber = regexp.MustCompile("^[0-9]{1,24}$")
var publicSignature = regexp.MustCompile("^[A-Za-z0-9_-]{1,128}$")
var publicBiz = regexp.MustCompile("^[a-zA-Z0-9+/=_-]{1,128}$")

func publicArticleURL(s string) string {
	if len(s) > 4096 || !valid(s) {
		return ""
	}
	u, _ := url.Parse(s)
	if u.RawPath != "" {
		return ""
	}
	if publicPath.MatchString(u.Path) {
		return "https://mp.weixin.qq.com" + u.Path
	}
	q := u.Query()
	if u.Path != "/s" || !publicBiz.MatchString(q.Get("__biz")) || !publicNumber.MatchString(q.Get("mid")) || !publicNumber.MatchString(q.Get("idx")) || !publicSignature.MatchString(q.Get("sn")) {
		return ""
	}
	clean := url.Values{}
	for _, k := range []string{"__biz", "mid", "idx", "sn"} {
		if len(q[k]) != 1 {
			return ""
		}
		clean.Set(k, q.Get(k))
	}
	return "https://mp.weixin.qq.com/s?" + clean.Encode()
}

func (p wechatPost) article() Article {
	a := Article{Title: strings.TrimSpace(p.Title), Author: account, URL: publicArticleURL(p.URL), Original: strings.TrimSpace(p.Original), Published: p.Published}
	require(p.Account == account && a.URL != "" && a.Title != "" && !strings.ContainsAny(a.Title, "\r\n") && utf8.RuneCountInString(a.Title) <= 512 && utf8.RuneCountInString(a.Original) >= 40, "公众号、地址或正文不符合要求")
	if a.Published != "" {
		_, e := time.Parse("2006-01-02 15:04:05", a.Published)
		require(e == nil, "发布时间格式错误")
	}
	require(!strings.Contains(a.Original, "wappoc_appmsgcaptcha") && !strings.HasPrefix(a.Original, "环境异常") && !strings.HasPrefix(a.Original, "访问验证"), "不能提交验证页")
	extract(&a)
	require(len(a.Cases) <= 300 && len(a.Laws) <= 500, "文章结构超出限制")
	return a
}

func receiveWechat(a Article) string {
	result := "inserted"
	transaction(func(tx *sql.Tx) {
		key := hash(a.URL)
		if len(rows(tx, "SELECT 1 FROM dismissed_links WHERE url_hash=? FOR UPDATE", key)) > 0 {
			result = "dismissed"
			return
		}
		a.ID = insert(tx, "INSERT INTO articles(source_id,url,url_hash) VALUES(1,?,?) ON DUPLICATE KEY UPDATE id=LAST_INSERT_ID(id)", a.URL, key)
		existing := rows(tx, "SELECT revision,status,source_id FROM articles WHERE id=? FOR UPDATE", a.ID)[0]
		if existing["revision"] != "0" || existing["status"] == "已入库" || existing["source_id"] != "1" {
			result = "duplicate"
			return
		}
		require(existing["status"] == "待采集" || existing["status"] == "待处理", "任务状态异常")
		if len(rows(tx, "SELECT 1 FROM jobs WHERE article_id=? FOR UPDATE", a.ID)) == 0 {
			batch := insert(tx, "INSERT INTO batches(label) VALUES('Windows 公众号上送')")
			exec(tx, "INSERT INTO jobs(article_id,batch_id) VALUES(?,?)", a.ID, batch)
		}
		save(tx, &a, false)
		exec(tx, "UPDATE jobs SET state='已完成', reason='Windows 公众号上送' WHERE article_id=?", a.ID)
		exec(tx, "UPDATE sources SET last_ok=NOW() WHERE id=1")
	})
	return result
}

func receiveOnly() bool { return os.Getenv("WECHAT_RECEIVE_ONLY") == "1" }

func wechatIngest(token string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if len(token) < 32 {
			http.NotFound(w, r)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "上送授权失败", 401)
			return
		}
		if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "需要 POST JSON", 400)
			return
		}
		defer func() {
			if e := recover(); e != nil {
				if p, ok := e.(problem); ok {
					http.Error(w, string(p), 400)
				} else {
					http.Error(w, "入库失败", 500)
				}
			}
		}()
		var p wechatPost
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
		decoder.DisallowUnknownFields()
		require(decoder.Decode(&p) == nil && decoder.Decode(new(any)) == io.EOF, "无效或过大的数据")
		result := receiveWechat(p.article())
		w.Header().Set("Content-Type", "application/json")
		check(json.NewEncoder(w).Encode(map[string]string{"result": result}))
	}
}
