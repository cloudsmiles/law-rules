package main

import (
	"strings"
	"testing"
)

const docketFixture = "案例一\n甲案\n【典型意义】\n应由最高人民法院审理。\n【案\n\n号\n】\n一审：浙江省温州市中级人民法院（2023）浙03知民初468号\n二审：最高人民法院（2024）最高法知民终896号\n案例二\n乙案\n【案号】\n再审：最高人民法院（2026）最高法民再51号"

func TestDocketFormatting(t *testing.T) {
	a := Article{Title: "典型案例", Original: docketFixture}
	extract(&a)
	if a.Original != docketFixture || strings.Count(a.Cleaned, "【案号】") != 2 || len(a.Cases) != 2 {
		t.Fatal(a)
	}
	_, section, _ := strings.Cut(a.Cleaned, "【案号】\n")
	name, ids := docketRows(section)
	if name != "浙江省温州市中级人民法院" || len(ids) != 2 || ids[1] != "（2024）最高法知民终896号" || a.Cases[0].Court != name || a.Cases[1].Docket != "（2026）最高法民再51号" {
		t.Fatal(a.Cases)
	}
}

func testDocketLookup(t *testing.T) {
	t.Helper()
	a := Article{Title: "典型案例", Original: docketFixture}
	extract(&a)
	a.Cleaned = strings.Replace(a.Cleaned, "【案号】", "【案\n号\n】", 1)
	dispatch("save", Request{Article: a})
	for _, number := range []string{"（2023）浙03知民初468号", "（2024）最高法知民终896号", "(2024)最高法知民终896号"} {
		result := search(Filter{Query: number}).([]map[string]string)
		if len(result) != 1 || result[0]["title"] != a.Cases[0].Title {
			t.Fatal(number, result)
		}
	}
}
