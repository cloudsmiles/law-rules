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
	sea := Article{Cleaned: "《中华人民共和国海商法》第一百七十二条第二项规定的财产，同时援引《中华人民共和国海商法》第一百八十一条。"}
	sea.Laws = citations(sea.Cleaned)
	names := readingNames(sea)
	if len(sea.Laws) != 2 || !strings.Contains(names[sea.Laws[0]], "1992") || names[sea.Laws[1]] != "" {
		t.Fatal("两条引文属于不同版本", names)
	}
	if standardName("关于在审判工作中促进提质增效推动实质性化解矛盾纠纷的指导意见") != "最高人民法院关于在审判工作中促进提质增效 推动实质性化解矛盾纠纷的指导意见" {
		t.Fatal("标题中间空格")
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
		"平台服务对象目前限于上海金融法院，其他法院不能直接使用。":             "",
		"上海市第一中级人民法院立案执行后，调查财产。":                   "上海市第一中级人民法院",
		"向广东自由贸易试验区南沙片区人民法院提起诉讼。":                  "广东自由贸易试验区南沙片区人民法院",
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

func TestPairedQuestions(t *testing.T) {
	body := func(s string) string { return strings.Repeat(s+"。", 30) }
	text := "案例选编\n案例一：\n甲的请求如何处理？\n▸\n案例二：乙能否执行？\n02\n衡石观点\n摘要\n03\n结 语\nPart.\n01\n上海金融法院经审理认为，" + body("甲的事实") + "\nPart.\n02\n" + body("乙的事实") + "\nPart.\n01\n" + body("甲的分析") + "\nP22\n02\n" + body("乙的分析")
	a := Article{Title: "专题", Original: text}
	extract(&a)
	if a.Cleaned != text || len(a.Cases) != 2 || a.Cases[0].Court != "上海金融法院" || !strings.Contains(a.Cases[0].sourceText, "甲的分析") || strings.Contains(a.Cases[0].sourceText, "乙的") || !strings.Contains(a.Cases[1].Facts, "乙的事实") {
		t.Fatal("分组评析未与各案对应")
	}
	if pairedCases(strings.Replace(text, "P22\n02", "P22\n04", 1)) != nil {
		t.Fatal("缺少编号不得错配")
	}
}

func TestTocWithNonbreakingSpace(t *testing.T) {
	text := "目 录\n案例一：甲案\n案例二：乙案\n案例一\u00a0 甲案\n一、基本案情\n" + strings.Repeat("甲方事实", 25) + "\n案例二 乙案\n一、基本案情\n" + strings.Repeat("乙方事实", 25)
	a := Article{Revision: 1, Cleaned: text, Cases: []Case{
		{ID: 1, Revision: 1, Title: "案例一：甲案", Facts: "案例一：甲案"},
		{ID: 2, Revision: 1, Title: "案例二：乙案", Facts: "原目录后附的案情"},
		{ID: 3, Revision: 1, Title: "案例二 乙案", Facts: "乙方事实"},
	}}
	fixed := reparseCases(a)
	if len(fixed) != 2 || fixed[0].ID != 1 || fixed[1].ID != 2 || !strings.HasPrefix(fixed[0].Facts, "甲方") {
		t.Fatal("目录去重", fixed)
	}
	a.Cases[2].Title = "其他案例"
	if reparseCases(a) != nil {
		t.Fatal("不同案例不可折叠")
	}
}

func TestReprintCredits(t *testing.T) {
	base := "深圳市人民检察院提起公诉。" + strings.Repeat("论证充分。", 26)
	x := Case{ID: 1, Court: "深圳市中级人民法院", Facts: base, sourceText: "一、基本案情\n" + base + "\n二、诉讼过程\n三、典型意义\n作出判决。"}
	y := Case{ID: 2, Court: x.Court, Facts: "广东省" + base, sourceText: "基本案情\n广东省" + base + "\n诉讼过程\n典型意义\n作出判决。\n来源\n法院\n编辑\n张某\n精彩推荐\n其他推荐\n阅读原文\n图文"}
	if itemKey(&Article{ID: 1}, x) != itemKey(&Article{ID: 2}, y) {
		t.Fatal("同一正文的目录编号与转载尾注")
	}
	y.sourceText += "\n" + strings.Repeat("其他裁判内容", 40)
	if itemKey(&Article{ID: 1}, x) == itemKey(&Article{ID: 2}, y) {
		t.Fatal("不得截掉其他正文")
	}
}
