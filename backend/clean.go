package main

import (
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const cleanVersion = 2

type cleanChange struct {
	ID                  int
	Title, End, Removed string
}

type cleanReport struct {
	Version, Checked, Skipped int
	Token                     string
	Changes                   []cleanChange
}

func cleanAccount(name, token string, apply bool) cleanReport {
	require(slices.Contains(wechatAccounts, name), "请选择公众号")
	p := cleanReport{
		Version: cleanVersion,
		Token:   hash(fmt.Sprint(cleanVersion, name)),
		Changes: []cleanChange{},
	}
	transaction(func(tx *sql.Tx) {
		query := `SELECT a.id,a.revision,a.cleaned,l.formatted,
 (a.reviewed OR j.state<>'已完成' OR (a.revision<>1 AND a.revision<>COALESCE(v.revision,0)) OR EXISTS(
 SELECT 1 FROM article_case ac JOIN cases c ON c.id=ac.case_id WHERE ac.article_id=a.id AND (c.revision<>1 OR c.verified OR c.ai OR EXISTS(SELECT 1 FROM article_case other WHERE other.case_id=c.id AND other.article_id<>a.id)))) protected_row
 FROM wechat_publications w JOIN articles a ON w.article_id=a.id JOIN jobs j ON j.article_id=a.id
 LEFT JOIN cleaning_versions v ON v.article_id=a.id LEFT JOIN article_layout l ON l.article_id=a.id
 WHERE w.account=? AND a.source_id=1 AND a.status='已入库' ORDER BY a.id`
		if apply {
			query += " FOR UPDATE"
		}
		for _, r := range rows(tx, query, name) {
			p.Checked++
			lines := strings.Split(r["cleaned"], "\n")
			layout := strings.Split(r["formatted"], "\n")
			if r["protected_row"] != "0" || (r["formatted"] != "" && len(layout) != len(lines)) {
				p.Skipped++
				continue
			}
			kept := trimAccountFooter(name, lines)
			if len(kept) == len(lines) {
				continue
			}
			id, err := strconv.Atoi(r["id"])
			check(err)
			a := detailTx(tx, id)
			a.Cleaned = strings.Join(kept, "\n")
			tail := strings.TrimPrefix(r["cleaned"], a.Cleaned)
			end := []rune(a.Cleaned)
			p.Changes = append(p.Changes, cleanChange{
				ID:      id,
				Title:   a.Title,
				End:     string(end[max(0, len(end)-60):]),
				Removed: tail,
			})
			p.Token = hash(fmt.Sprint(p.Token, ":", id, ":", a.Revision, ":", hash(a.Cleaned), hash(tail)))
			if !apply {
				continue
			}
			if a.Formatted != "" {
				a.Formatted = strings.Join(layout[:len(kept)], "\n")
				saveLayout(tx, &a)
			}
			for i := range a.Cases {
				repairCaseTail(tx, &a.Cases[i], tail)
			}
			exec(tx, "UPDATE articles SET cleaned=?,revision=revision+1 WHERE id=?", a.Cleaned, id)
			exec(tx, `INSERT INTO cleaning_versions(article_id,revision,version) VALUES(?,?,?) ON DUPLICATE KEY UPDATE revision=?,version=?`, id, a.Revision+1, cleanVersion, a.Revision+1, cleanVersion)
			indexArticle(tx, &a, false)
		}
		require(!apply || token == p.Token, "文章已变化，请重新预览")
	})
	return p
}
