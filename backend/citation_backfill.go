package main

import (
	"database/sql"
	"log"
	"strconv"
)

// 只补已有法条之后的并列条号。保留手工修改，案例标题不能唯一匹配时不猜测。
func missingJoined(text string, current []string) []string {
	known := map[string]bool{}
	for _, label := range current {
		known[label] = true
	}
	var add []string
	for _, group := range citationGroup.FindAllString(text, -1) {
		labels := citations(group)
		if len(labels) < 2 || !known[labels[0]] {
			continue
		}
		for _, label := range labels[1:] {
			if !known[label] {
				add = append(add, label)
				known[label] = true
			}
		}
	}
	return add
}

func backfillCitations() {
	for _, r := range rows(db, "SELECT id FROM articles WHERE status='已入库' AND cleaned LIKE '%条%条%'") {
		id, err := strconv.Atoi(r["id"])
		check(err)
		article := detail(id)
		missing := missingJoined(article.Cleaned, article.Laws)
		parsed := Article{Title: article.Title, Original: article.Cleaned}
		extract(&parsed)
		additions := map[int][]string{}
		for _, c := range article.Cases {
			if c.Verified || c.Revision != 1 {
				continue
			}
			at := -1
			for i, item := range parsed.Cases {
				if item.Title == c.Title {
					if at >= 0 {
						at = -1
						break
					}
					at = i
				}
			}
			if at < 0 {
				continue
			}
			if more := missingJoined(parsed.Cases[at].sourceText, c.Laws); len(more) > 0 {
				additions[c.ID] = more
			}
		}
		if len(missing) == 0 && len(additions) == 0 {
			continue
		}
		transaction(func(tx *sql.Tx) {
			var revision int
			check(tx.QueryRow("SELECT revision FROM articles WHERE id=? FOR UPDATE", id).Scan(&revision))
			if revision != article.Revision {
				return
			}
			linkLaws(tx, id, 0, missing)
			for cid, more := range additions {
				if len(rows(tx, "SELECT id FROM cases WHERE id=? AND revision=1 AND verified=0 FOR UPDATE", cid)) == 1 {
					linkLaws(tx, id, cid, more)
				}
			}
		})
		log.Printf("文章 %d 新增 %d 个法条，涉及 %d 个案例", id, len(missing), len(additions))
	}
}

// 仅重拆从未编辑、未审核、未共享，且整篇被当成单条案例的记录。
func resplitGroupedCases() {
	for _, row := range rows(db, "SELECT id FROM articles WHERE status='已入库' AND revision=1 AND reviewed=0 AND cleaned LIKE '%（%）%'") {
		id, e := strconv.Atoi(row["id"])
		check(e)
		a := detail(id)
		if a.Reviewed || a.Revision != 1 || len(a.Cases) != 1 || a.Cases[0].Title != a.Title {
			continue
		}
		old := a.Cases[0]
		if old.Revision != 1 || old.Verified || old.AI || old.Docket != "" || len(subcase.FindAllStringIndex(a.Cleaned, -1)) < 2 {
			continue
		}
		parsed := Article{Title: a.Title, Original: a.Cleaned}
		extract(&parsed)
		if len(parsed.Cases) < 2 {
			continue
		}
		transaction(func(tx *sql.Tx) {
			if len(rows(tx, "SELECT article_id FROM article_case WHERE case_id=? FOR UPDATE", old.ID)) != 1 {
				return
			}
			parsed.Cases[0].ID = old.ID
			parsed.Cases[0].Revision = old.Revision
			a.Cases = parsed.Cases
			save(tx, &a, false)
		})
		log.Printf("文章 %d 拆分为 %d 案", a.ID, len(a.Cases))
	}
}
