package main

import (
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"github.com/go-sql-driver/mysql"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

type Request struct {
	Article          Article
	Filter           Filter
	ID, Page, CaseID int
	URLs, Label      string
	Token            string
	State            string
	SourceID         int
	WithCounts       bool
}

func publicAccess() bool { return os.Getenv("LAW_PUBLIC_ACCESS") == "1" }

func dispatch(action string, r Request) any {
	switch action {
	case "cleanPreview", "cleanApply":
		return cleanAccount(r.Label, r.Token, action == "cleanApply")
	case "checkCourt":
		exec(db, `UPDATE discovery d JOIN sources s ON s.id=d.source_id SET d.due=NOW() WHERE s.id=2 AND s.enabled AND (d.checked IS NULL OR d.checked<NOW()-INTERVAL 1 MINUTE)`)
		return true
	case "overview":
		return map[string]any{
			"receiveOnly":  receiveOnly(),
			"wechatIngest": len(os.Getenv("WECHAT_UPLOAD_TOKEN")) >= 32,
			"counts":       rows(db, "SELECT COUNT(*) articles,(SELECT COUNT(*) FROM cases) cases,(SELECT COUNT(*) FROM provisions) laws FROM articles WHERE status='已入库'")[0],
			"publicAccess": publicAccess(),
			"collector":    recentCollector(),
			"stats":        rows(db, `SELECT COUNT(CASE WHEN a.status='已入库' AND a.fetched>=CURDATE() THEN 1 END) today,COUNT(CASE WHEN j.state='采集中' THEN 1 END) active,COUNT(CASE WHEN j.state='待处理' THEN 1 END) failed FROM articles a LEFT JOIN jobs j ON j.article_id=a.id`)[0],
			"accounts":     accountOverview(),
			"sources": rows(db, `SELECT s.id,s.enabled,s.last_ok,s.failure,d.checked,d.due,d.message,d.page_no,
 SUM(j.state='待采集') queued,SUM(j.state='已完成') done,SUM(j.state='人工完成') manual,SUM(j.state='待处理') failed
 FROM sources s JOIN discovery d ON d.source_id=s.id LEFT JOIN articles a ON a.source_id=s.id LEFT JOIN jobs j ON j.article_id=a.id GROUP BY s.id,d.source_id ORDER BY s.id`),
			"source": rows(db, "SELECT * FROM sources WHERE id=1")[0],
		}
	case "library":
		return findPage(r.Filter)
	case "search":
		return search(r.Filter)
	case "sources":
		return otherSources(r.ID, r.CaseID)
	case "detail":
		return visibleDetail(r.ID)
	case "statute":
		return statute(r.Label)
	case "coverage":
		return citationCoverage()
	case "catalogue":
		return catalogue()
	case "extract":
		extract(&r.Article)
		return r.Article
	case "save":
		transaction(func(tx *sql.Tx) { save(tx, &r.Article, true) })
		return r.Article.ID
	case "saveReprint":
		require(r.Article.ID == 0 && reprintURL.MatchString(r.Article.URL), "转载链接无效")
		transaction(func(tx *sql.Tx) {
			require(len(rows(tx, "SELECT id FROM sources WHERE id=3 AND enabled FOR UPDATE")) == 1, "转载来源已暂停")
			save(tx, &r.Article, true)
			exec(tx, "UPDATE jobs SET state='已完成',attempts=1 WHERE article_id=?", r.Article.ID)
			exec(tx, "UPDATE sources SET last_ok=NOW() WHERE id=3")
		})
		return r.Article.ID
	case "enqueue":
		count := 0
		transaction(func(tx *sql.Tx) {
			count = enqueueManual(tx, first(r.Label, "手动导入"), strings.Split(r.URLs, "\n"))
		})
		return count
	case "jobs":
		return jobList(r)
	case "deleteJob":
		transaction(func(tx *sql.Tx) { deleteJob(tx, r.ID) })
	case "pause", "resume":
		exec(db, "UPDATE batches SET paused=? WHERE id=?", action == "pause", r.ID)
	case "retry", "retryBatch":
		col := "article_id"
		if action == "retryBatch" {
			col = "batch_id"
		}
		exec(db, "UPDATE jobs j JOIN articles a ON a.id=j.article_id SET j.state='待采集',a.status='待采集' WHERE j.state='待处理' AND j."+col+"=?", r.ID)
	case "enable", "disable":
		id := max(1, r.ID)
		exec(db, "UPDATE sources SET enabled=?,failures=0,failure='' WHERE id=?", action == "enable", id)
		if action == "enable" {
			exec(db, "UPDATE discovery SET due=NULL,errors=0 WHERE source_id=?", id)
		}
	default:
		panic(problem("未知操作"))
	}
	return true
}
func handler(password string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		u, p, ok := r.BasicAuth()
		admin := r.URL.Path == "/api/saveReprint" || r.URL.Path == "/api/cleanApply" || r.URL.Path == "/api/checkCourt"
		if (!publicAccess() || admin) && (!ok || u != "admin" || subtle.ConstantTimeCompare([]byte(p), []byte(password)) != 1) {
			w.Header().Set("WWW-Authenticate", `Basic realm="Law Library", charset="UTF-8"`)
			http.Error(w, "请登录", 401)
			return
		}
		if r.URL.Path == "/api/auth" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "请求格式错误", 400)
			return
		}
		defer func() {
			if e := recover(); e != nil {
				if msg, ok := e.(problem); ok {
					http.Error(w, string(msg), 400)
				} else {
					log.Print(e)
					http.Error(w, "操作失败，请检查数据和服务日志", 500)
				}
			}
		}()
		if r.URL.Path == "/api/personal" {
			serveSync(w, r)
			return
		}
		var req Request
		require(json.NewDecoder(http.MaxBytesReader(w, r.Body, 12<<20)).Decode(&req) == nil, "请求数据无效或过大")
		result := dispatch(strings.TrimPrefix(r.URL.Path, "/api/"), req)
		w.Header().Set("Content-Type", "application/json")
		check(json.NewEncoder(w).Encode(result))
	}
}
func initDB(dsn string) {
	var e error
	db, e = sql.Open("mysql", dsn)
	check(e)
	db.SetMaxOpenConns(12)
	db.SetMaxIdleConns(4)
	db.SetConnMaxIdleTime(3 * time.Minute)
	for _, s := range strings.Split(schema, ";") {
		if strings.TrimSpace(s) != "" {
			exec(db, s)
		}
	}
	initAccounts()
	migrateStatuteCache()
	var tokenSize int
	check(db.QueryRow("SELECT @@ngram_token_size").Scan(&tokenSize))
	useBigrams = tokenSize == 2
}
func main() {
	pw := os.Getenv("ADMIN_PASSWORD")
	require(len(pw) >= 12, "请设置至少 12 位 ADMIN_PASSWORD")
	token := os.Getenv("WECHAT_UPLOAD_TOKEN")
	require((token == "" && !receiveOnly()) || (len(token) >= 32 && token != pw), "请单独设置至少 32 位的 WECHAT_UPLOAD_TOKEN")
	cfg := mysql.NewConfig()
	cfg.User = "law"
	cfg.Passwd = os.Getenv("MYSQL_PASSWORD")
	cfg.Net = "tcp"
	cfg.Addr = first(os.Getenv("MYSQL_ADDR"), "db:3306")
	if socket := os.Getenv("MYSQL_SOCKET"); socket != "" {
		cfg.Net = "unix"
		cfg.Addr = socket
	}
	cfg.DBName = "law"
	cfg.Timeout = 5 * time.Second
	cfg.ReadTimeout = time.Minute
	initDB(cfg.FormatDSN())
	if len(os.Args) >= 2 && os.Args[1] == "-clean-accounts" {
		require(len(os.Args) == 2 || len(os.Args) == 3 && os.Args[2] == "-apply", "参数错误")
		for _, name := range wechatAccounts {
			p := cleanAccount(name, "", false)
			if len(os.Args) == 3 && len(p.Changes) > 0 {
				cleanAccount(name, p.Token, true)
			}
			log.Printf("%s 检查=%d 跳过=%d 清理=%d", name, p.Checked, p.Skipped, len(p.Changes))
		}
		return
	}
	if len(os.Args) >= 2 && os.Args[1] == "-rebuild-reading" {
		require(len(os.Args) == 2 || len(os.Args) == 3 && os.Args[2] == "-apply", "参数错误")
		rebuildWechat(len(os.Args) == 3)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-repair-library" {
		repairCompilations()
		indexMissing()
		return
	}
	indexMissing()
	if len(os.Args) == 2 && os.Args[1] == "-check-library" {
		page := findPage(Filter{})
		require(page.Total > 0, "没有已入库内容")
		log.Printf("资料 %d，检索样例 %d，法规 %d", page.Total, findPage(Filter{Query: "倒卖文物"}).Total, len(catalogue()))
		check(json.NewEncoder(os.Stdout).Encode(citationCoverage()))
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "-backfill-citations" {
		resplitGroupedCases()
		backfillCitations()
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "-import-statutes" {
		importStatutes(os.Args[2])
		return
	}
	exec(db, "UPDATE jobs SET state='待处理',reason='服务中断，请人工重试' WHERE state='采集中'")
	go worker()
	go maintainStatutes()
	mux := http.NewServeMux()
	mux.Handle("/api/collector/wechat/status", wechatIngest(token))
	mux.Handle("/api/collector/wechat", wechatIngest(token))
	mux.Handle("/api/", handler(pw))
	if dir := os.Getenv("WEB_ROOT"); dir != "" {
		mux.Handle("/", http.FileServer(http.Dir(dir)))
	}
	srv := http.Server{Addr: first(os.Getenv("LISTEN"), ":8080"), Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: time.Minute}
	listener, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		log.Fatal(err)
	}
	if os.Getenv("REPRINT_WORKER") == "1" && (srv.Addr == "127.0.0.1:5173" || srv.Addr == ":8080") {
		go reprintWorker(srv.Addr)
	}
	log.Fatal(srv.Serve(listener))
}
