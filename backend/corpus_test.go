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

func TestCourtFixtures(t *testing.T) {
	dir := os.Getenv("LAW_COURT_FIXTURES")
	if dir == "" {
		t.Skip("可选，最高法官网页面样本")
	}
	files, err := filepath.Glob(filepath.Join(dir, "doc*.html"))
	if err != nil || len(files) == 0 {
		t.Fatal("未找到官网样本", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		a, reason := parseCourt(string(raw))
		if reason != "" {
			t.Error(file, reason)
			continue
		}
		short := 0
		for _, c := range a.Cases {
			if len([]rune(c.sourceText)) < 65 {
				short++
			}
		}
		t.Logf("%s %d 案，%d 个短片段，%d 处引用", filepath.Base(file), len(a.Cases), short, len(a.Laws))
	}
}
