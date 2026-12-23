package main

import (
	"strings"
	"testing"
)

func TestLawEditions(t *testing.T) {
	known := map[string]bool{}
	for _, p := range publications {
		if known[p.key()] {
			t.Fatal("版本键冲突", p.Name)
		}
		known[p.key()] = true
	}
	for raw, want := range map[string]string{"第385条": "第三百八十五条", "第三十八条": "第三十八条", "11、": "第十一条", "14.": "第十四条", "六、": "第六条"} {
		if standardNumber(raw) != want {
			t.Fatal(raw)
		}
	}
	a := Article{Cleaned: "《原名》 （以下简称《意见》） 《其他》（以下简称《意见》）"}
	if aliases(a.Cleaned)["意见"] != "" {
		t.Fatal("歧义简称不展开")
	}
	if standardName("最高人民法院关于适用<中华人民共和国民事诉讼法＞的解释") != standardName("民事诉讼法解释") {
		t.Fatal("全半角不一致")
	}
	if !isPrivateDocument("协议") || isPrivateDocument("合同法") {
		t.Fatal("协议不是法规")
	}
}
func TestCaseFingerprint(t *testing.T) {
	body := strings.Repeat("施工合同签订后发生争议，双方申请调解。", 8)
	first := Article{ID: 1, Title: "典型案例一", Published: "2026-10-10", Cleaned: body}
	other := Article{ID: 2, Title: "另一标题", Published: "2026-11-10", Cleaned: "另一标题\n" + body + "\n来源：转载"}
	if itemKey(&first, Case{}) != itemKey(&other, Case{}) {
		t.Fatal("未折叠相同资料")
	}
	other.Cleaned = body + "赔偿金额为10.5万元。"
	if itemKey(&first, Case{}) == itemKey(&other, Case{}) {
		t.Fatal("误合并结论不同的资料")
	}
	c := Case{ID: 6, Facts: body, Outcome: "支付10.5万元"}
	d := Case{ID: 7, Facts: body, Outcome: "支付105万元"}
	if itemKey(&first, c) == itemKey(&other, d) {
		t.Fatal("金额有差异")
	}
}
func TestSpecialCourt(t *testing.T) {
	for text, want := range map[string]string{
		"安康铁路运输法院一审认为，刘某构成犯罪。西安铁路运输中级法院二审认为，维持判决。": "安康铁路运输法院",
		"广州海事法院经审理认为，本案诉请成立。":                      "广州海事法院",
		"北京知识产权法院一审判决驳回上诉。":                        "北京知识产权法院",
		"海南自由贸易港知识产权法院受理案件。":                       "海南自由贸易港知识产权法院",
		"根据《最高人民法院关于适用某法的解释》办理。":                   "",
		"审理法院判决驳回上诉。某基层人民法院受理。":                    "",
		"当事人向人民法院提出诉讼。":                            "",
		"《中华人民共和国民事诉讼法》规定，人民法院应当受理。":               "",
	} {
		if got := inferredCourt(text); got != want {
			t.Fatalf("%s → %s", text, got)
		}
	}
}
func TestPreferBodyOverIndex(t *testing.T) {
	text := "目录\n【案例209】甲案\n【案例210】乙案\n改革案例第209号\n甲案\n【基本案情】\n" + strings.Repeat("甲案正文", 30) + "\n改革案例第210号\n乙案\n【基本案情】\n" + strings.Repeat("乙案正文", 30)
	a := Article{Revision: 1, Title: "汇编", Cleaned: text, Cases: []Case{{ID: 34, Revision: 1, Title: "汇编"}}}
	cases := reparseCases(a)
	if len(cases) != 2 || cases[0].ID != 34 || strings.Contains(cases[0].sourceText, "乙案") || !strings.Contains(cases[1].Facts, "乙案正文") {
		t.Fatal(cases)
	}
	a.Revision++
	if reparseCases(a) != nil {
		t.Fatal("保留用户修订")
	}
}
