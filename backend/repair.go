package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"strconv"
	"strings"
)

// 旧版可能把整篇存为一案，或将目录逐项存为案例。
// 只迁移可明确还原的机器提取结果。同案号归还原 ID，避免破坏现有阅读链接。
func reparseCases(a Article) []Case {
	if a.Revision != 1 || a.Reviewed || len(a.Cases) == 0 {
		return nil
	}
	for _, old := range a.Cases {
		if old.Revision != 1 || old.Verified || old.AI {
			return nil
		}
	}
	// 旧版将问题目录当成正文，把两组内容都归给了最后一案。
	if next := pairedCases(a.Cleaned); len(next) > 0 {
		if len(next) != len(a.Cases) {
			return nil
		}
		for i, old := range a.Cases {
			if !sameHeading(old.Title, next[i].Title) {
				return nil
			}
			if i+1 < len(next) && !sameHeading(strings.TrimSuffix(strings.TrimSpace(old.Facts), "▸"), old.Title) {
				return nil
			}
			if old.Docket != "" && old.Docket != next[i].Docket && (i+1 < len(next) || !strings.Contains(old.Facts, old.Docket)) {
				return nil
			}
			next[i].ID, next[i].Revision = old.ID, old.Revision
		}
		return next
	}
	whole := len(a.Cases) == 1 && a.Cases[0].Title == a.Title
	if !whole {
		if len(a.Cases) < 2 {
			return nil
		}
	}
	parsed := Article{Title: a.Title, Original: a.Cleaned}
	extract(&parsed)
	next := parsed.Cases
	// 少数旧目录末行与正文末案被重复录入。仅在全套标题逐项相同且末案重复时合并。
	if !whole && len(next) >= 2 && len(next)+1 == len(a.Cases) {
		last := a.Cases[len(next)]
		if !sameHeading(last.Title, next[len(next)-1].Title) || last.Docket != "" {
			return nil
		}
		for i, c := range next {
			if !sameHeading(c.Title, a.Cases[i].Title) || a.Cases[i].Docket != "" {
				return nil
			}
		}
		a.Cases = a.Cases[:len(next)]
	}
	if len(next) < 2 || !whole && len(next) != len(a.Cases) {
		return nil
	}
	if !whole {
		for _, c := range a.Cases[:len(a.Cases)-1] {
			if strings.TrimSpace(c.Facts) != strings.TrimSpace(c.Title) || c.Docket != "" {
				return nil
			}
		}
	}
	for _, c := range next {
		if strings.TrimSpace(c.sourceText) == c.Title || len([]rune(c.sourceText)) < 60 {
			return nil
		}
	}
	for i, old := range a.Cases {
		dest := i
		if old.Docket != "" {
			dest = -1
			for k, c := range next {
				if c.Docket == old.Docket {
					if dest >= 0 {
						return nil
					}
					dest = k
				}
			}
			if dest < 0 || !whole && dest != i {
				return nil
			}
		}
		next[dest].ID = old.ID
		next[dest].Revision = old.Revision
	}
	return next
}

func repairCompilations() {
	for _, r := range rows(db, "SELECT a.id FROM articles a JOIN jobs j ON j.article_id=a.id WHERE a.status='已入库' AND a.revision=1 AND a.reviewed=0 AND j.state='已完成'") {
		id, err := strconv.Atoi(r["id"])
		check(err)
		a := detail(id)
		next := reparseCases(a)
		if next == nil {
			continue
		}
		transaction(func(tx *sql.Tx) {
			for _, old := range a.Cases {
				if len(rows(tx, "SELECT article_id FROM article_case WHERE case_id=? FOR UPDATE", old.ID)) != 1 {
					return
				}
			}
			for _, c := range next {
				if c.Docket != "" && c.ID == 0 && len(rows(tx, "SELECT id FROM cases WHERE docket=? FOR UPDATE", c.Docket)) != 0 {
					return
				}
			}
			if len(next)+1 == len(a.Cases) {
				old := a.Cases[len(next)]
				prior, e := json.Marshal(old)
				check(e)
				exec(tx, "INSERT INTO legacy_case_links(article_id,old_case_id,case_id,prior_record) VALUES(?,?,?,?)", a.ID, old.ID, next[len(next)-1].ID, prior)
			}
			a.Cases = next
			save(tx, &a, false)
			log.Printf("重新分案 %d → %d 案", id, len(next))
		})
	}
}
