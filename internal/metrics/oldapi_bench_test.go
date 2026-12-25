package metrics

import (
	"testing"
	"time"
)

// 3.5.39 D6（G6 前置）：只调用基线已有导出入口的等价热路径 benchmark。
// 基线（3.5.38）worktree 同字节文件可编译，用于 G6 配对采样。

func BenchmarkSourceResultOldAPI(b *testing.B) {
	Enable()
	defer Disable()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		SourceResult("docker", SourceOK, 200, "single", time.Millisecond)
	}
}

func BenchmarkSourceCandidatesOldAPI(b *testing.B) {
	Enable()
	defer Disable()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		SourceCandidates(3)
	}
}
