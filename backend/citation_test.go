package main

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

const chain = "《中华人民共和国刑法》第三百八十三条、第三百八十五条、第三百八十六条"

func TestJoinedReferences(t *testing.T) {
	want := []string{"《中华人民共和国刑法》第三百八十三条", "《中华人民共和国刑法》第三百八十五条", "《中华人民共和国刑法》第三百八十六条"}
	if got := citations(chain + "。第十条。" + chain); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	if got := missingJoined(chain, want[:1]); !reflect.DeepEqual(got, want[1:]) {
		t.Fatal(got)
	}
	if got := missingJoined(chain, want); len(got) > 0 {
		t.Fatal(got)
	}
	mixed := citations("《甲》第十条第一款、 第十一条之一及第十二条，《乙》第二条。第三条")
	if !reflect.DeepEqual(mixed, []string{"《甲》第十条", "《甲》第十一条之一", "《甲》第十二条", "《乙》第二条"}) {
		t.Fatal(mixed)
	}
}
func TestGroupedCases(t *testing.T) {
	a := Article{Title: "典型案例", Original: "目录\n（一）甲某被追责案例\n（二）乙某被追责案例\n一、追责典型案例\n（一）甲某被追责案例\n【基本情况】\n甲案\n【处理结果】\n甲处理\n【典型意义】\n意义\n二、保护典型案\n例\n（一）丙某被保护案例\n【基本情况】\n丙案\n【处理结果】\n丙处理"}
	extract(&a)
	if len(a.Cases) != 2 || a.Cases[0].Outcome != "甲处理" || a.Cases[1].Facts != "丙案" || strings.Contains(a.Cases[0].sourceText, "保护") {
		t.Fatal(a.Cases)
	}
}
func TestLocalGroupedArticle(t *testing.T) {
	path := os.Getenv("GROUPED_ARTICLE")
	if path == "" {
		t.Skip("未指定本地文章样本")
	}
	b, e := os.ReadFile(path)
	check(e)
	var a Article
	check(json.Unmarshal(b, &a))
	extract(&a)
	if len(a.Cases) != 6 {
		t.Fatal(len(a.Cases))
	}
	for _, c := range a.Cases {
		t.Log(c.Title, len([]rune(c.Facts)), len([]rune(c.Outcome)))
		if c.Facts == "" || c.Outcome == "" || !strings.Contains(c.sourceText, "【典型意义】") || strings.Contains(c.sourceText, "二、保护依法履职") {
			t.Fatal(c.Title)
		}
	}
}
