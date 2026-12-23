package main

import (
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
)

// 密钥只由浏览器保管。公共编辑权限不允许列出、读取明文或改写他人的阅读记录。
type syncEnvelope struct {
	ID        []byte
	Version   uint32
	Data      []byte
	Signature []byte
}

const maxEnvelope = 1 << 20

var newVault sync.Mutex

func (v syncEnvelope) signed() []byte {
	return append([]byte(fmt.Sprintf("law-reader-v1/%d/", v.Version)), v.Data...)
}
func (v syncEnvelope) valid() bool {
	return len(v.ID) == ed25519.PublicKeySize && len(v.Data) >= 40 && len(v.Data) <= maxEnvelope && v.Version > 0 && ed25519.Verify(v.ID, v.signed(), v.Signature)
}
func readVault(id []byte) syncEnvelope {
	v := syncEnvelope{ID: id}
	err := db.QueryRow("SELECT version,envelope,signature FROM personal_vaults WHERE public_id=?", id).Scan(&v.Version, &v.Data, &v.Signature)
	if err != sql.ErrNoRows {
		check(err)
	}
	return v
}
func writeVault(v syncEnvelope) bool {
	require(v.valid(), "无效的同步数据")
	var res sql.Result
	if v.Version == 1 {
		// 单机部署限制匿名创建总量，阻止无限增长。旧设备更新不占新名额。
		newVault.Lock()
		defer newVault.Unlock()
		var n int
		check(db.QueryRow("SELECT COUNT(*) FROM personal_vaults").Scan(&n))
		require(n < 128, "同步空间已满")
		res = exec(db, "INSERT IGNORE INTO personal_vaults(public_id,version,envelope,signature) VALUES(?,?,?,?)", v.ID, v.Version, v.Data, v.Signature)
	} else {
		res = exec(db, "UPDATE personal_vaults SET version=?,envelope=?,signature=? WHERE public_id=? AND version=?", v.Version, v.Data, v.Signature, v.ID, v.Version-1)
	}
	n, e := res.RowsAffected()
	check(e)
	return n == 1
}
func serveSync(w http.ResponseWriter, r *http.Request) {
	var v syncEnvelope
	require(json.NewDecoder(http.MaxBytesReader(w, r.Body, 1500000)).Decode(&v) == nil && len(v.ID) == 32, "同步请求无效或超过限制")
	w.Header().Set("Content-Type", "application/json")
	if len(v.Data) == 0 {
		got := readVault(v.ID)
		if got.Version != 0 && got.Version == v.Version {
			got.Data = nil
			got.Signature = nil
		}
		check(json.NewEncoder(w).Encode(got))
		return
	}
	if !writeVault(v) {
		http.Error(w, "其他设备已更新", http.StatusConflict)
		return
	}
	check(json.NewEncoder(w).Encode(syncEnvelope{Version: v.Version}))
}
