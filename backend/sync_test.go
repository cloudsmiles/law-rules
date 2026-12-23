package main

import (
	"crypto/ed25519"
	"net/http/httptest"
	"os"
	process "os/exec"
	"strings"
	"testing"
)

func TestVaultSignatures(t *testing.T) {
	pub, priv, e := ed25519.GenerateKey(nil)
	check(e)
	v := syncEnvelope{ID: pub, Version: 1, Data: make([]byte, 64)}
	v.Signature = ed25519.Sign(priv, v.signed())
	if !v.valid() {
		t.Fatal("有效签名被拒绝")
	}
	v.Version++
	if v.valid() {
		t.Fatal("不应接受过期签名")
	}
}
func TestDeviceSync(t *testing.T) {
	dsn := os.Getenv("SYNC_TEST_DSN")
	if dsn == "" {
		t.Skip("需要专用测试库与前端依赖")
	}
	if !strings.Contains(dsn, "/law_jobs_test_") {
		t.Fatal("仅限测试库")
	}
	initDB(dsn)
	defer db.Close()
	t.Setenv("LAW_PUBLIC_ACCESS", "1")
	site := httptest.NewServer(handler("isolated"))
	defer site.Close()
	cmd := process.Command("node", "--test", "../frontend/sync.test.js")
	cmd.Env = append(os.Environ(), "SYNC_TEST_URL="+site.URL)
	out, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatal(e, string(out))
	}
	t.Log(string(out))
	if len(rows(db, "SELECT version FROM personal_vaults WHERE version>=3 AND LOCATE(?,envelope)=0", "私人笔记")) != 1 {
		t.Fatal("版本更新或加密存储失败")
	}
}
