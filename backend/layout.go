package main

import (
	"database/sql"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

func saveLayout(tx *sql.Tx, a *Article) {
	if a.Formatted != "" {
		exec(tx, `INSERT INTO article_layout(article_id,formatted) VALUES(?,?) ON DUPLICATE KEY UPDATE formatted=?`, a.ID, a.Formatted, a.Formatted)
	}
}

var layoutPrefix = regexp.MustCompile(`^(?:#{1,6}|>|-|[0-9]+\.) `)

// 版式只能修饰清洗后仍存在的行，不能把推广或脚本带回正文。
func readingMarkup(fragment, cleaned string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(fragment))
	if err != nil {
		return ""
	}
	doc.Find("script,style,noscript,template").Remove()
	doc.Find("p,div,section,br,li,h1,h2,h3,h4,h5,h6,tr,blockquote").BeforeHtml("\n").AfterHtml("\n")
	doc.Find("strong,b").BeforeHtml("**").AfterHtml("**")
	doc.Find("h1,h2,h3,h4,h5,h6").Each(func(_ int, s *goquery.Selection) {
		level := int(goquery.NodeName(s)[1] - '0')
		s.BeforeHtml(strings.Repeat("#", level) + " ")
	})
	doc.Find("blockquote,li").Each(func(_ int, s *goquery.Selection) {
		prefix := "&gt; "
		if goquery.NodeName(s) == "li" {
			prefix = "- "
			if goquery.NodeName(s.Parent()) == "ol" {
				prefix = strconv.Itoa(s.Index()+1) + ". "
			}
		}
		if p := s.ChildrenFiltered("p"); p.Length() > 0 {
			p.BeforeHtml(prefix)
		} else {
			s.BeforeHtml(prefix)
		}
	})
	doc.Find("tr").Each(func(_ int, row *goquery.Selection) {
		cells := row.ChildrenFiltered("th,td")
		cells.First().PrependHtml("|")
		cells.AppendHtml("|")
	})
	lines := strings.Split(cleaned, "\n")
	pos := 0
	for _, raw := range strings.Split(doc.Text(), "\n") {
		if pos == len(lines) {
			break
		}
		line := strings.TrimSpace(raw)
		plain := strings.ReplaceAll(layoutPrefix.ReplaceAllString(line, ""), "**", "")
		if strings.HasPrefix(plain, "|") {
			plain = strings.ReplaceAll(plain, "|", "")
		}
		if line == lines[pos] || strings.TrimSpace(plain) == lines[pos] {
			lines[pos] = line
			pos++
		}
	}
	return strings.Join(lines, "\n")
}
