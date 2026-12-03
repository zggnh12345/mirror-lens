package runner

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/secret"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

type hostProbeFixture struct {
	st    *store.Store
	creds *secret.Store
	srcID int64
	dir   string
	key   []byte
	now   time.Time
}

func newHostProbeFixture(t *testing.T, host string) *hostProbeFixture {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "hp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	id, err := st.AddSource(store.Source{Name: "mirror", BaseURL: "https://mirror.example", Status: "usable", Enabled: true, RepoHost: host})
	if err != nil {
		t.Fatal(err)
	}
	key, err := secret.LoadOrCreateKey(filepath.Join(dir, "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	cs, err := secret.NewCredStore(filepath.Join(dir, "registry_creds.enc"), key, st)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cs.Reconcile(); err != nil {
		t.Fatal(err)
	}
	return &hostProbeFixture{st: st, creds: cs, srcID: id, dir: dir, key: key, now: time.Unix(1000, 0)}
}

func (f *hostProbeFixture) runner(t *testing.T, jobs []HostProbeJob, fn func(context.Context, probe.RegistryHostProbe) probe.RegistryHostOutcome) (*HostProbeRunner, *int) {
	t.Helper()
	calls := 0
	r := NewHostProbeRunner(HostProbeOptions{
		Store:       f.st,
		Creds:       f.creds,
		Repos:       map[string]string{"quay.io": "prometheus/node-exporter"},
		Concurrency: 2,
		Now:         func() time.Time { return f.now },
		Jobs: func(context.Context) ([]HostProbeJob, error) {
			return jobs, nil
		},
		Probe: func(ctx context.Context, p probe.RegistryHostProbe) probe.RegistryHostOutcome {
			calls++
			return fn(ctx, p)
		},
	})
	return r, &calls
}

func yesOutcome() probe.RegistryHostOutcome {
	return probe.RegistryHostOutcome{
		Host:       "quay.io",
		Cap:        probe.CapYes,
		Selected:   "native",
		Native:     probe.PathOutcome{Mode: "native", Cap: probe.CapYes, Verdict: "yes"},
		HostPrefix: probe.PathOutcome{Mode: "host_prefix", Cap: probe.CapNo, Verdict: "no"},
	}
}

func TestHostProbeRunnerCommitsDiagnostics(t *testing.T) {
	f := newHostProbeFixture(t, "quay.io")
	jobs := []HostProbeJob{{SourceID: f.srcID, Host: "quay.io", BaseURL: "https://mirror.example", Repo: "prometheus/node-exporter"}}
	r, calls := f.runner(t, jobs, func(context.Context, probe.RegistryHostProbe) probe.RegistryHostOutcome {
		return yesOutcome()
	})
	r.Once(context.Background())
	if *calls != 1 {
		t.Fatalf("应探测一次，实际 %d", *calls)
	}
	x, err := f.st.GetSource(f.srcID)
	if err != nil {
		t.Fatal(err)
	}
	if x.RegistryCap != store.RegistryCapYes || x.RegistryPath != store.PathNative {
		t.Fatalf("能力未写入: %+v", x)
	}
	var d probe.Diagnostics
	var raw string
	if err := f.st.DB().QueryRow(`SELECT COALESCE(diagnostics,'') FROM source_host_caps
		WHERE source_id=? AND host='quay.io'`, f.srcID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatalf("诊断应为完整 JSON: %v (%q)", err, raw)
	}
	if d.Version != probe.DiagnosticsVersion || d.Native.Cap != probe.CapYes || d.Selected != "native" {
		t.Fatalf("诊断内容不对: %+v", d)
	}
	if len(r.state) != 0 {
		t.Fatalf("成功后不应留下重试状态: %+v", r.state)
	}
}

// stale 快照不写调度：旧代次的结果不能参与新代次的排期。
// 该行由 ApplyCredChanges 置为到期，下一轮扫描自然会重探。
func TestHostProbeRunnerStaleSnapshotDoesNotSchedule(t *testing.T) {
	f := newHostProbeFixture(t, "quay.io")
	f.now = time.Now()
	if _, err := f.st.BumpHostGen("quay.io"); err != nil {
		t.Fatalf("初始化代次: %v", err)
	}
	jobs := []HostProbeJob{{SourceID: f.srcID, Host: "quay.io", BaseURL: "https://mirror.example", Repo: "r"}}
	var mu sync.Mutex
	r, calls := f.runner(t, jobs, func(context.Context, probe.RegistryHostProbe) probe.RegistryHostOutcome {
		// 模拟探测期间凭据被换掉。
		mu.Lock()
		if _, err := f.st.BumpHostGen("quay.io"); err != nil {
			t.Errorf("bump: %v", err)
		}
		mu.Unlock()
		return yesOutcome()
	})
	r.Once(context.Background())
	x, _ := f.st.GetSource(f.srcID)
	if x.RegistryCap != store.RegistryCapUnknown || x.RegistryProbeError != "" {
		t.Fatalf("stale 结果不应落库: %+v", x)
	}
	failures, next, ok, err := f.st.HostProbeRetryState(f.srcID, "quay.io")
	if err != nil || !ok {
		t.Fatalf("读退避状态: ok=%v err=%v", ok, err)
	}
	if failures != 0 {
		t.Fatalf("stale 不得累计退避次数，得到 %d", failures)
	}
	if next > time.Now().Unix()+2 {
		t.Fatalf("stale 不得把 next_probe_at 推到未来: next=%d", next)
	}
	if *calls != 1 {
		t.Fatalf("应当只调用一次，实际 %d", *calls)
	}
	// 不写退避的结果就是下一轮照常重探（O2 接受的 30s 节奏）。
	r.Once(context.Background())
	if *calls != 2 {
		t.Fatalf("stale 后下一轮应重探，实际 %d 次", *calls)
	}
}

func TestHostProbeRunnerDropsArchivedAndChanged(t *testing.T) {
	t.Run("archived", func(t *testing.T) {
		f := newHostProbeFixture(t, "quay.io")
		if err := f.st.SetStatus(f.srcID, "archived"); err != nil {
			t.Fatal(err)
		}
		jobs := []HostProbeJob{{SourceID: f.srcID, Host: "quay.io", BaseURL: "https://mirror.example", Repo: "r"}}
		r, calls := f.runner(t, jobs, func(context.Context, probe.RegistryHostProbe) probe.RegistryHostOutcome {
			return yesOutcome()
		})
		r.Once(context.Background())
		if *calls != 1 {
			t.Fatalf("应探测一次，实际 %d", *calls)
		}
		x, _ := f.st.GetSource(f.srcID)
		if x.RegistryCap != store.RegistryCapUnknown {
			t.Fatalf("归档源不应被写能力: %+v", x)
		}
		if len(r.state) != 0 {
			t.Fatalf("归档源不应留在重试队列: %+v", r.state)
		}
	})

	t.Run("host changed", func(t *testing.T) {
		f := newHostProbeFixture(t, "lscr.io")
		jobs := []HostProbeJob{{SourceID: f.srcID, Host: "quay.io", BaseURL: "https://mirror.example", Repo: "r"}}
		r, _ := f.runner(t, jobs, func(context.Context, probe.RegistryHostProbe) probe.RegistryHostOutcome {
			return yesOutcome()
		})
		r.Once(context.Background())
		x, _ := f.st.GetSource(f.srcID)
		if x.RegistryCap != store.RegistryCapUnknown {
			t.Fatalf("归属已变的旧结果不应落库: %+v", x)
		}
		if len(r.state) != 0 {
			t.Fatalf("换 Host 的源不应留在旧键上重试: %+v", r.state)
		}
	})
}

// 探测过程中不得重新读凭据：注入的 Probe 只应看到 Runner 传进来的那一份。
func TestHostProbeRunnerPassesSnapshot(t *testing.T) {
	f := newHostProbeFixture(t, "quay.io")
	jobs := []HostProbeJob{{SourceID: f.srcID, Host: "quay.io", BaseURL: "https://mirror.example", Repo: "r"}}
	r, _ := f.runner(t, jobs, func(_ context.Context, p probe.RegistryHostProbe) probe.RegistryHostOutcome {
		if p.Snapshot.Host != "quay.io" {
			t.Errorf("快照 Host 不对: %+v", p.Snapshot)
		}
		if p.Snapshot.Generation != 0 || p.Snapshot.Digest != "" {
			t.Errorf("无凭据 Host 的快照版本应为 0/空: %+v", p.Snapshot)
		}
		return yesOutcome()
	})
	r.Once(context.Background())
}

func TestReconcileReposClearsChangedRepo(t *testing.T) {
	note := func(repo string) string {
		return `{"version":2,"repo":"` + repo + `","tag":"latest","native":{"mode":"native","cap":1},` +
			`"host_prefix":{"mode":"host_prefix","cap":0},"selected":"native"}`
	}
	seed := func(t *testing.T, f *hostProbeFixture, repo string) {
		t.Helper()
		res, err := f.st.SetHostCaps(f.srcID, "quay.io", store.RegistryCapYes, store.PathNative, 100, note(repo), 0, "")
		if err != nil || res != store.HostCapsCommitted {
			t.Fatalf("seed: %v %v", res, err)
		}
		if _, err := f.st.DB().Exec(`UPDATE source_host_caps SET diagnostics=? WHERE source_id=? AND host='quay.io'`,
			note(repo), f.srcID); err != nil {
			t.Fatalf("seed diagnostics: %v", err)
		}
	}

	t.Run("changed", func(t *testing.T) {
		f := newHostProbeFixture(t, "quay.io")
		seed(t, f, "old/repo")
		r := NewHostProbeRunner(HostProbeOptions{
			Store: f.st, Creds: f.creds, Now: func() time.Time { return f.now },
			Repos: map[string]string{"quay.io": "new/repo"},
		})
		r.reconcileRepos()
		x, _ := f.st.GetSource(f.srcID)
		if x.RegistryCap != store.RegistryCapUnknown || x.RegistryPath != "" {
			t.Fatalf("旧仓库结论应失效: %+v", x)
		}
		var got string
		if err := f.st.DB().QueryRow(`SELECT COALESCE(diagnostics,'') FROM source_host_caps
			WHERE source_id=? AND host='quay.io'`, f.srcID).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != note("old/repo") {
			t.Fatalf("诊断不应被清掉: %q", got)
		}
	})

	t.Run("same", func(t *testing.T) {
		f := newHostProbeFixture(t, "quay.io")
		seed(t, f, "prometheus/node-exporter")
		r := NewHostProbeRunner(HostProbeOptions{
			Store: f.st, Creds: f.creds, Now: func() time.Time { return f.now },
			Repos: map[string]string{"quay.io": "prometheus/node-exporter"},
		})
		r.reconcileRepos()
		x, _ := f.st.GetSource(f.srcID)
		if x.RegistryCap != store.RegistryCapYes || x.RegistryPath != store.PathNative {
			t.Fatalf("映射未变不应清结论: %+v", x)
		}
	})

	t.Run("mapping removed", func(t *testing.T) {
		f := newHostProbeFixture(t, "quay.io")
		seed(t, f, "prometheus/node-exporter")
		r := NewHostProbeRunner(HostProbeOptions{Store: f.st, Creds: f.creds, Now: func() time.Time { return f.now }})
		r.reconcileRepos()
		x, _ := f.st.GetSource(f.srcID)
		if x.RegistryCap != store.RegistryCapUnknown {
			t.Fatalf("映射被删后旧结论应失效: %+v", x)
		}
	})
}

// 退避计数的清零只发生在「当前代次成功提交」与「代次/归属/启用状态重定义」。
// stale 与取消都不清零；这条测试锁住前者。
func TestRetryFailuresSurviveStaleButResetOnNewGeneration(t *testing.T) {
	f := newHostProbeFixture(t, "quay.io")
	f.now = time.Now()
	if _, err := f.st.BumpHostGen("quay.io"); err != nil {
		t.Fatalf("初始化代次: %v", err)
	}
	jobs := []HostProbeJob{{SourceID: f.srcID, Host: "quay.io", BaseURL: "https://mirror.example", Repo: "r"}}
	r, _ := f.runner(t, jobs, func(ctx context.Context, p probe.RegistryHostProbe) probe.RegistryHostOutcome {
		// 第一次：本地结果矛盾 -> Block + 退避，不提交。
		return probe.RegistryHostOutcome{Host: "quay.io", Cap: probe.CapYes, Selected: "native"}
	})

	// 先用一次矛盾结果把退避次数推起来。
	r.Once(context.Background())
	failures, _, ok, err := f.st.HostProbeRetryState(f.srcID, "quay.io")
	if err != nil || !ok || failures != 1 {
		t.Fatalf("矛盾结果应安排 1 次退避: failures=%d ok=%v err=%v", failures, ok, err)
	}
	// 推进 16s，第二次仍是矛盾结果：阶梯继续叠加，不重置。
	f.now = f.now.Add(16 * time.Second)
	r.Once(context.Background())
	failures, _, _, err = f.st.HostProbeRetryState(f.srcID, "quay.io")
	if err != nil || failures != 2 {
		t.Fatalf("连续失败应叠加到 2: failures=%d err=%v", failures, err)
	}

	// 代次变化（ApplyCredChanges）清零。
	if _, err := f.st.BumpHostGen("quay.io"); err != nil {
		t.Fatalf("bump: %v", err)
	}
	failures, next, _, err := f.st.HostProbeRetryState(f.srcID, "quay.io")
	if err != nil || failures != 0 {
		t.Fatalf("代次变化应清零退避计数: failures=%d err=%v", failures, err)
	}
	if next > time.Now().Unix()+2 {
		t.Fatalf("代次变化应把 next_probe_at 置回当下，得到 %d", next)
	}
}

// stale 提交绝不能覆盖「最近一次有效 Probe」的诊断与时间。
func TestStaleDoesNotTouchDiagnostics(t *testing.T) {
	f := newHostProbeFixture(t, "quay.io")
	note := `{"version":2,"repo":"prometheus/node-exporter","tag":"latest","native":{"mode":"native","cap":1},` +
		`"host_prefix":{"mode":"host_prefix","cap":0},"selected":"native"}`
	res, err := f.st.SetHostCaps(f.srcID, "quay.io", store.RegistryCapYes, store.PathNative, 100, note, 0, "")
	if err != nil || res != store.HostCapsCommitted {
		t.Fatalf("seed: %v %v", res, err)
	}
	before, _ := f.st.GetSource(f.srcID)

	jobs := []HostProbeJob{{SourceID: f.srcID, Host: "quay.io", BaseURL: "https://mirror.example", Repo: "r"}}
	r, _ := f.runner(t, jobs, func(context.Context, probe.RegistryHostProbe) probe.RegistryHostOutcome {
		if _, err := f.st.BumpHostGen("quay.io"); err != nil {
			t.Errorf("bump: %v", err)
		}
		return yesOutcome()
	})
	r.Once(context.Background())

	after, _ := f.st.GetSource(f.srcID)
	if after.RegistryProbeError != before.RegistryProbeError || after.RegistryProbeAt != before.RegistryProbeAt {
		t.Fatalf("stale 改动了诊断: 前 %q@%d 后 %q@%d",
			before.RegistryProbeError, before.RegistryProbeAt, after.RegistryProbeError, after.RegistryProbeAt)
	}
	// 能力由「凭据代次变更」清掉是预期；这里只固定诊断不被 stale 覆盖。
	if after.RegistryCap != store.RegistryCapUnknown {
		t.Fatalf("变更代次后能力应回未知: %+v", after)
	}
}

// v1 诊断没有 repo 字段，未知版本更不能当可信证据：一律清能力。
func TestReconcileReposClearsUnverifiableDiagnostics(t *testing.T) {
	for name, note := range map[string]string{
		"v1":      `{"version":1,"native":{"mode":"native","cap":1}}`,
		"future":  `{"version":9,"repo":"prometheus/node-exporter"}`,
		"garbage": `boom`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newHostProbeFixture(t, "quay.io")
			res, err := f.st.SetHostCaps(f.srcID, "quay.io", store.RegistryCapYes, store.PathNative, 100, note, 0, "")
			if err != nil || res != store.HostCapsCommitted {
				t.Fatalf("seed: %v %v", res, err)
			}
			if _, err := f.st.DB().Exec(`UPDATE source_host_caps SET diagnostics=? WHERE source_id=? AND host='quay.io'`,
				note, f.srcID); err != nil {
				t.Fatalf("seed diagnostics: %v", err)
			}
			r := NewHostProbeRunner(HostProbeOptions{
				Store: f.st, Creds: f.creds, Now: func() time.Time { return f.now },
				Repos: map[string]string{"quay.io": "prometheus/node-exporter"},
			})
			r.reconcileRepos()
			x, _ := f.st.GetSource(f.srcID)
			if x.RegistryCap != store.RegistryCapUnknown {
				t.Fatalf("无法核实仓库的诊断应清能力: %+v", x)
			}
			var got string
			if err := f.st.DB().QueryRow(`SELECT COALESCE(diagnostics,'') FROM source_host_caps
				WHERE source_id=? AND host='quay.io'`, f.srcID).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != note {
				t.Fatalf("诊断应保留，实际 %q", got)
			}
		})
	}
}

// TestJobsComeFromDurableRecovery 验证待探测集合来自 recovery 表的
// next_probe_at，而不是进程内状态：同一 DB 上新建 Runner（模拟重启）
// 仍能捞回到期任务。
func TestJobsComeFromDurableRecovery(t *testing.T) {
	f := newHostProbeFixture(t, "quay.io")
	repos := map[string]string{"quay.io": "prometheus/node-exporter"}

	// 把 next_probe_at 固定到 at+TTL，绕开 AddSource 写入的真实时间。
	if res, err := f.st.CommitHostProbe(store.HostProbeCommit{
		SourceID: f.srcID, Host: "quay.io", Cap: store.RegistryCapYes,
		PathMode: store.PathNative, At: 1000, TTL: time.Hour,
	}); err != nil || res != store.HostCapsCommitted {
		t.Fatalf("seed commit: %v %v", res, err)
	}

	mk := func(now int64) *HostProbeRunner {
		return NewHostProbeRunner(HostProbeOptions{
			Store: f.st, Creds: f.creds, Repos: repos,
			Now: func() time.Time { return time.Unix(now, 0) },
		})
	}

	r := mk(2000)
	jobs, err := r.jobs(context.Background(), r.o.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 0 {
		t.Fatalf("未到期不应入队: %+v", jobs)
	}

	due := mk(5000) // 4600 到期
	jobs, err = due.jobs(context.Background(), due.o.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].SourceID != f.srcID || jobs[0].Host != "quay.io" {
		t.Fatalf("到期任务缺失: %+v", jobs)
	}

	// 重启：新实例没有任何内存状态，仍从 DB 捞到同一条。
	restarted := mk(5000)
	jobs, err = restarted.jobs(context.Background(), restarted.o.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].SourceID != f.srcID {
		t.Fatalf("重启后丢失待重验任务: %+v", jobs)
	}
}

// TestProbeStaleAfterCredChangeIsRejected：探测进行中凭据变化，旧探测
// 携带的 gen 已过期，整笔写回被拒——cap、scoped、recovery 都不动。
func TestProbeStaleAfterCredChangeIsRejected(t *testing.T) {
	f := newHostProbeFixture(t, "quay.io")
	jobs := []HostProbeJob{{SourceID: f.srcID, Host: "quay.io", BaseURL: "https://mirror.example", Repo: "prometheus/node-exporter"}}
	r, _ := f.runner(t, jobs, func(ctx context.Context, p probe.RegistryHostProbe) probe.RegistryHostOutcome {
		d := "rotated"
		if err := f.st.ApplyCredChanges([]store.CredChange{{Host: "quay.io", Digest: &d}}); err != nil {
			t.Errorf("apply creds: %v", err)
		}
		return yesOutcome()
	})
	r.Once(context.Background())

	v, err := f.st.RecoveryState(f.srcID, "registry", "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if v.Gen != 1 || v.State != store.RecoveryInitial || v.LastProbeAt != 0 {
		t.Fatalf("旧探测不应写入 recovery: %+v", v)
	}
}

// TestHostProbeScanDoesNotDuplicateInflight：同一 (source,host) 在探测
// 未完成时不能被下一轮扫描重复启动；finish 后 claim 必须释放。
func TestHostProbeScanDoesNotDuplicateInflight(t *testing.T) {
	f := newHostProbeFixture(t, "quay.io")
	jobs := []HostProbeJob{{SourceID: f.srcID, Host: "quay.io", BaseURL: "https://mirror.example", Repo: "prometheus/node-exporter"}}
	started := make(chan struct{}, 4)
	release := make(chan struct{})
	var calls int64

	r := NewHostProbeRunner(HostProbeOptions{
		Store: f.st, Creds: f.creds,
		Repos:       map[string]string{"quay.io": "prometheus/node-exporter"},
		Concurrency: 2,
		Now:         func() time.Time { return f.now },
		Jobs:        func(context.Context) ([]HostProbeJob, error) { return jobs, nil },
		Probe: func(ctx context.Context, p probe.RegistryHostProbe) probe.RegistryHostOutcome {
			atomic.AddInt64(&calls, 1)
			started <- struct{}{}
			<-release
			return yesOutcome()
		},
	})

	done := make(chan struct{})
	go func() { r.Once(context.Background()); close(done) }()
	<-started

	// 探测还在飞：第二轮扫描必须跳过。
	r.Once(context.Background())
	if n := atomic.LoadInt64(&calls); n != 1 {
		t.Fatalf("探测未完成时被重复启动: calls=%d", n)
	}

	close(release)
	<-done

	// 第一轮已 finish，claim 必须释放；再扫一轮应能重新启动。
	r.Once(context.Background())
	if n := atomic.LoadInt64(&calls); n != 2 {
		t.Fatalf("finish 后 claim 未释放: calls=%d", n)
	}
}

// TestCredSnapshotGenerationMatchesDBAfterRestart：代次权威在
// registry_host_gen；CredStore 不缓存 gen，重启后新建实例读到的
// Generation 必须与数据库一致，不能出现内存 5 / 数据库 6。
func TestCredSnapshotGenerationMatchesDBAfterRestart(t *testing.T) {
	f := newHostProbeFixture(t, "quay.io")
	if _, err := f.creds.Put("quay.io", "u", "p"); err != nil {
		t.Fatal(err)
	}

	cs2, err := secret.NewCredStore(filepath.Join(f.dir, "registry_creds.enc"), f.key, f.st)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cs2.Reconcile(); err != nil {
		t.Fatal(err)
	}
	snap, err := cs2.Snapshot("quay.io")
	if err != nil {
		t.Fatal(err)
	}
	gen, _, err := f.st.HostGenState("quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if gen != 1 || snap.Generation != gen {
		t.Fatalf("快照代次与数据库不一致: snap=%d db=%d", snap.Generation, gen)
	}
}

// Stage C2：同一 Host 的多个 Endpoint 必须各自入队，BaseURL 保留显式端口，
// 且进程内互斥键按 (node, endpoint) 区分，不能互相覆盖。
func TestEndpointProbeJobsPerEndpointWithPortAndDistinctKeys(t *testing.T) {
	f := newHostProbeFixture(t, "quay.io")
	if eps, _ := f.st.NodeEndpoints(f.srcID); len(eps) > 0 {
		if err := f.st.RetireEndpoint(eps[0].ID); err != nil {
			t.Fatal(err)
		}
	}
	e1, err := f.st.AddEndpoint(f.srcID, "https://quay.io:8443", "")
	if err != nil {
		t.Fatalf("add e1: %v", err)
	}
	e2, err := f.st.AddEndpoint(f.srcID, "https://quay.io:9443", "")
	if err != nil {
		t.Fatalf("add e2: %v", err)
	}
	r := NewHostProbeRunner(HostProbeOptions{
		Store: f.st, Creds: f.creds,
		Repos:         map[string]string{"quay.io": "prometheus/node-exporter"},
		EndpointProbe: true,
		Now:           func() time.Time { return f.now },
	})
	jobs, err := r.jobs(context.Background(), r.o.Now())
	if err != nil {
		t.Fatal(err)
	}
	var eps []HostProbeJob
	for _, j := range jobs {
		if j.EndpointID > 0 {
			eps = append(eps, j)
		}
	}
	if len(eps) != 2 {
		t.Fatalf("want 2 endpoint jobs, got %d: %+v", len(eps), eps)
	}
	got := map[int64]HostProbeJob{}
	keys := map[string]bool{}
	for _, j := range eps {
		got[j.EndpointID] = j
		k := jobKey(j)
		if keys[k] {
			t.Fatalf("duplicate job key %q", k)
		}
		keys[k] = true
	}
	if b := got[e1].BaseURL; !strings.Contains(b, ":8443") {
		t.Fatalf("e1 base url lost port: %q", b)
	}
	if b := got[e2].BaseURL; !strings.Contains(b, ":9443") {
		t.Fatalf("e2 base url lost port: %q", b)
	}
}

// Endpoint 地址允许 IPv6/IPv4 字面量，而 registry_host_gen 只存合法域名。
// Endpoint 级探测是匿名诊断，不能因为地址是 IP 就跳过探测。
func TestEndpointProbeIPHostDoesNotRequireRegistryCredentialGen(t *testing.T) {
	f := newHostProbeFixture(t, "quay.io")
	epID, err := f.st.AddEndpoint(f.srcID, "https://[2001:db8::12]:5000", "")
	if err != nil {
		t.Fatalf("add ipv6 endpoint: %v", err)
	}
	eps, err := f.st.NodeEndpoints(f.srcID)
	if err != nil {
		t.Fatal(err)
	}
	var gen int64
	for _, e := range eps {
		if e.ID == epID {
			gen = e.Gen
		}
	}
	if gen == 0 {
		t.Fatalf("endpoint %d not found", epID)
	}
	job := HostProbeJob{
		SourceID: f.srcID, Host: "2001:db8::12",
		EndpointID: epID, EndpointGen: gen,
		BaseURL: "https://[2001:db8::12]:5000", Repo: "prometheus/node-exporter",
	}
	r, calls := f.runner(t, []HostProbeJob{job}, func(context.Context, probe.RegistryHostProbe) probe.RegistryHostOutcome {
		return yesOutcome()
	})
	r.Once(context.Background())
	if *calls != 1 {
		t.Fatalf("IP Endpoint 必须实际探测一次，实际 %d", *calls)
	}
	var n int
	if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM checks WHERE source_id=? AND endpoint_id=?`,
		f.srcID, epID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("IP Endpoint 探测结果必须按 endpoint_id 写回 checks")
	}
}

// T61/T64 生产接线口径：Endpoint 级健康只判网络传输错误。
// 401 challenge（auth_error）与 NAME_UNKNOWN（capUnknown）都算可达，
// 不能累计失败把正常源排除；只有 transport=tls 才写 tls_ok=0。
func TestEndpointProbeOnlyTransportErrorsCountAsFailure(t *testing.T) {
	cases := []struct {
		name      string
		out       probe.RegistryHostOutcome
		wantOK    bool
		wantTLSOK bool
	}{
		{
			name: "auth_challenge_is_reachable",
			out: probe.RegistryHostOutcome{
				Host: "mirror.example", Cap: probe.CapUnknown,
				Reason: probe.ReasonAuthError, Transport: "",
			},
			wantOK: true, wantTLSOK: true,
		},
		{
			name: "content_mismatch_is_reachable",
			out: probe.RegistryHostOutcome{
				Host: "mirror.example", Cap: probe.CapMismatch,
				Reason: probe.ReasonContentMismatch, Transport: "",
			},
			wantOK: true, wantTLSOK: true,
		},
		{
			name: "tls_failure_excludes_endpoint",
			out: probe.RegistryHostOutcome{
				Host: "mirror.example", Cap: probe.CapUnknown,
				Reason: probe.ReasonTransportError, Transport: probe.TransportTLS,
			},
			wantOK: false, wantTLSOK: false,
		},
		{
			name: "connect_failure_counts",
			out: probe.RegistryHostOutcome{
				Host: "mirror.example", Cap: probe.CapUnknown,
				Reason: probe.ReasonTransportError, Transport: probe.TransportConnect,
			},
			wantOK: false, wantTLSOK: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newHostProbeFixture(t, "quay.io")
			eps, err := f.st.NodeEndpoints(f.srcID)
			if err != nil || len(eps) == 0 {
				t.Fatalf("NodeEndpoints: %v len=%d", err, len(eps))
			}
			epID := eps[0].ID
			jobs := []HostProbeJob{{
				SourceID: f.srcID, Host: "mirror.example",
				EndpointID: epID, EndpointGen: 1,
				BaseURL: "https://mirror.example:443", Repo: "library/alpine:latest",
			}}
			r, _ := f.runner(t, jobs, func(context.Context, probe.RegistryHostProbe) probe.RegistryHostOutcome {
				return tc.out
			})
			r.Once(context.Background())
			// Check 结构体不暴露 endpoint_id，直接查写回行。
			var ok, tlsOK int
			err = f.st.DB().QueryRow(
				`SELECT ok,tls_ok FROM checks WHERE source_id=? AND endpoint_id=? ORDER BY id DESC LIMIT 1`,
				f.srcID, epID).Scan(&ok, &tlsOK)
			if err != nil {
				t.Fatalf("Endpoint 探测必须写回带 endpoint_id 的 checks: %v", err)
			}
			gotOK, gotTLS := ok != 0, tlsOK != 0
			if gotOK != tc.wantOK || gotTLS != tc.wantTLSOK {
				t.Fatalf("ok/tls_ok = %v/%v, want %v/%v", gotOK, gotTLS, tc.wantOK, tc.wantTLSOK)
			}
		})
	}
}
