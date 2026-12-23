# G6 分配修复独立只读审查（review-allocfix）

- 结论：**PASS**
- 审查对象：`6c5a4974d35e333538f281367924ca8b57c11106` `fix(3.5.37): 惰性构造交接控制器并断开 Request 逃逸链`（父 `c33139d`）
- 任务书 §8.2/§8.3；根因报告 `alloc-rootcause.md`；基线 `fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f`
- 工具链：`go1.27.3 linux/amd64`；benchmark 串行 `taskset -c 0 GOMAXPROCS=1 GOGC=100 GOTOOLCHAIN=local GOFLAGS=-buildvcs=false`；全量 `go test` 串行单进程（同工具链，不绑单核）
- 只读：未改仓库（`git status` 与审查前一致，仅原有未跟踪 `docs/evidence/3.5.37/{g4,g5,g6}/`）；编译缓存写 `/opt/data/cache/scratch/g6-review-gocache`

## ① 惰性构造条件与开交接/Recovery 行为完整性

- 唯一构造点：`internal/gateway/stream.go:1213` `if g.zeroStallHandover || rec != nil`，即「开关关且无 Recovery 会话」时跳过，恰为要求条件；`stream.go:1216-1223` 仅在该分支内分配 `winHO`、`streamHandoverWiring` 与 `ctrl = newHandoverController(...)`（`stream.go:64-123` 为接线类型，捕获 `ctx`/`resp`/`pm`/`rec` 等，不捕获 `*http.Request`）。
- 开关开/有 `rec` 时控制器与观测/命令线完整建立：构造时同步 `blobIntegrity`/`recoveryOwned`/`have`/`cacheable`/`sent`/`crossSource`/`rec`（`stream.go:1217-1221`）；主循环增量同步 `hs.rec = nil`（`stream.go:1268`）、`hs.sent = sent`（`stream.go:1291`）、`hs.crossSource = true`（`stream.go:1386`）；`have`/`cacheable`/`blobIntegrity`/`recoveryOwned` 在构造后无再赋值（已核 `awk NR>1223`）。
- `ctrl == nil` 时 nil 安全：`handover_controller.go:270,276,282,288,294,300,309,335,458,469,484,662,669,685,697,716,730,737,745,754,761` 及 `stream.go:44-50` `Target()` 均含 `if c == nil` 早退；`stream.go:1320-1326` `tryComplete()` 先判 `ctrl == nil`；`stream.go:1318-1319` 用基线非代次 `up`/`fallbackStop`/`fallbackBody`；`stream.go:1202-1210` `winOf()` 返回栈上 `winFast`；`stream.go:1341,1548,1565,1646` 沿用 `exhausted()`；`stream.go:1447` `PrepareReader` 仅 `ctrl != nil` 时调用。
- `stream.go:44-50` `streamHandoverProbeLine.Target()` 同步消除交接提交时 48 B `fetchTarget` 拷贝（与根因报告 §嫌疑项建议一致，语义等价）。

## ② `exhausted` 逃逸链断开

- `internal/gateway/stream.go:912` `ctx := r.Context()`；`stream.go:923-925` `exhausted := func() bool { sc := unified.FromContext(ctx); ... }` 只捕获 `ctx`，不再捕获 `r`。
- `go build -gcflags=-m=2 ./internal/gateway` 抽查（`/opt/data/cache/scratch/g6-review-esc.txt`）：
  - `internal/gateway/stream.go:923:15: func literal does not escape`（原「`parameter r leaks to {storage for func literal}`」消失）
  - `internal/gateway/stream.go:909:53: parameter r leaks to {heap} ... with derefs=1`（仅 `leaking param content: r`，与原基线一致，非 `derefs=0` 全 `r` 泄漏）
  - `internal/gateway/registry.go:32:19: new(http.Request) does not escape`（原 `escapes to heap in (*Gateway).ServeRegistry` 消失）
  - `internal/gateway/registry.go:28:56: parameter r leaks to {heap} ... with derefs=1`

## ③ 冻结项与测试完整性

- 任务书 SHA-256 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`、git blob `68347119cf587f0b0982fec28cc41302839c85db`，与 `docs/evidence/3.5.37/g1/PLAN-FREEZE.txt` 冻结值逐字一致。
- 共享 fixture `internal/gateway/stream_g6_bench_test.go` SHA-256 `6fd7b8d60f3be08c7a9afcc8526fe7e12d3b1d82166f968e05e8e6b401f0ffff`，与基线树一致；`privateauth_test.go`、`p3_wiring_test.go`、`main.go` 均未变。
- 提交仅改 `internal/gateway/stream.go` 与 `internal/gateway/handover_controller.go` 两个生产文件；无任务书/fixture/预算公式/A1 门槛数值改动（新旧数值字面量 diff 仅注释与不变的动态门槛 `curKB * 1024`），无 `t.Skip`/断言删除或弱化。

## ④ 三项 benchmark 独立实跑（`-benchtime=1s -benchmem -count=1`，串行）

| benchmark | 实测 ns/op | B/op | allocs/op | 基线带（allocs） | 判定 |
| --- | ---: | ---: | ---: | ---: | --- |
| `BenchmarkRegistryAnonymousCacheHit` | 146810 | 47365 | **195** | 194 / 195 | 回到基线带 |
| `BenchmarkRegistryPrivateBypass` | 176288 | 65946 | **391** | 391 / 392 | 回到基线带 |
| `BenchmarkStreamBodySingleSourceNoHandover` | 119827 | 70880 | **78** | 78 / 93 | 回到基线带 |

原始输出 `/opt/data/cache/scratch/g6-review-bench.txt`；三项分配精确回到 `78 / 195 / 391`，与根因报告归因之和（+15 allocs/+744 B、+1 alloc/+320 B）完全吻合。

## ⑤ 开关开交接回归与全量测试

- `go test -run='^TestP3SwitchOnPrefetchHitObservable$' -v -count=1 ./internal/gateway`：**PASS**（`p3_wiring_test.go:131` 观测 `probes=1 commits=1`，非零）。
- `go test ./internal/gateway -count=1`：**PASS**（`ok github.com/zggnh12345/mirror-lens/internal/gateway 252.406s`；原始输出 `/opt/data/cache/scratch/g6-review-gateway-test-default.txt`）。
- 环境说明（如实登记）：当额外把全量测试强行绑到 `taskset -c 0 GOMAXPROCS=1` 时，两项对环境敏感的测试出现假红——`TestMidFillSingleSourceRepeat`（4 worker 并发峰值被压到 1）与 `TestG5Runtime185MiBFourConcurrent`（子进程 VmHWM 增量 66544 KiB > 64 MiB）；在标准串行环境（不绑单核、不设 GOMAXPROCS=1）两者单独重跑及全量 `go test ./internal/gateway -count=1` 均 PASS。此绑核约束是 benchmark 复现口径，非全量测试口径，不构成代码缺陷。
