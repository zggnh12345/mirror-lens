package store

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func newPruneStore(t *testing.T, now time.Time) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "prune.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	st.SetClock(func() time.Time { return now })
	return st
}

func insertEvent(t *testing.T, st *Store, kind string, ts int64, code int) {
	t.Helper()
	if _, err := st.db.Exec(`INSERT INTO source_events(source_id,kind,ts,ok,neutral,ms,code) VALUES(1,?,?,1,0,1,?)`, kind, ts, code); err != nil {
		t.Fatalf("seed source_events: %v", err)
	}
}

func countEvents(t *testing.T, st *Store, kind string) int {
	t.Helper()
	var n int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM source_events WHERE kind=?`, kind).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPruneSourceEvents7DayBoundary(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	st := newPruneStore(t, now)
	cut := now.AddDate(0, 0, -7).Unix()
	insertEvent(t, st, "old", cut-1, 200)
	insertEvent(t, st, "keep", cut+1, 200)
	if err := st.PruneSourceEvents(); err != nil {
		t.Fatalf("prune: %v", err)
	}
	if countEvents(t, st, "old") != 0 {
		t.Fatal("cutoff 之前的行应被删除")
	}
	if countEvents(t, st, "keep") != 1 {
		t.Fatal("cutoff 之后的行应保留")
	}
}

func TestPruneSourceEventsIdempotent(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	st := newPruneStore(t, now)
	insertEvent(t, st, "old", now.AddDate(0, 0, -30).Unix(), 200)
	insertEvent(t, st, "keep", now.Unix(), 200)
	for i := 0; i < 3; i++ {
		if err := st.PruneSourceEvents(); err != nil {
			t.Fatalf("第 %d 次 prune: %v", i+1, err)
		}
	}
	if countEvents(t, st, "old") != 0 || countEvents(t, st, "keep") != 1 {
		t.Fatal("重复执行结果应稳定")
	}
}

func TestPruneSourceEventsReturnsSQLError(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	st := newPruneStore(t, now)
	st.Close()
	if err := st.PruneSourceEvents(); err == nil {
		t.Fatal("Store 关闭后应返回 SQL 错误")
	}
}

func TestPruneSourceEventsLockContention(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	dbPath := filepath.Join(t.TempDir(), "lock.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	st.SetClock(func() time.Time { return now })
	insertEvent(t, st, "old", now.AddDate(0, 0, -30).Unix(), 200)
	// 用独立连接持写锁，模拟数据库锁竞争。
	other, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	tx, err := other.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO source_events(source_id,kind,ts,ok,neutral,ms,code) VALUES(1,'locker',?,1,0,1,200)`, now.Unix()); err != nil {
		t.Fatal(err)
	}
	// 写锁被占时执行清理：不得误报成功。
	if err := st.PruneSourceEvents(); err == nil {
		t.Fatal("锁竞争时应返回错误，不能误报清理成功")
	}
}

func TestPruneSourceEventsNoCrossTableDeletion(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	st := newPruneStore(t, now)
	sid, err := st.AddSource(Source{Name: "src", BaseURL: "https://example.test", Status: "usable", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`INSERT INTO source_events(source_id,kind,ts,ok,neutral,ms,code) VALUES(?,'old',?,1,0,1,200)`, sid, now.AddDate(0, 0, -30).Unix()); err != nil {
		t.Fatalf("seed source_events: %v", err)
	}
	oldCheck := now.AddDate(0, 0, -60).Unix()
	if _, err := st.db.Exec(`INSERT INTO checks(source_id,kind,ts,tier,ok,digest) VALUES(?,'docker',?,1,1,'')`, sid, oldCheck); err != nil {
		t.Fatalf("seed checks: %v", err)
	}
	if err := st.PruneSourceEvents(); err != nil {
		t.Fatal(err)
	}
	if countEvents(t, st, "old") != 0 {
		t.Fatal("source_events 旧行应被清理")
	}
	var n int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM checks WHERE ts=?`, oldCheck).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatal("其他表保留策略不应受影响")
	}
}
