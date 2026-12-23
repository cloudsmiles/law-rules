package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	process "os/exec"
	"path/filepath"
	"runtime"
	"time"
)

func reprintWorker(addr string) {
	for {
		safe(func() { checkReprints(func() (string, error) { return runReprintCommand(addr) }) })
		time.Sleep(time.Minute)
	}
}

// 仅使用服务同目录的专用工具。它只向已经监听的本机 API 写入，不继承数据库密码。
func runReprintCommand(addr string) (string, error) {
	path, e := os.Executable()
	if e != nil {
		return "", e
	}
	name := "wechat-reprint"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	command := process.CommandContext(ctx, filepath.Join(filepath.Dir(path), name), "-discover", "-save")
	command.Env = []string{"ADMIN_PASSWORD=" + os.Getenv("ADMIN_PASSWORD")}
	if addr == ":8080" {
		command.Env = append(command.Env, "REPRINT_API_PORT=8080")
	}
	for _, k := range []string{"SystemRoot", "TEMP", "TMP", "TZ", "HTTPS_PROXY", "NO_PROXY"} {
		if v := os.Getenv(k); v != "" {
			command.Env = append(command.Env, k+"="+v)
		}
	}
	output, err := command.Output()
	var result struct {
		Message string
		Failed  int
	}
	lines := bytes.Split(bytes.TrimSpace(output), []byte("\n"))
	if json.Unmarshal(lines[len(lines)-1], &result) != nil || result.Message == "" {
		return "", fmt.Errorf("转载列表检查未完成，请检查网络和采集工具")
	}
	if err != nil || result.Failed > 0 {
		return "", fmt.Errorf("%s", result.Message)
	}
	return result.Message, nil
}

func checkReprints(run func() (string, error)) {
	r := exec(db, `UPDATE discovery d JOIN sources s ON s.id=d.source_id
 SET d.due=NOW()+INTERVAL 1 HOUR,d.message='正在检查公开转载'
 WHERE s.id=3 AND s.enabled AND (d.due IS NULL OR d.due<=NOW())`)
	if n, _ := r.RowsAffected(); n == 0 {
		return
	}
	message, e := run()
	if e != nil {
		exec(db, `UPDATE sources s JOIN discovery d ON s.id=d.source_id SET
  d.checked=NOW(),d.message=?,s.failure='转载检查失败',s.enabled=IF(s.failures>=2,0,s.enabled),s.failures=s.failures+1 WHERE s.id=3`, e.Error())
		return
	}
	exec(db, `UPDATE sources s JOIN discovery d ON s.id=d.source_id SET
 d.checked=NOW(),d.message=?,s.failure='',s.failures=0 WHERE s.id=3`, message)
}
