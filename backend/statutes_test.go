package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStatuteBoundaries(t *testing.T) {
	src := publication{anchor: "测试法", Total: 3, last: "第二条", tail: 2}
	raw := "<div>测试法</div><p>第一章 范围</p><p>第一条 甲</p><p>第一条之一 乙</p><p>第二章 附则</p><p>第二条 丙</p><p>丁</p><p>网页底部</p>"
	got, e := parseStatute(raw, src)
	if e != nil || got[1].No != "第一条之一" || got[2].Body != "丙\n丁" || got[2].Headings[0] != "第二章 附则" {
		t.Fatal(got, e)
	}
	if _, e := parseStatute(strings.Replace(raw, "第一条之一", "第一条", 1), src); e == nil {
		t.Fatal("重复条目")
	}
	if _, e := parseStatute(strings.Replace(raw, "第一条之一", "", 1), src); e == nil {
		t.Fatal("条文缺失")
	}
}
func TestStatuteSources(t *testing.T) {
	dir := os.Getenv("STATUTE_FIXTURES")
	if dir == "" {
		t.Skip("可选，本地官方网页样本")
	}
	for _, src := range publications {
		b, e := os.ReadFile(filepath.Join(dir, src.Name+".html"))
		if e != nil {
			t.Error(e)
			continue
		}
		list, e := parseStatute(string(b), src)
		if e != nil {
			t.Error(src.Name, e)
			continue
		}
		headings := 0
		for _, c := range list {
			headings += len(c.Headings)
			if len(c.Body) > 16000 || strings.Contains(c.Body, "扫一扫") {
				t.Error(src.Name, c.No)
			}
		}
		t.Log(src.Name, len(list), headings, list[0].Headings, list[len(list)-1].No)
	}
}

func TestStatuteOrderAndAppendix(t *testing.T) {
	src := publication{anchor: "测试", Total: 4, last: "第四条", tail: 1}
	raw := "<div>测试</div><p>第一条 甲</p><p>第二条 乙</p><p>第三条 丙</p><p>附　　则</p><p>第四条 丁</p>"
	list, e := parseStatute(raw, src)
	if e != nil || list[2].Body != "丙" || len(list[3].Headings) != 1 || list[3].Headings[0] != "附则" {
		t.Fatal(list, e)
	}
	shuffled := strings.NewReplacer("第二条", "第三条", "第三条", "第二条").Replace(raw)
	if _, e := parseStatute(shuffled, src); e == nil {
		t.Fatal("未拦截等长错序")
	}
}
