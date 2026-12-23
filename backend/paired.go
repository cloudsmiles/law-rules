package main

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// 仅在两个分组都能按相同顺序、数量对应目录的情况下合并案情与评析。
// 文章的原文和阅读版仍保留各段原来的位置。
var questionHeading = regexp.MustCompile("^案例([一二三四五六七八九])[:：](.*)$")
var partMarker = regexp.MustCompile("^(?:Part[.．]?|P[0-9]+)$")

func pairedCases(text string) []Case {
	if !strings.Contains(text, "案例选编\n") || !strings.Contains(text, "衡石观点\n") || !strings.Contains(text, "Part.") {
		return nil
	}
	lines := strings.Split(text, "\n")
	titles := []string{}
	const nums = "一二三四五六七八九"
	var starts []int
	for i, line := range lines {
		if len(starts) == 0 {
			if m := questionHeading.FindStringSubmatch(line); m != nil {
				if len(titles) >= 9 || m[1] != string([]rune(nums)[len(titles)]) {
					return nil
				}
				if strings.TrimSpace(m[2]) == "" && i+1 < len(lines) {
					line += lines[i+1]
				}
				if !strings.HasSuffix(strings.TrimSpace(line), "？") || len([]rune(line)) > 220 {
					return nil
				}
				titles = append(titles, line)
			}
		}
		if i > 0 && len(line) == 2 && line[0] == '0' && line[1] > '0' && line[1] <= '9' && partMarker.MatchString(lines[i-1]) {
			if len(titles) < 2 || int(line[1]-'0') != len(starts)%len(titles)+1 {
				return nil
			}
			starts = append(starts, i)
		}
	}
	n := len(titles)
	if n < 2 || len(starts) != 2*n {
		return nil
	}
	segment := func(i int) string {
		end := len(lines)
		if i+1 < len(starts) {
			end = starts[i+1] - 1
		}
		if end <= starts[i]+1 {
			return ""
		}
		return strings.Join(lines[starts[i]+1:end], "\n")
	}
	out := make([]Case, n)
	for i, title := range titles {
		facts, analysis := segment(i), segment(i+n)
		if len([]rune(facts)) < 60 || len([]rune(analysis)) < 60 {
			return nil
		}
		body := "【基本案情】\n" + facts + "\n【衡石观点】\n" + analysis
		out[i] = Case{Title: title, Facts: facts, Court: inferredCourt(facts), Docket: docket.FindString(facts), Laws: citations(body), sourceText: title + "\n" + body}
	}
	return out
}
func sameHeading(a, b string) bool {
	canon := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) || strings.ContainsRune("·：:", r) {
				return -1
			}
			return r
		}, s)
	}
	return canon(a) == canon(b)
}

func visibleDetail(id int) Article {
	a := detail(id)
	if parts := pairedCases(a.Cleaned); len(parts) > 0 && len(parts) == len(a.Cases) {
		for i, c := range a.Cases {
			if sameHeading(c.Title, parts[i].Title) && c.Facts == parts[i].Facts {
				a.Cases[i].ReadingPart = strings.TrimPrefix(parts[i].sourceText, parts[i].Title+"\n")
			}
		}
	}
	for _, row := range rows(db, "SELECT old_case_id,case_id FROM legacy_case_links WHERE article_id=?", id) {
		old, e := strconv.Atoi(row["old_case_id"])
		check(e)
		target, e := strconv.Atoi(row["case_id"])
		check(e)
		if a.CaseAliases == nil {
			a.CaseAliases = map[int]int{}
		}
		a.CaseAliases[old] = target
	}
	return a
}
