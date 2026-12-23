package main

import (
	"database/sql"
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
	whole := len(a.Cases) == 1 && a.Cases[0].Title == a.Title
	if !whole {
		if len(a.Cases) < 2 {
			return nil
		}
		for _, c := range a.Cases[:len(a.Cases)-1] {
			if strings.TrimSpace(c.Facts) != strings.TrimSpace(c.Title) || c.Docket != "" {
				return nil
			}
		}
	}
	parsed := Article{Title: a.Title, Original: a.Cleaned}
	extract(&parsed)
	next := parsed.Cases
	if len(next) < 2 || !whole && len(next) != len(a.Cases) {
		return nil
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
			a.Cases = next
			save(tx, &a, false)
			log.Printf("重新分案 %d → %d 案", id, len(next))
		})
	}
}
