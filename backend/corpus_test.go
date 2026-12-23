package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCorpus(t *testing.T) {
	dir := os.Getenv("LAW_ARTICLE_FIXTURES")
	if dir == "" {
		t.Skip("可选，本地真实文章样本")
	}
	files, e := filepath.Glob(filepath.Join(dir, "*.json"))
	check(e)
	if len(files) == 0 {
		t.Fatal("没有文章样本")
	}
	for _, file := range files {
		var a Article
		raw, e := os.ReadFile(file)
		check(e)
		check(json.Unmarshal(raw, &a))
		parsed := Article{Title: a.Title, Original: a.Cleaned}
		extract(&parsed)
		if next := reparseCases(a); next != nil {
			t.Logf("修复 %d → %d 案", a.ID, len(next))
		}
		if len(parsed.Cases) != len(a.Cases) {
			t.Logf("%d 原 %d 案，重新拆分 %d 案", a.ID, len(a.Cases), len(parsed.Cases))
		}
		for i, c := range parsed.Cases {
			if len(parsed.Cases) == len(a.Cases) {
				old := a.Cases[i]
				if c.Court != old.Court {
					t.Logf("%d/%d %s → %s", a.ID, old.ID, old.Court, c.Court)
				}
			} else {
				t.Logf("%d 案 %d %s %s", a.ID, i+1, c.Court, c.Docket)
			}
			if c.sourceText == "" {
				t.Errorf("案例没有对应正文 %d", a.ID)
			}
		}
	}
}
