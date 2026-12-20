package store

import (
	"path/filepath"
	"testing"
	"time"
)

// 3.5.36 P0：速度证据来自既有 proxy_speed 批量查询——同 kind、16MiB 门槛、
// 7 天有效期、最近至多 5 条的中位数；样本条数与中位值均回填到 sampleStat。
func TestSpeedRecentMedianAndCountFromProxySpeedBatch(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatalf("打开库: %v", err)
	}
	defer st.Close()
	id, err := st.AddSource(Source{BaseURL: "https://p0.example", Name: "p0", DockerCap: 1, GithubCap: 1, Status: "usable", Enabled: true})
	if err != nil {
		t.Fatalf("加源: %v", err)
	}
	db := st.DB()
	now := time.Now().Unix()
	// 5 条新鲜 docker 样本，速度 500/1000/2000/3000/4000 KB/s。
	for i, spd := range []int64{500, 1000, 2000, 3000, 4000} {
		ts := now - int64(5-i)
		if _, err := db.Exec(`INSERT INTO proxy_speed(source_id, kind, ts, bytes, ms) VALUES(?,?,?,?,?)`,
			id, "docker", ts, int64(16<<20), int64(16<<20)/spd); err != nil {
			t.Fatalf("插样本: %v", err)
		}
	}
	// 过期样本、小字节样本、其他 kind 样本都必须被排除。
	if _, err := db.Exec(`INSERT INTO proxy_speed(source_id, kind, ts, bytes, ms) VALUES(?,?,?,?,?)`,
		id, "docker", now-8*24*3600, int64(16<<20), 1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO proxy_speed(source_id, kind, ts, bytes, ms) VALUES(?,?,?,?,?)`,
		id, "docker", now-1, int64(16<<20)-1, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO proxy_speed(source_id, kind, ts, bytes, ms) VALUES(?,?,?,?,?)`,
		id, "github", now-1, int64(16<<20), 1); err != nil {
		t.Fatal(err)
	}

	stats, err := st.sampleStatsBatch([]SourceStat{{ID: id}}, "docker")
	if err != nil {
		t.Fatalf("批量统计: %v", err)
	}
	got := stats[id]
	if got.spdN != 5 {
		t.Fatalf("新鲜完整样本条数 want=5 got=%d", got.spdN)
	}
	if got.spdMed != 2000 {
		t.Fatalf("最近 5 条中位速度 want=2000 got=%d", got.spdMed)
	}
}
