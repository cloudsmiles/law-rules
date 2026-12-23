package main

import (
	"database/sql"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// 只接受能从句首、标点或明确的引导词定位的法院名称。
var courtContext = regexp.MustCompile(`(?m)(?:^|[，。；：、（）\s]|向|由|移送|诉至|经|提交至|提请)(最高人民法院|[\p{Han}]{2,20}(?:省|市|区|县|旗|州|盟|高级|中级|基层|新区)人民法院)(?:经审理|审理|依法|作出|判决|审查|裁定|受理|一审|二审|认为|于|对|提起|申请|诉讼|[（(，：。\s]|$)`)
var noisyCourt = regexp.MustCompile(`向|通过|提出|申请|经审|人民法院|原告|被告|公司|依法|上述|当地|本案|移送|提交|诉至|提起|提请|由|决定|执行|判决|上诉|裁定|某|至|依法|程序|人民检察院`)

func priorInferredCourt(part string) string {
	for _, m := range courtContext.FindAllStringSubmatch(part, -1) {
		name := m[1]
		for _, prefix := range []string{"诉至", "移送", "提请", "由", "向"} {
			if _, tail, found := strings.Cut(name, prefix); found && len([]rune(tail)) >= 7 {
				name = tail
			}
		}
		if name == "最高人民法院" {
			return name
		}
		if len([]rune(name)) >= 7 && !noisyCourt.MatchString(strings.TrimSuffix(name, "人民法院")) {
			return name
		}
	}
	return ""
}

// 保留案号、数额、小数点和裁判结论，按整段内容比较，标题和日期可不同。
var creditLine = regexp.MustCompile(`^(?:(?:来源|原载|编辑|责任编辑|值班编辑|审核|供稿|转自)(?:[：:\s].{0,100}|$)|点击图片查看全部案例$|精彩推荐$)`)
var firstFacts = regexp.MustCompile(`(?m)^(?:[一1][、.．] *)?【?(?:基本案情|基本情况|案情简介|案件基本情况)(?:】|[：:]|$)`)
var numberedHeading = regexp.MustCompile(`(?m)^[一二三四五六七八九十0-9]+[、.．][ 　]*(基本案情|基本情况|案情简介|案件基本情况|诉讼过程|裁判结果|裁判理由|审理情况|典型意义|典型价值)[：:]?$`)
var provinceOffice = regexp.MustCompile(`(?:^|[，。；、\s])[\p{Han}]{2,3}省[\p{Han}]{2,6}市(?:人民检察院|中级人民法院)`)

func itemKey(a *Article, c Case) string {
	text := c.sourceText
	if c.ID == 0 {
		text = a.Cleaned
	}
	if start := firstFacts.FindStringIndex(text); start != nil && c.ID != 0 {
		text = text[start[0]:]
	}
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for len(lines) > 0 && (strings.TrimSpace(lines[0]) == a.Title || strings.TrimSpace(lines[0]) == c.Title || creditLine.MatchString(lines[0])) {
		lines = lines[1:]
	}
	for i := max(1, len(lines)-12); i < len(lines); i++ {
		if creditLine.MatchString(strings.TrimSpace(lines[i])) {
			n := 0
			for _, s := range lines[i:] {
				n += len([]rune(s))
			}
			if n < 150 {
				lines = lines[:i]
				break
			}
		}
	}
	normalize := func(s string) string {
		s = numberedHeading.ReplaceAllString(s, "$1")
		// 仅在同案审理法院已经指明同一座城市时，兼容省名省略。
		if c.Court != "" {
			s = provinceOffice.ReplaceAllStringFunc(s, func(match string) string {
				_, tail, _ := strings.Cut(match, "省")
				city, _, _ := strings.Cut(tail, "市")
				if strings.Contains(c.Court, city+"市") {
					return tail
				}
				return match
			})
		}
		return strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) || strings.ContainsRune("，。；、：！？【】《》“”‘’", r) {
				return -1
			}
			return r
		}, s)
	}
	body := normalize(strings.Join(lines, "\n"))
	fields := normalize(strings.Join([]string{c.Facts, c.Holding, c.Outcome, c.Focus, c.Reasoning}, "\n"))
	if c.ID != 0 && body == "" {
		body = fields
	}
	if len([]rune(body)) >= 80 {
		if c.ID == 0 {
			return hash("article:" + body)
		}
		return hash("case:" + c.Docket + "\n" + body + "\n" + fields)
	}
	return hash(strconv.Itoa(a.ID) + ":" + strconv.Itoa(c.ID))
}

const libraryEdition = 4

var useBigrams bool
var hanPair = regexp.MustCompile("[一-龥]{2,8}")

func searchText(a *Article, c Case, body string) string {
	parts := []string{a.Title, c.Title, c.Docket, c.Court, c.Cause, c.Origin, body}
	for _, extra := range []string{c.Holding, c.Facts, c.Focus, c.Reasoning, c.Outcome} {
		if extra != "" && !strings.Contains(body, extra) {
			parts = append(parts, extra)
		}
	}
	// 命中后仍按单案做精确判断，包含文章级引用以保证旧关联不漏查。
	parts = append(parts, c.Laws...)
	parts = append(parts, a.Laws...)
	return strings.Join(parts, "\n")
}

func indexArticle(tx *sql.Tx, a *Article, backfill bool) {
	exec(tx, "DELETE FROM reading_index WHERE article_id=?", a.ID)
	parsed := Article{Title: a.Title, Original: a.Cleaned}
	extract(&parsed)
	byTitle := map[string][]Case{}
	for _, item := range parsed.Cases {
		byTitle[item.Title] = append(byTitle[item.Title], item)
	}
	seen := map[string]bool{}
	add := func(c Case, body string, pos int) {
		c.sourceText = body
		key := itemKey(a, c)
		if seen[key] {
			key = hash(key + ":" + strconv.Itoa(a.ID) + ":" + strconv.Itoa(c.ID))
		}
		seen[key] = true
		exec(tx, "INSERT IGNORE INTO reading_index(article_id,case_id,body,fingerprint) VALUES(?,?,?,?)", a.ID, c.ID, body, key)
		exec(tx, "INSERT IGNORE INTO reading_search(article_id,case_id,seq_no,content) VALUES(?,?,?,?)", a.ID, c.ID, pos, searchText(a, c, body))
	}
	if len(a.Cases) == 0 {
		add(Case{}, a.Cleaned, 0)
	}
	for position, c := range a.Cases {
		body := ""
		matches := byTitle[c.Title]
		if len(matches) == 1 {
			entry := matches[0]
			body = entry.sourceText
			// 只修正旧提取器推断的值，不改手工录入、已修改或已核实的字段。
			if backfill && a.Revision == 1 && c.Revision == 1 && !a.Reviewed && !c.Verified && !c.AI && (c.Court == "" || c.Court == court.FindString(body) || c.Court == priorInferredCourt(body)) && c.Court != entry.Court {
				res := exec(tx, `UPDATE cases c JOIN article_case ac ON ac.case_id=c.id JOIN jobs j ON j.article_id=ac.article_id
            SET c.court=? WHERE c.id=? AND ac.article_id=? AND c.revision=1 AND c.verified=0 AND c.court=? AND j.state='已完成'
            AND NOT EXISTS(SELECT 1 FROM article_case z WHERE z.case_id=c.id AND z.article_id<>ac.article_id)`, entry.Court, c.ID, a.ID, c.Court)
				if n, e := res.RowsAffected(); e == nil && n == 1 {
					c.Court = entry.Court
				}
			}
		} else if len(a.Cases) == 1 {
			body = a.Cleaned
		}
		add(c, body, position)
	}
	indexCitations(tx, a)
	exec(tx, "INSERT INTO library_build(article_id,edition) VALUES(?,?) ON DUPLICATE KEY UPDATE edition=?", a.ID, libraryEdition, libraryEdition)
}

func indexMissing() {
	for _, row := range rows(db, "SELECT id FROM articles a LEFT JOIN library_build b ON a.id=b.article_id WHERE a.status='已入库' AND (b.edition IS NULL OR b.edition<>? OR NOT EXISTS(SELECT 1 FROM reading_index i WHERE i.article_id=a.id))", libraryEdition) {
		id, err := strconv.Atoi(row["id"])
		check(err)
		a := detail(id)
		transaction(func(tx *sql.Tx) {
			var rev int
			check(tx.QueryRow("SELECT revision FROM articles WHERE id=? FOR UPDATE", id).Scan(&rev))
			if rev == a.Revision {
				indexArticle(tx, &a, true)
			}
		})
	}
}

type libraryPage struct {
	Items []map[string]string
	Total int
	Page  int
}

const libraryFrom = ` FROM reading_index i JOIN articles a ON a.id=i.article_id LEFT JOIN cases c ON c.id=i.case_id `

func otherSources(aid, cid int) []map[string]string {
	return rows(db, `SELECT o.article_id id,o.case_id,a.url,a.title,a.source_id,a.published,a.author,w.account
 FROM reading_index here JOIN reading_index o ON o.fingerprint=here.fingerprint
 JOIN articles a ON a.id=o.article_id LEFT JOIN wechat_publications w ON w.article_id=a.id
 WHERE here.article_id=? AND here.case_id=? AND a.id<>? AND a.status='已入库' ORDER BY a.id`, aid, cid, aid)
}

func queryLibrary(f Filter, q, restriction string, more []any, exact bool) libraryPage {
	out := libraryPage{Items: []map[string]string{}}
	if len([]rune(q)) > 500 {
		panic(problem("检索词请控制在 500 字内"))
	}
	// 首页不读整篇文章、不做模糊匹配。先排轻量标识，再提取当页的摘要。
	rank := "0"
	var args []any
	if q != "" && !exact {
		rank = `CASE WHEN c.docket=? OR c.title=? THEN 10 WHEN c.title LIKE ? ESCAPE '!' THEN 8
      WHEN CONCAT_WS(' ',c.docket,c.court,c.cause,c.holding,c.focus) LIKE ? ESCAPE '!' THEN 6
      WHEN i.body LIKE ? ESCAPE '!' OR CONCAT_WS(' ',c.facts,c.reasoning,c.outcome,c.origin) LIKE ? ESCAPE '!' THEN 5
      WHEN a.title LIKE ? ESCAPE '!' THEN 3
      WHEN EXISTS(SELECT 1 FROM article_law al JOIN provisions p ON p.id=al.law_id
        WHERE al.article_id=a.id AND (i.case_id=0 OR EXISTS (SELECT 1 FROM case_law cl WHERE cl.case_id=c.id AND cl.law_id=p.id))
        AND CONCAT('《',p.law,'》',p.num) LIKE ? ESCAPE '!') THEN 2 ELSE 0 END`
		args = []any{q, q, like(q), like(q), like(q), like(q), like(q), like(q)}
	}
	from := libraryFrom
	searchFor := hanPair.FindString(q)
	indexed := !exact && useBigrams && searchFor != ""
	if indexed {
		// 多数标题都包含的词通过全文索引会产生大量回表。小样本只影响执行计划，仍对全部数据作同一匹配。
		var hits int
		check(db.QueryRow("SELECT COUNT(*) FROM (SELECT LEFT(content,192) sample_text FROM reading_search LIMIT 48) sample WHERE LOCATE(?,sample_text)>0", searchFor).Scan(&hits))
		indexed = hits < 16
	}
	if indexed {
		from += " JOIN reading_search s ON s.article_id=i.article_id AND s.case_id=i.case_id "
	}
	query := "SELECT a.source_id,i.article_id,i.case_id,i.fingerprint," + rank + " AS score" + from + " WHERE a.status='已入库'"
	if indexed {
		query += " AND MATCH(s.content) AGAINST(? IN BOOLEAN MODE)"
		args = append(args, searchFor)
	}
	if f.Account != "" {
		query += " AND EXISTS(SELECT 1 FROM wechat_publications wp WHERE wp.article_id=a.id AND wp.account=?)"
		args = append(args, f.Account)
	}
	if f.Court != "" {
		query += " AND c.court LIKE ? ESCAPE '!'"
		args = append(args, like(f.Court))
	}
	if f.Cause != "" {
		query += " AND c.cause LIKE ? ESCAPE '!'"
		args = append(args, like(f.Cause))
	}
	if f.Since != "" {
		query += " AND a.published>=?"
		args = append(args, f.Since)
	}
	if f.Pending {
		query += " AND a.reviewed=0"
	}
	query += restriction
	args = append(args, more...)
	if q != "" && !exact {
		query += " HAVING score>0"
	}
	sort := "score DESC,a.id DESC,i.case_id"
	if f.Sort == "date" {
		sort = "a.published DESC,score DESC,a.id DESC,i.case_id"
	}
	if f.Sort == "recent" || q == "" && f.Sort == "" {
		sort = "a.fetched DESC,a.id DESC,i.case_id"
	}
	transaction(func(tx *sql.Tx) {
		var list []map[string]string
		if q == "" && f.Account == "" && f.Court == "" && f.Cause == "" && f.Since == "" && !f.Pending {
			// 首页用覆盖索引统计、分页，只读取当前页的正文。选择同组官网版本，账号筛选时保留指定来源。
			query += ` AND NOT EXISTS(SELECT 1 FROM reading_index other JOIN articles alt ON alt.id=other.article_id
 WHERE other.fingerprint=i.fingerprint AND other.article_id<>i.article_id AND alt.status='已入库' AND
 (FIELD(alt.source_id,3,1,2)>FIELD(a.source_id,3,1,2) OR (alt.source_id=a.source_id AND alt.id<a.id)))`
			query = strings.Replace(query, " LEFT JOIN cases c ON c.id=i.case_id ", " ", 1)
			check(tx.QueryRow("SELECT COUNT(DISTINCT fingerprint) FROM reading_index").Scan(&out.Total))
			if out.Total == 0 {
				return
			}
			out.Page = min(max(f.Page, 0), (out.Total-1)/20)
			list = rows(tx, query+" ORDER BY "+sort+" LIMIT 21 OFFSET ?", append(args, out.Page*20)...)
		} else {
			// 在筛选后的结果内折叠，不能用不符合条件的另一出处替换命中。
			records := rows(tx, query+" ORDER BY "+sort, args...)
			groups := map[string]map[string]string{}
			list = make([]map[string]string, 0, len(records))
			for _, r := range records {
				previous := groups[r["fingerprint"]]
				if previous != nil && previous["article_id"] != r["article_id"] {
					if f.Sort == "" && previous["score"] == r["score"] && r["source_id"] == "2" && previous["source_id"] != "2" {
						previous["article_id"] = r["article_id"]
						previous["case_id"] = r["case_id"]
						previous["source_id"] = r["source_id"]
					}
					continue
				}
				groups[r["fingerprint"]] = r
				list = append(list, r)
			}
			out.Total = len(list)
			if out.Total == 0 {
				return
			}
			out.Page = min(max(f.Page, 0), (out.Total-1)/20)
			start := out.Page * 20
			list = list[start:min(start+21, out.Total)]
		}
		var ids []string
		var bind []any
		for _, r := range list {
			ids = append(ids, "(?,?)")
			bind = append(bind, r["article_id"], r["case_id"])
		}
		snippet := "LEFT(COALESCE(NULLIF(c.holding,''),NULLIF(c.focus,''),NULLIF(c.facts,''),i.body),180)"
		if q != "" {
			snippet = "IF(LOCATE(?,i.body)>0,SUBSTRING(i.body,GREATEST(1,LOCATE(?,i.body)-55),180)," + snippet + ")"
			bind = append([]any{q, q}, bind...)
		}
		hits := rows(tx, `SELECT a.id,a.source_id,a.title article,a.url,a.published,a.reviewed,a.kind,a.author,a.fetched,
     (SELECT account FROM wechat_publications wp WHERE wp.article_id=a.id) account,c.title,c.docket,c.court,c.cause,c.verified,c.id case_id,`+snippet+` summary,
     (SELECT a2.url FROM reading_index i2 JOIN articles a2 ON a2.id=i2.article_id
       WHERE i2.fingerprint=i.fingerprint AND i2.article_id<>i.article_id AND a2.status='已入库' ORDER BY a2.id LIMIT 1) alternate, (SELECT COUNT(*) FROM reading_index dg WHERE dg.fingerprint=i.fingerprint) copies`+libraryFrom+
			" WHERE (i.article_id,i.case_id) IN ("+strings.Join(ids, ",")+")", bind...)
		byID := map[string]map[string]string{}
		for _, h := range hits {
			byID[h["id"]+":"+first(h["case_id"], "0")] = h
		}
		for _, r := range list {
			h := byID[r["article_id"]+":"+r["case_id"]]
			h["score"] = r["score"]
			out.Items = append(out.Items, h)
		}
	})
	return out
}
