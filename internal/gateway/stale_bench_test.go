package gateway

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// BenchmarkReportOutcomeStalePath 度量 F04/F05 热路径（stale 分支）的
// ReportOutcome 开销。只调用基线已有的导出入口，可在 v3.5.37 上编译。
func BenchmarkReportOutcomeStalePath(b *testing.B) {
	st, err := store.Open(filepath.Join(b.TempDir(), "bench.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer st.Close()
	sch := scheduler.New(st, scheduler.Config{Enabled: true, MaxPerSource: 4, Admission: "observe"})
	c := scheduler.Candidate{ID: 1, Name: "bench", Epoch: 999999}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sch.ReportOutcome("docker", c, scheduler.OutcomeFail, time.Millisecond, scheduler.Hint{Code: 500, Mode: "bench"})
	}
}
