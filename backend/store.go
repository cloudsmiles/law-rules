package main

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

//go:embed schema.sql
var schema string
var db *sql.DB

type database interface {
	Exec(string, ...any) (sql.Result, error)
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}
type problem string

func require(ok bool, msg string) {
	if !ok {
		panic(problem(msg))
	}
}
func check(e error) {
	if e != nil {
		panic(e)
	}
}
func exec(d database, s string, args ...any) sql.Result {
	r, e := d.Exec(s, args...)
	check(e)
	return r
}
func insert(d database, s string, args ...any) int {
	id, e := exec(d, s, args...).LastInsertId()
	check(e)
	return int(id)
}
func rows(d database, s string, args ...any) []map[string]string {
	r, e := d.Query(s, args...)
	check(e)
	defer r.Close()
	cols, e := r.Columns()
	check(e)
	out := []map[string]string{}
	for r.Next() {
		values := make([]sql.NullString, len(cols))
		ptr := make([]any, len(cols))
		for i := range cols {
			ptr[i] = &values[i]
		}
		check(r.Scan(ptr...))
		m := map[string]string{}
		for i, k := range cols {
			m[k] = values[i].String
		}
		out = append(out, m)
	}
	check(r.Err())
	return out
}
func transaction(f func(*sql.Tx)) {
	tx, e := db.Begin()
	check(e)
	defer tx.Rollback()
	f(tx)
	check(tx.Commit())
}
func linkLaws(tx *sql.Tx, aid, cid int, list []string) {
	for _, s := range list {
		if strings.TrimSpace(s) == "" {
			continue
		}
		s = strings.TrimSpace(s)
		require(citationGroup.FindString(s) == s, "请按《法律名称》第十条、第二十条格式填写，不同法律分行录入")
		for _, label := range citations(s) {
			m := law.FindStringSubmatch(label)
			id := insert(tx, "INSERT INTO provisions(law,num) VALUES(?,?) ON DUPLICATE KEY UPDATE id=LAST_INSERT_ID(id)", m[1], m[2])
			exec(tx, "INSERT IGNORE INTO article_law VALUES(?,?)", aid, id)
			if cid > 0 {
				exec(tx, "INSERT IGNORE INTO case_law VALUES(?,?)", cid, id)
			}
		}
	}
}

var reprintURL = regexp.MustCompile(`^https://xinwen\.bjd\.com\.cn/content/s[0-9a-f]+\.html$`)

func save(tx *sql.Tx, a *Article, manual bool) {
	require(strings.TrimSpace(a.Title) != "" && strings.TrimSpace(a.Cleaned) != "", "标题、整理正文不能为空")
	reprint := manual && reprintURL.MatchString(a.URL)
	if reprint && a.ID == 0 {
		require(strings.Contains(a.Title, "转载") && strings.Contains(a.Author, "最高人民法院微信公众号") && strings.Contains(a.Author, "转载"), "请保留公众号和转载来源标注")
	}
	require(a.URL == "" || valid(a.URL) || reprint || (a.ID > 0 && courtURL.MatchString(a.URL)), "文章链接无效")
	if a.ID == 0 {
		var key any
		if a.URL != "" {
			key = hash(a.URL)
			require(len(rows(tx, "SELECT id FROM articles WHERE url_hash=?", key)) == 0, "链接已存在，请在资料库或采集任务中打开修改")
		}
		a.ID = insert(tx, "INSERT INTO articles(url,url_hash) VALUES(?,?)", a.URL, key)
		if reprint {
			exec(tx, "UPDATE articles SET source_id=3 WHERE id=?", a.ID)
			batch := insert(tx, "INSERT INTO batches(label) VALUES('北京日报转载导入')")
			exec(tx, "INSERT INTO jobs(article_id,batch_id,state,reason) VALUES(?,?,'人工完成','公开转载')", a.ID, batch)
		}
	}
	var rev int
	var original, url string
	check(tx.QueryRow("SELECT revision,COALESCE(original,''),url FROM articles WHERE id=? FOR UPDATE", a.ID).Scan(&rev, &original, &url))
	require(rev == a.Revision && a.URL == url, "记录已更新，请重新打开")
	a.Original = first(original, a.Original, a.Cleaned)
	images, e := json.Marshal(a.Images)
	check(e)
	exec(tx, "UPDATE articles SET title=?,author=?,published=?,original=?,cleaned=?,digest=?,images=?,kind=?,fetched=COALESCE(fetched,NOW()),status='已入库',reviewed=?,revision=revision+1 WHERE id=?", a.Title, a.Author, a.Published, a.Original, a.Cleaned, hash(a.Original), images, first(a.Kind, "实务文章"), a.Reviewed, a.ID)
	if manual {
		exec(tx, "UPDATE jobs SET state='人工完成' WHERE article_id=? AND state NOT IN ('已完成','人工完成')", a.ID)
	}
	exec(tx, "DELETE FROM article_case WHERE article_id=?", a.ID)
	exec(tx, "DELETE FROM article_law WHERE article_id=?", a.ID)
	linkLaws(tx, a.ID, 0, a.Laws)
	saveLayout(tx, a)
	indexed := *a
	indexed.Cases = slices.Clone(a.Cases)
	for i, c := range a.Cases {
		c.Docket = strings.NewReplacer("(", "（", ")", "）", " ", "").Replace(c.Docket)
		args := []any{first(c.Title, a.Title), c.Docket, c.Court, c.Cause, c.Category, c.Decided, c.Facts, c.Focus, c.Reasoning, c.Outcome, c.Holding, c.Attribute, c.Origin, c.Verified}
		const set = "title=?,docket=?,court=?,cause=?,category=?,decided=?,facts=?,focus=?,reasoning=?,outcome=?,holding=?,attribute=?,origin=?,verified=?"
		matched := false
		if c.ID == 0 && c.Docket != "" {
			e := tx.QueryRow("SELECT id FROM cases WHERE docket=? ORDER BY id LIMIT 1 FOR UPDATE", c.Docket).Scan(&c.ID)
			if e != sql.ErrNoRows {
				check(e)
				matched = true
			}
		}
		if c.ID == 0 {
			c.ID = insert(tx, "INSERT INTO cases SET "+set, args...)
		} else if !matched {
			n, e := exec(tx, "UPDATE cases SET "+set+",revision=revision+1 WHERE id=? AND revision=?", append(args, c.ID, c.Revision)...).RowsAffected()
			check(e)
			require(n == 1, "关联案例已修改，请重新打开")
			exec(tx, "DELETE FROM case_law WHERE case_id=?", c.ID)
		}
		indexed.Cases[i].ID = c.ID
		exec(tx, "INSERT IGNORE INTO article_case VALUES(?,?)", a.ID, c.ID)
		if matched {
			linkLaws(tx, a.ID, 0, c.Laws)
		} else {
			linkLaws(tx, a.ID, c.ID, c.Laws)
		}
	}
	indexArticle(tx, &indexed, false)
	exec(tx, "DELETE cl FROM case_law cl LEFT JOIN article_case ac ON ac.case_id=cl.case_id WHERE ac.article_id IS NULL")
	exec(tx, "DELETE c FROM cases c LEFT JOIN article_case ac ON ac.case_id=c.id WHERE ac.article_id IS NULL")
}
func laws(d database, q string, id int) []string {
	list := []string{}
	for _, r := range rows(d, "SELECT CONCAT('《',law,'》',num) citation FROM provisions p JOIN "+q, id) {
		list = append(list, r["citation"])
	}
	return list
}
func detail(id int) Article {
	var a Article
	transaction(func(tx *sql.Tx) {
		a = detailTx(tx, id)
	})
	a.LawNames = readingNames(a)
	return a
}

func detailTx(tx *sql.Tx, id int) Article {
	var a Article
	var images string
	check(tx.QueryRow("SELECT id,revision,url,title,author,published,COALESCE(original,''),COALESCE(cleaned,''),COALESCE(kind,''),reviewed,COALESCE(images,'[]') FROM articles WHERE id=?", id).Scan(&a.ID, &a.Revision, &a.URL, &a.Title, &a.Author, &a.Published, &a.Original, &a.Cleaned, &a.Kind, &a.Reviewed, &images))
	check(json.Unmarshal([]byte(images), &a.Images))
	for _, row := range rows(tx, "SELECT formatted FROM article_layout WHERE article_id=?", id) {
		a.Formatted = row["formatted"]
	}
	a.Laws = laws(tx, "article_law l ON l.law_id=p.id WHERE article_id=?", id)
	r, e := tx.Query("SELECT id,revision,title,docket,court,cause,category,decided,facts,focus,reasoning,outcome,holding,attribute,origin,verified,ai FROM cases JOIN article_case ac ON ac.case_id=id LEFT JOIN reading_search rp ON rp.article_id=ac.article_id AND rp.case_id=id WHERE ac.article_id=? ORDER BY rp.seq_no,id", id)
	check(e)
	defer r.Close()
	for r.Next() {
		var c Case
		check(r.Scan(&c.ID, &c.Revision, &c.Title, &c.Docket, &c.Court, &c.Cause, &c.Category, &c.Decided, &c.Facts, &c.Focus, &c.Reasoning, &c.Outcome, &c.Holding, &c.Attribute, &c.Origin, &c.Verified, &c.AI))
		a.Cases = append(a.Cases, c)
	}
	check(r.Err())
	if len(a.Cases) > 0 {
		grouped := map[int][]string{}
		for _, row := range rows(tx, `SELECT ac.case_id,CONCAT('《',p.law,'》',p.num) citation FROM article_case ac JOIN case_law cl ON cl.case_id=ac.case_id JOIN provisions p ON p.id=cl.law_id WHERE ac.article_id=? ORDER BY ac.case_id,p.id`, a.ID) {
			cid, e := strconv.Atoi(row["case_id"])
			check(e)
			grouped[cid] = append(grouped[cid], row["citation"])
		}
		for i, c := range a.Cases {
			a.Cases[i].Laws = grouped[c.ID]
		}
	}
	return a
}

type Filter struct {
	Query, Court, Cause, Since, Sort, Account string
	Page                                      int
	Record, Pending, StrictEdition            bool
}

func like(s string) string {
	return "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(s) + "%"
}

// 只在完整案号命中明确的审级栏时缩小检索范围，缺少可靠对应关系时保留全文检索。
func docketScope(q string) (string, []any) {
	var clause string
	var args []any
	for _, a := range rows(db, `SELECT id,cleaned FROM articles WHERE status='已入库' AND cleaned LIKE ?`, like(q)) {
		sources := strings.Split(docketHeading.ReplaceAllString(a["cleaned"], "【案号】"), "【案号】\n")
		for _, part := range sources[1:] {
			_, ids := docketRows(part)
			if !slices.Contains(ids, q) {
				continue
			}
			matches := rows(db, `SELECT c.id FROM article_case ac JOIN cases c ON c.id=ac.case_id
				WHERE ac.article_id=? AND c.docket IN (?,?)`, a["id"], ids[0], q)
			if len(matches) == 1 {
				clause += " AND (a.id<>? OR c.id=?)"
				args = append(args, a["id"], matches[0]["id"])
			}
			break
		}
	}
	return clause, args
}
func search(f Filter) any { return findPage(f).Items }
func findPage(f Filter) libraryPage {
	q := strings.TrimSpace(f.Query)
	if !publicAccess() && f.Record && q+f.Court+f.Cause+f.Since != "" {
		exec(db, "INSERT INTO history(query,court,cause,since_date) VALUES(?,?,?,?)", q, f.Court, f.Cause, f.Since)
	}
	// 完整法条检索优先限定到本案。只有全篇都没有分案关联时才回退到文章关联。
	exact := ""
	var args []any
	scope := ""
	if q != "" && docket.FindString(q) == q {
		q = strings.NewReplacer("(", "（", ")", "）").Replace(q)
		scope, args = docketScope(q)
	}
	if q != "" && citationGroup.FindString(q) == q {
		refs := citations(q)
		require(len(refs) <= 50, "一次最多检索 50 个条号")
		for _, ref := range refs {
			match := law.FindStringSubmatch(ref)
			exact += ` AND EXISTS(SELECT 1 FROM reading_citations x WHERE x.article_id=i.article_id AND x.case_id=i.case_id`
			if f.StrictEdition {
				exact += " AND x.law=?"
				args = append(args, standardName(match[1]))
			} else {
				exact += " AND (x.law=? OR x.label=?)"
				args = append(args, standardName(match[1]), match[1])
			}
			exact += " AND x.num=?)"
			args = append(args, standardNumber(match[2]))
		}
	}
	return queryLibrary(f, q, scope+exact, args, exact != "")
}
