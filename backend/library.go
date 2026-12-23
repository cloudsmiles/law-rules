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

func inferredCourt(part string) string {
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

func itemKey(a *Article, c Case) string {
	// 相同标题、相同发布日及相同案情开头才折叠来源，原记录保留。
	text := c.Facts
	if c.ID == 0 {
		text = a.Cleaned
	}
	compact := []rune(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			return -1
		}
		return r
	}, text))
	if a.URL != "" && len(a.Published) >= 10 && len(compact) >= 80 {
		return hash(strings.TrimSpace(a.Title) + "\n" + a.Published[:10] + "\n" + string(compact[:80]))
	}
	return hash(strconv.Itoa(a.ID) + ":" + strconv.Itoa(c.ID))
}

func indexArticle(tx *sql.Tx, a *Article, backfill bool) {
	exec(tx, "DELETE FROM reading_index WHERE article_id=?", a.ID)
	parsed := Article{Title: a.Title, Original: a.Cleaned}
	extract(&parsed)
	byTitle := map[string][]Case{}
	for _, item := range parsed.Cases {
		byTitle[item.Title] = append(byTitle[item.Title], item)
	}
	add := func(c Case, body string) {
		exec(tx, "INSERT IGNORE INTO reading_index(article_id,case_id,body,fingerprint) VALUES(?,?,?,?)", a.ID, c.ID, body, itemKey(a, c))
	}
	if len(a.Cases) == 0 {
		add(Case{}, a.Cleaned)
		return
	}
	for _, c := range a.Cases {
		body := ""
		matches := byTitle[c.Title]
		if len(matches) == 1 {
			entry := matches[0]
			body = entry.sourceText
			// 只修正旧提取器推断的值，不改手工录入、已修改或已核实的字段。
			if backfill && a.Revision == 1 && c.Revision == 1 && !c.Verified && c.Court != "" && c.Court == court.FindString(body) && c.Court != entry.Court {
				exec(tx, `UPDATE cases c JOIN article_case ac ON ac.case_id=c.id JOIN jobs j ON j.article_id=ac.article_id
            SET c.court=? WHERE c.id=? AND ac.article_id=? AND c.revision=1 AND c.verified=0 AND c.court=? AND j.state='已完成'`, entry.Court, c.ID, a.ID, c.Court)
			}
		} else if len(a.Cases) == 1 {
			body = a.Cleaned
		}
		add(c, body)
	}
}

func indexMissing() {
	for _, row := range rows(db, "SELECT id FROM articles a WHERE a.status='已入库' AND NOT EXISTS(SELECT 1 FROM reading_index i WHERE i.article_id=a.id)") {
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
	query := "SELECT a.source_id,i.article_id,i.case_id,i.fingerprint," + rank + " AS score" + libraryFrom + " WHERE a.status='已入库'"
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
		if q == "" {
			// 首页用覆盖索引统计、分页，只读取当前页的正文。选择同组官网版本，账号筛选时保留指定来源。
			if f.Account == "" && f.Court == "" && f.Cause == "" && f.Since == "" && !f.Pending {
				query += ` AND NOT EXISTS(SELECT 1 FROM reading_index other JOIN articles alt ON alt.id=other.article_id
              WHERE other.fingerprint=i.fingerprint AND FIELD(alt.source_id,3,1,2)>FIELD(a.source_id,3,1,2))`
			}
			query = strings.Replace(query, " LEFT JOIN cases c ON c.id=i.case_id ", " ", 1)
			if f.Court != "" || f.Cause != "" {
				query = strings.Replace(query, " WHERE a.status=", " JOIN cases c ON c.id=i.case_id WHERE a.status=", 1)
			}
			check(tx.QueryRow("SELECT COUNT(*) FROM ("+query+") filtered", args...).Scan(&out.Total))
			if out.Total == 0 {
				return
			}
			out.Page = min(max(f.Page, 0), (out.Total-1)/20)
			list = rows(tx, query+" ORDER BY "+sort+" LIMIT 21 OFFSET ?", append(args, out.Page*20)...)
		} else {
			// 只折叠不同来源。同一来源即使开头一样也要保留。
			records := rows(tx, query+" ORDER BY "+sort, args...)
			groups := map[string]map[string]string{}
			list = make([]map[string]string, 0, len(records))
			for _, r := range records {
				previous := groups[r["fingerprint"]]
				if previous != nil && previous["source_id"] != r["source_id"] {
					if previous["score"] == r["score"] && r["source_id"] == "2" {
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
       WHERE i2.fingerprint=i.fingerprint AND a2.source_id<>a.source_id ORDER BY a2.id LIMIT 1) alternate`+libraryFrom+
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
