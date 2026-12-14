package gateway

import (
	"context"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/metrics"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// rangeCacheFixture 在标准并行夹具上打开 Range 负缓存（生产默认 6h）。
// parFixture 的 ParOptions 不带 RangeTTL，不补这一步 rangeKnownOff 永远为 false。
func rangeCacheFixture(t *testing.T) (*Gateway, *store.Store, *cache.Store, []byte, *rangeSrv, *rangeSrv, *httptest.Server, *httptest.Server) {
	t.Helper()
	g, st, cs, body, origin, mirror, os, ms := parFixture(t, 1<<20)
	g.par.RangeTTL = time.Hour
	return g, st, cs, body, origin, mirror, os, ms
}

func readRangeCap(t *testing.T, st *store.Store, id int64) (int, int64) {
	t.Helper()
	var capv int
	var at int64
	if err := st.DB().QueryRow(`SELECT range_cap, range_at FROM sources WHERE id=?`, id).Scan(&capv, &at); err != nil {
		t.Fatalf("读回 range_cap/range_at: %v", err)
	}
	return capv, at
}

func setRangeAt(t *testing.T, st *store.Store, id int64, at int64) {
	t.Helper()
	if _, err := st.DB().Exec(`UPDATE sources SET range_at=? WHERE id=?`, at, id); err != nil {
		t.Fatalf("写 range_at: %v", err)
	}
}

// addRangeOffSource 建一台「已确认不支持 Range」的源，并返回它的 Candidate。
func addRangeOffSource(t *testing.T, st *store.Store, at int64) *scheduler.Candidate {
	t.Helper()
	id, err := st.AddSource(store.Source{
		Name: "不认Range", BaseURL: "http://mirror-off", Status: "usable",
		Enabled: true, DockerCap: 1,
	})
	if err != nil {
		t.Fatalf("建源: %v", err)
	}
	if err := st.SetRangeCap(id, 0); err != nil {
		t.Fatalf("写 range_cap: %v", err)
	}
	setRangeAt(t, st, id, at)
	return &scheduler.Candidate{ID: id, Name: "不认Range", BaseURL: "http://mirror-off", RangeCap: 0, RangeAt: at}
}

// 真实故障链：源恢复 usable 时 SetStatusLive 把 range_at 清零（强制重探），
// 但 range_cap 仍是 0。旧实现只在 cap 变化时写库，于是时间戳永远补不回来，
// rangeKnownOff 永远不命中，每次冷拉都重探这批不认 Range 的源。
func TestNoteRangeCapRestoresTimestampAfterStatusRecovery(t *testing.T) {
	g, st, _, _, _, _, _, _ := rangeCacheFixture(t)
	id, err := st.AddSource(store.Source{
		Name: "不认Range", BaseURL: "http://mirror-off", Status: "pending",
		Enabled: true, DockerCap: 1,
	})
	if err != nil {
		t.Fatalf("建源: %v", err)
	}
	if err := st.SetRangeCap(id, 0); err != nil {
		t.Fatalf("写 range_cap: %v", err)
	}
	if _, err := st.SetStatusLive(id, "usable", "test"); err != nil {
		t.Fatalf("改状态: %v", err)
	}
	capv, at := readRangeCap(t, st, id)
	if capv != 0 || at != 0 {
		t.Fatalf("前置条件不成立：期望 cap=0 range_at=0，实际 %d/%d", capv, at)
	}
	cand := &scheduler.Candidate{ID: id, Name: "不认Range", RangeCap: capv, RangeAt: at}
	tgt := fetchTarget{c: cand, u: mustURL(t, "http://mirror-off")}
	if g.rangeKnownOff(tgt) {
		t.Fatal("没有时间戳时不该命中负缓存")
	}
	if !g.noteRangeCap(tgt, 0) {
		t.Fatal("重新确认不支持 Range 后必须补写时间戳")
	}
	if !g.rangeKnownOff(tgt) {
		t.Fatal("写回后应立即命中负缓存")
	}
	if _, at2 := readRangeCap(t, st, id); at2 <= 0 {
		t.Fatalf("库里的 range_at 仍为 %d，负缓存没有持久化", at2)
	}
}

// 负缓存 TTL 过期后重探，仍然不支持 Range，必须刷新时间戳；
// 否则过期那一刻起就退化成「每次都重探」。
func TestNoteRangeCapRefreshesExpiredConclusion(t *testing.T) {
	g, st, _, _, _, _, _, _ := rangeCacheFixture(t)
	cand := addRangeOffSource(t, st, time.Now().Add(-7*time.Hour).Unix())
	tgt := fetchTarget{c: cand, u: mustURL(t, "http://mirror-off")}
	if g.rangeKnownOff(tgt) {
		t.Fatal("TTL 已过期的结论不该命中负缓存")
	}
	if !g.noteRangeCap(tgt, 0) {
		t.Fatal("过期结论重探后必须刷新时间戳")
	}
	if !g.rangeKnownOff(tgt) {
		t.Fatal("刷新后应立即命中负缓存")
	}
}

// TTL 内重复探测不得反复写库：那会让每次预检都触发候选缓存失效。
func TestNoteRangeCapSkipsFreshConclusion(t *testing.T) {
	g, st, _, _, _, _, _, _ := rangeCacheFixture(t)
	at := time.Now().Add(-30 * time.Minute).Unix()
	cand := addRangeOffSource(t, st, at)
	tgt := fetchTarget{c: cand, u: mustURL(t, "http://mirror-off")}
	if !g.rangeKnownOff(tgt) {
		t.Fatal("前置条件：TTL 内应命中负缓存")
	}
	if g.noteRangeCap(tgt, 0) {
		t.Fatal("TTL 内的结论不该重复写库")
	}
	if _, at2 := readRangeCap(t, st, idOf(cand)); at2 != at {
		t.Fatalf("时间戳被无谓刷新：%d -> %d", at, at2)
	}
}

// cap 变化（未知 -> 不支持 / 不支持 -> 支持）必须写库。
func TestNoteRangeCapWritesOnCapChange(t *testing.T) {
	g, st, _, _, _, _, _, _ := rangeCacheFixture(t)
	id, err := st.AddSource(store.Source{
		Name: "未知", BaseURL: "http://mirror-new", Status: "usable", Enabled: true, DockerCap: 1,
	})
	if err != nil {
		t.Fatalf("建源: %v", err)
	}
	if capv, _ := readRangeCap(t, st, id); capv != -1 {
		t.Fatalf("新源默认 range_cap 应为 -1，实际 %d", capv)
	}
	cand := &scheduler.Candidate{ID: id, Name: "未知", RangeCap: -1}
	tgt := fetchTarget{c: cand, u: mustURL(t, "http://mirror-new")}
	if !g.noteRangeCap(tgt, 0) {
		t.Fatal("cap 从未知变成不支持必须写库")
	}
	if capv, at := readRangeCap(t, st, id); capv != 0 || at <= 0 {
		t.Fatalf("写回不完整：cap=%d at=%d", capv, at)
	}
}

func idOf(c *scheduler.Candidate) int64 { return c.ID }

// 负缓存命中时既不发探测，也不占用预检名额；取消与容量不足分别计数。
func TestPreflightSkipsKnownOffBeforePermit(t *testing.T) {
	g, st, _, body, _, mirror, os, ms := parFixture(t, 4<<20)
	g.par.RangeTTL = time.Hour
	plan, _ := parPlan(t, os, body)
	g.par.PreflightConcurrency = 1 // 只有一个名额：known-off 若先占用，官方源就拿不到
	cand := addRangeOffSource(t, st, time.Now().Unix())

	before := metrics.PreflightCounters()
	srcs, total := g.parPreflight(context.Background(), plan, []fetchTarget{
		{u: plan.Upstream},
		{u: mustURL(t, ms.URL), c: cand},
	}, time.Second)
	after := metrics.PreflightCounters()

	if got := atomic.LoadInt32(&mirror.hits); got != 0 {
		t.Fatalf("已知不支持 Range 的源不该收到探测请求，实际 %d 次", got)
	}
	if total <= 0 || len(srcs) == 0 {
		t.Fatalf("官方源仍应完成预检：srcs=%d total=%d", len(srcs), total)
	}
	if after.Skipped["known_off"] <= before.Skipped["known_off"] {
		t.Fatalf("应记一次 known_off 跳过：before=%v after=%v", before.Skipped, after.Skipped)
	}
	if after.Targets-before.Targets != 2 {
		t.Fatalf("分母应记 2 个目标，实际增量 %d", after.Targets-before.Targets)
	}
}

// RangeTTL<=0 表示「每次预检都探」，range_at 没有任何读者：此时不能每轮
// 写库并失效候选缓存，否则退化成每次冷拉都重建候选（200–380ms）。
func TestNoteRangeCapDoesNotWriteWhenTTLDisabled(t *testing.T) {
	g, st, _, _, _, _, _, _ := parFixture(t, 1<<20) // 夹具不带 RangeTTL = 关闭
	at := time.Now().Add(-time.Hour).Unix()
	cand := addRangeOffSource(t, st, at)
	tgt := fetchTarget{c: cand, u: mustURL(t, "http://mirror-off")}
	if g.noteRangeCap(tgt, 0) {
		t.Fatal("RangeTTL<=0 时不该写 range_at（没有读者，只会制造缓存失效）")
	}
	if _, at2 := readRangeCap(t, st, idOf(cand)); at2 != at {
		t.Fatalf("range_at 被无谓改写: %d -> %d", at, at2)
	}
	// cap 真正变化时仍然必须写：这是唯一有读者的场景。
	cand.RangeCap = -1
	if !g.noteRangeCap(tgt, 0) {
		t.Fatal("cap 变化必须写库，与 RangeTTL 无关")
	}
}
