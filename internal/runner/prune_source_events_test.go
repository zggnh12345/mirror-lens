package runner

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

func newRunnerTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "runner.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestRunnerPruneSourceEventsLogsError(t *testing.T) {
	st := newRunnerTestStore(t)
	e := New(st)
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(old)
	st.Close()
	e.pruneDaily(time.Now())
	if !strings.Contains(buf.String(), "source_events") {
		t.Fatalf("清理失败应记录可查询错误日志，实际 %q", buf.String())
	}
}

func TestDailyMaintenanceCallsPruneSourceEvents(t *testing.T) {
	st := newRunnerTestStore(t)
	e := New(st)
	oldTs := time.Now().AddDate(0, 0, -30).Unix()
	if _, err := st.DB().Exec(`INSERT INTO source_events(source_id,kind,ts,ok,neutral,ms,code) VALUES(1,'old',?,1,0,1,200)`, oldTs); err != nil {
		t.Fatal(err)
	}
	e.pruneDaily(time.Now())
	var n int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM source_events WHERE kind='old'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("每日维护必须实际调用 PruneSourceEvents 并清理 7 天前事件")
	}
}
