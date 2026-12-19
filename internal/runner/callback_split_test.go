package runner

import (
	"sync/atomic"
	"testing"
)

// 探测成功提交属于运行期状态写回：只触发候选缓存失效回调，不触发配置回调。
func TestProbeCommitNotifiesRuntimeNotConfig(t *testing.T) {
	_, id, e := p0Engine(t)
	fixedProbes(e)
	var runtime, config atomic.Int64
	e.OnChange(func() { runtime.Add(1) })
	e.OnConfigChange(func() { config.Add(1) })
	e.RunSource(id)
	if runtime.Load() == 0 {
		t.Fatal("探测提交应通知运行期回调")
	}
	if config.Load() != 0 {
		t.Fatalf("探测提交不得触发配置写口回调: config=%d", config.Load())
	}
}

// 管理写口（改 Endpoint）必须触发配置回调，让调度器推进代次。
func TestManagementWriteNotifiesConfigCallback(t *testing.T) {
	_, id, e := p0Engine(t)
	fixedProbes(e)
	var runtime, config atomic.Int64
	e.OnChange(func() { runtime.Add(1) })
	e.OnConfigChange(func() { config.Add(1) })
	if res, err := e.ChangeEndpoint(id, "https://config-new.example"); err != nil || !res.Changed {
		t.Fatalf("ChangeEndpoint 失败: res=%+v err=%v", res, err)
	}
	if runtime.Load() == 0 || config.Load() == 0 {
		t.Fatalf("管理写口应同时通知运行期与配置回调: runtime=%d config=%d", runtime.Load(), config.Load())
	}
}
