package main

import (
	"database/sql"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// 只展开本篇明示且含义唯一的简称。“意见”等名称不能在不同文章之间共用。
var shortTitle = regexp.MustCompile(`《([^《》\n]{1,200})》[\s　 ]*[（(]以下简?称[\s　 ]*《([^《》\n]+)》[）)]`)
var decimalNumber = regexp.MustCompile(`[0-9]+`)

var legalBrackets = strings.NewReplacer("(", "（", ")", "）", "＜", "〈", "＞", "〉", "<", "〈", ">", "〉")

func aliases(text string) map[string]string {
	text = legalBrackets.Replace(text)
	out := map[string]string{}
	for _, match := range shortTitle.FindAllStringSubmatch(text, -1) {
		if previous, ok := out[match[2]]; ok && previous != match[1] {
			out[match[2]] = ""
			continue
		}
		out[match[2]] = match[1]
	}
	// 同一篇文章明确引用劳动争议解释（二）时，限定在竞业限制语境内处理连用简称。
	const base = "最高人民法院关于审理劳动争议案件适用法律问题的解释"
	if strings.Contains(text, "竞业限制") && strings.Contains(text, "《劳动合同法》") && out["司法解释（二）"] == base+"（二）" && strings.Count(text, "适用法律问题的解释") == strings.Count(text, base) {
		if _, ok := out["司法解释（一）"]; !ok {
			out["司法解释（一）"] = base + "（一）"
		}
		if _, ok := out["解释（二）"]; !ok {
			out["解释（二）"] = base + "（二）"
		}
	}
	return out
}

// 同一篇案例可以同时引用两个版本。只有条号和已核对的引文相符时才指定历史版本。
func citationName(text string, names map[string]string, m []string) string {
	name := standardName(first(names[legalBrackets.Replace(m[1])], m[1]))
	switch name {
	case "中华人民共和国律师法":
		if standardNumber(m[2]) == "第三十六条" && strings.Contains(text, "律师担任诉讼代理人或者辩护人的，其辩论或者辩护的权利依法受到保障") {
			return name + "（2017年修正）"
		}
	case "中华人民共和国海商法":
		if standardNumber(m[2]) == "第一百七十二条" && strings.Contains(text, m[0]+"第二项规定的财产") {
			return name + "（1992年通过）"
		}
	}
	return name
}

var titleAliases = map[string]string{
	"民事诉讼法解释":   "最高人民法院关于适用〈中华人民共和国民事诉讼法〉的解释",
	"民事诉讼法司法解释": "最高人民法院关于适用〈中华人民共和国民事诉讼法〉的解释",
	"行政诉讼法司法解释": "最高人民法院关于适用〈中华人民共和国行政诉讼法〉的解释",
	"民间借贷司法解释":  "最高人民法院关于审理民间借贷案件适用法律若干问题的规定",
	"纽约公约":      "承认及执行外国仲裁裁决公约",
}

func standardName(name string) string {
	name = legalBrackets.Replace(strings.TrimSpace(name))
	if title := titleAliases[name]; title != "" {
		return title
	}
	clean := strings.Join(strings.Fields(name), "")
	for _, p := range publications {
		stored := p.Name
		if strings.ContainsAny(stored, " 　 \t\n") {
			stored = strings.Join(strings.Fields(stored), "")
		}
		if stored == clean || stored == "中华人民共和国"+clean || strings.HasPrefix(clean, "关于") && stored == "最高人民法院"+clean {
			return p.Name
		}
	}
	return name
}
func standardNumber(no string) string {
	if decimalItem.MatchString(no) {
		no = "第" + strings.TrimRight(no, ".、．") + "条"
	}
	if strings.HasSuffix(no, "、") {
		no = "第" + strings.TrimSuffix(no, "、") + "条"
	}
	return decimalNumber.ReplaceAllStringFunc(no, func(s string) string {
		if n, e := strconv.Atoi(s); e == nil && n > 0 && n < 10000 {
			return ordinal(n)
		}
		return s
	})
}

func isPrivateDocument(name string) bool {
	switch strings.TrimSpace(name) {
	case "自愿离婚协议书":
		return true
	case "协议", "协议书", "合同", "补充协议", "合作协议", "买卖合同", "租赁合同", "房屋租赁合同", "劳动合同", "借款合同", "服务合同", "承诺书", "调解协议", "调解协议书", "公司章程", "章程", "和解协议", "离婚协议", "离婚协议书", "施工合同", "保险合同", "用户协议", "商品房买卖合同", "委托合同", "股权转让协议", "担保合同", "合伙协议", "调解书", "判决书":
		return true
	}
	return false
}

func readingNames(a Article) map[string]string {
	if len(a.Laws) == 0 {
		return nil
	}
	result := map[string]string{}
	names := aliases(a.Cleaned)
	for _, ref := range a.Laws {
		if m := law.FindStringSubmatch(ref); m != nil {
			name := citationName(a.Cleaned, names, m)
			if name != m[1] {
				result[m[0]] = name
			}
		}
	}
	return result
}
func indexCitations(tx *sql.Tx, a *Article) {
	names := aliases(a.Cleaned)
	type label struct{ law, no, raw string }
	parse := func(list []string) []label {
		out := []label{}
		for _, line := range list {
			for _, s := range citations(line) {
				m := law.FindStringSubmatch(s)
				full := first(names[legalBrackets.Replace(m[1])], m[1])
				if !isPrivateDocument(full) {
					out = append(out, label{citationName(a.Cleaned, names, m), standardNumber(m[2]), m[1]})
				}
			}
		}
		return out
	}
	insertRef := func(cid int, ref label) {
		require(len([]rune(ref.no)) <= 50, "条号过长")
		exec(tx, "INSERT IGNORE INTO reading_citations(article_id,case_id,law,num,label) VALUES(?,?,?,?,?)", a.ID, cid, ref.law, ref.no, ref.raw)
	}
	linked := map[[2]string]bool{}
	for _, c := range a.Cases {
		for _, ref := range parse(c.Laws) {
			insertRef(c.ID, ref)
			linked[[2]string{ref.law, ref.no}] = true
		}
	}
	for _, ref := range parse(a.Laws) {
		if linked[[2]string{ref.law, ref.no}] {
			continue
		}
		if len(a.Cases) == 0 {
			insertRef(0, ref)
		}
		// 只有未拆分法条且没有分案归属时才沿用原来的整篇回退。
		for _, c := range a.Cases {
			insertRef(c.ID, ref)
		}
	}
}

type refGap struct {
	Name, Number, Reason, Title string
	Article, Case, Count        int
}
type coverage struct {
	Total int
	Gaps  []refGap
}
type clauseSet struct {
	stamp   string
	numbers map[string]bool
}

var knownClauses sync.Map

func availableClauses(book statuteBook) map[string]bool {
	if book.Downloaded == "" {
		return nil
	}
	key := book.key()
	if value, ok := knownClauses.Load(key); ok && value.(clauseSet).stamp == book.Downloaded {
		return value.(clauseSet).numbers
	}
	var data []byte
	check(db.QueryRow("SELECT content FROM statute_cache WHERE cache_key=?", key).Scan(&data))
	var nos []struct{ No string }
	check(json.Unmarshal(data, &nos))
	set := make(map[string]bool, len(nos))
	for _, c := range nos {
		set[standardNumber(c.No)] = true
	}
	knownClauses.Store(key, clauseSet{book.Downloaded, set})
	return set
}
func citationCoverage() coverage {
	result := coverage{Gaps: []refGap{}}
	books := map[string]statuteBook{}
	for _, b := range catalogue() {
		books[b.Name] = b
	}
	for _, r := range rows(db, `SELECT x.law,x.num,x.n,x.aid,a.title,
 (SELECT MIN(c.case_id) FROM reading_citations c WHERE c.article_id=x.aid AND c.law=x.law AND c.num=x.num) cid
 FROM (SELECT law,num,COUNT(DISTINCT article_id) n,MAX(article_id) aid
 FROM reading_citations GROUP BY law,num) x JOIN articles a ON a.id=x.aid ORDER BY x.n DESC,x.law,x.num`) {
		result.Total++
		name, no := r["law"], r["num"]
		book, ok := books[name]
		reason := "尚未收录"
		if ok {
			if book.Downloaded == "" {
				reason = "等待下载"
			} else if availableClauses(book)[no] {
				continue
			} else {
				reason = "本版本未找到条号"
			}
		}
		aid, _ := strconv.Atoi(r["aid"])
		cid, _ := strconv.Atoi(r["cid"])
		n, _ := strconv.Atoi(r["n"])
		result.Gaps = append(result.Gaps, refGap{name, no, reason, r["title"], aid, cid, n})
	}
	return result
}
