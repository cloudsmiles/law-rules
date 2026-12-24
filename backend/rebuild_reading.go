package main

import (
	"database/sql"
	"log"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

var legalSection = regexp.MustCompile(`^(基本案情|案情简介|案件详情|争议焦点|法院认为|裁判理由|裁判结果|裁判要旨|典型意义|法官说法|法条链接|相关法条|案情回顾|法官释法|案情介绍|审理情况|法律依据)[：:]?$`)

func rebuildReading(a *Article) bool {
	if a.Revision != 1 || a.Reviewed || a.Cleaned == "" {
		return false
	}
	previous := a.Cleaned
	priorLayout := a.Formatted
	a.Cleaned = strings.Join(trimWechatFooter(strings.Split(previous, "\n")), "\n")
	if a.Structure != "" {
		a.Formatted = readingMarkup(a.Structure, a.Cleaned)
	} else if a.Formatted == "" {
		lines := strings.Split(a.Cleaned, "\n")
		for i, line := range lines {
			if legalSection.MatchString(line) {
				lines[i] = "## " + line
			}
		}
		if layout := strings.Join(lines, "\n"); layout != a.Cleaned {
			a.Formatted = layout
		}
	}
	return previous != a.Cleaned || priorLayout != a.Formatted
}

// 只移除与文章尾注完全相同的后缀，保留已有分案与法条关联。
func repairCaseTail(tx *sql.Tx, c *Case, tail string) bool {
	if tail == "" || c.Revision != 1 || c.Verified || c.AI {
		return false
	}
	changed := false
	for _, field := range []*string{&c.Facts, &c.Holding, &c.Focus, &c.Reasoning, &c.Outcome} {
		if strings.HasSuffix(*field, tail) {
			*field = strings.TrimSuffix(*field, tail)
			changed = true
		}
	}
	if !changed {
		return false
	}
	result := exec(tx, `UPDATE cases SET facts=?,holding=?,focus=?,reasoning=?,outcome=?,revision=revision+1
 WHERE id=? AND revision=1 AND verified=0 AND ai=0 AND (SELECT COUNT(*) FROM article_case WHERE case_id=?)=1`, c.Facts, c.Holding, c.Focus, c.Reasoning, c.Outcome, c.ID, c.ID)
	n, err := result.RowsAffected()
	check(err)
	require(n == 1, "案例已变更或被多篇文章共享，回滚重建")
	return true
}

func rebuildWechat(apply bool) {
	candidates := rows(db, `SELECT a.id FROM articles a WHERE a.source_id=1 AND a.status='已入库' AND a.revision=1 AND a.reviewed=0
 AND EXISTS(SELECT 1 FROM jobs j WHERE j.article_id=a.id AND j.state='已完成')
 AND NOT EXISTS(SELECT 1 FROM article_case ac JOIN cases c ON c.id=ac.case_id WHERE ac.article_id=a.id AND
 (c.revision<>1 OR c.verified OR c.ai OR EXISTS(SELECT 1 FROM article_case other WHERE other.case_id=c.id AND other.article_id<>a.id))) ORDER BY a.id`)
	changed, trimmed, cases := 0, 0, 0
	tx, err := db.Begin()
	check(err)
	defer tx.Rollback()
	for _, row := range candidates {
		id, err := strconv.Atoi(row["id"])
		check(err)
		a := detail(id)
		for _, raw := range rows(db, "SELECT html FROM captures WHERE article_id=? AND LENGTH(html)>0 ORDER BY id DESC LIMIT 1", id) {
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw["html"]))
			check(err)
			a.Structure, _ = doc.Find("#js_content").Html()
		}
		previous := a.Cleaned
		if !rebuildReading(&a) {
			continue
		}
		changed++
		tail := strings.TrimPrefix(previous, a.Cleaned)
		if tail != "" {
			trimmed++
		}
		if !apply {
			continue
		}
		result := exec(tx, "UPDATE articles SET cleaned=?,revision=revision+1 WHERE id=? AND revision=1 AND reviewed=0 AND cleaned=?", a.Cleaned, id, previous)
		n, err := result.RowsAffected()
		check(err)
		require(n == 1, "文章已修改，回滚重建")
		saveLayout(tx, &a)
		for i := range a.Cases {
			if repairCaseTail(tx, &a.Cases[i], tail) {
				cases++
			}
		}
		indexArticle(tx, &a, false)
	}
	if apply {
		check(tx.Commit())
	}
	log.Printf("apply=%t 候选=%d 变化=%d 尾注=%d 案例修正=%d", apply, len(candidates), changed, trimmed, cases)
}
