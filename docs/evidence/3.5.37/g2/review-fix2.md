# P1-b 第二次整改只读终审报告（review-fix2）

审查对象: 第二次整改提交 `16433ebd750f0f9208385734a04ee6d96c92a1f9`（`fix(3.5.37): P1-b 按冻结契约真实等待旧代退出`），父提交 `55da3c4`（第一次整改）。基线锚点: `55da3c4`；前两轮报告同目录 `review-p1b.md`、`review-fix.md`。
冻结契约: `docs/3.5.37-unattended-delivery-taskbook.md` §3.2（第 134-145 行）、§3.3（第 147-156 行）、§1.1（第 72 行「禁止两定义并存」、第 73-74 行门槛）、§3.4（第 153-155 行准入协议）。所有者裁决 A（生产真实等待旧代退出）。
方法: 独立只读实测（`git diff/show 55da3c4..16433eb`、`grep`、逐行核生产路径、实跑 `go test ./internal/gateway -count=1`），不信实施线 `logs/` 自述。等待期间 HEAD 恒为 `55da3c4`（18:09–18:38 多轮重试后新提交出现），终审全程 `git status --short` 为空、HEAD 为 `16433eb`，未改仓库。

## 结论: PASS

P1-4 真关闭：审查项 ①–⑦ 全部通过。被 `review-fix.md` 判定的双定义缺陷（生产走不等待的 `drainAtSyncBoundary`、测试走真实屏障）已消除——生产默认与 `TryComplete` 的 nil 回退都指向唯一的 `drainWaitForGenDone`，真实计数与准入门控均接入生产写入路径，30s/`freezeAt` 超时谓词在生产路径可达，两项冲突基线测试按等待语义改写且未删除，`handover.go`/`watch.go` diff 仍为 0，全包测试独立实跑绿。上一轮的自证式失实注释（`§5.5 第 5 步 / §8.3`）已随旧函数删除。

---

## 逐项核查（P1-4 是否真关）

### ① 生产构造默认 drain 是否真实等待 `<-oldGen.done` —— **PASS**

- `newHandoverController`（`handover_controller.go:206`）在构造末尾无条件赋值 `c.drain = c.drainWaitForGenDone`（`:223`），删除了原 `:213` 的 `c.drain = c.drainAtSyncBoundary`。该构造是唯一生产构造点（`stream.go:1119` 调用）。
- `TryComplete` 的 nil 回退同样改为 `drain = c.drainWaitForGenDone`（`:324-326`），不再回退到同步边界谓词；`c.drain == nil` 分支仅是防御性兜底，与生产默认指向同一函数。
- `drainWaitForGenDone`（`:405-452`）是真实等待：循环内先在 `writes()==0` 时非阻塞试读 `<-oldGen.done`（`:423`），未退出则落到 `select { case <-oldGen.done: ...; case <-time.After(drainPollInterval) }`（`:445-449`，`drainPollInterval=20ms`，`:60`）有界轮询直到旧代退出才返回 `true`——不再是旧定义「恰好关闭才顺手消费、绝不阻塞」。COMMIT 只在 `drain(oldGen)` 返回 `true` 后才发生（`:328-333`），超时返回 `false` 直接 `return false` 不进 COMMIT。
- 与基线 `55da3c4` 的 diff 证实：旧注释「生产默认走单流同步边界谓词；显式 `<-done` 等待只在注入端口后启用」已删除，改为「生产默认与任务书 §3.2/§3.3 一致」。

### ② `activeWrites` 是否真实计数非恒零、`admissionClosed` 是否被读门控 —— **PASS**

- 旧的恒零注入 `activeWrites: func() int { return 0 }`（`55da3c4` 的 `:210`）已删除；字段改为 `activeWriteCtr atomic.Int64`（`:196`），`writes()` 读真实计数 `int(c.activeWriteCtr.Load())`（`:397`）。
- 生产写入路径真实计数：`writeChunk` 入口在超长检查后调用 `ctrl.beginWrite()`，获准后 `defer ctrl.endWrite()`（`stream.go:1174-1177`）；`beginWrite` 做 `activeWriteCtr.Add(1)`（`handover_controller.go:375`）、`endWrite` 做 `Add(-1)`（`:383`）。`writeChunk` 的全部生产调用点（`stream.go:1316, 1323, 1390, 1411`）都经此计数，故计数随每次真实写块增减，不是恒零。单流下 `TryComplete` 只在完整 `writeChunk` 返回后的安全边界调用（`stream.go:1427, 1479`），此时计数通常已靠 `defer endWrite` 归零——与新注释所述一致——但屏障的真实等待体现在 `<-oldGen.done` 上（①）。
- `admissionClosed` 改为 `atomic.Bool`（`:199`），不再只写不读：`beginWrite` 先读门控 `if c.admissionClosed.Load() || c.state == hoStateQuarantined { return errAdmissionClosed }`（`:372`），FREEZE 置位（`:310`）、activate 失败回滚（`:315`）、COMMIT 后对新代重开（`:354`）。冻结任务书 §3.4「每代原子许可：`beginWrite` 获准才写，`endWrite` 释放」在生产写路径落地：FREEZE 后新写入一律被拒并以错误使 `writeChunk` 失败收尾，QUARANTINED 态同样拒写。

### ③ QUARANTINED 超时谓词 30s / `freezeAt` 是否在生产路径可达 —— **PASS**

- 冻结值：`drainTimeoutDefault = 30 * time.Second`（`:57`），生产构造强制 `drainTimeout: drainTimeoutDefault`（`:215`）；`drainWaitForGenDone` 在 `timeout <= 0` 时也回退到 30s（`:409-411`）。任务书 §3.3 要求「生产构造强制 30s」，满足。
- 时钟起点：`c.freezeAt = c.clockNow()` 在 FREEZE 关准入的同一临界区、置 `admissionClosed=true` 之后立即固定（`:310-311`），不是最后一次 `activeWrites` 变化时刻——与 §3.3「起点 = `HANDOVER_FREEZE` 关准入线性化点」逐字一致。
- 时钟来源：`newHandoverController` 现从 `gw.now` 注入（`:218-222`，`gw.now` 字段在 `gateway.go:71`、生产构造赋值 `time.Now` 于 `gateway.go:323, 378`），此前硬编码 `time.Now` 会使 fake clock 注入失效；现测试注入可达、生产为真实时钟。生产中 `onDrainWait == nil`（仅测试注入），屏障循环以真实时钟推进。
- 谓词可达：超时谓词 `now.Sub(c.freezeAt) > timeout && c.writes() > 0`（`:430`）保留冻结语义，两条件同真时 `state = hoStateQuarantined; return false`（`:431-432`）。新增的第二分支「旧代未退且已过截止（`activeWrites==0` 但 reader 仍在）同样不 COMMIT、进 QUARANTINED」（`:435-442`，先复检 `<-oldGen.done` 才判超时）不是放宽而是补强：旧代在 30s 内不退出时仍没进 COMMIT。两分支均只返回 `false`，`TryComplete` 据此不 COMMIT、不注册新代。
- 可达性论证：生产路径上，若旧 reader goroutine 因 Body 的 `Read` 永久阻塞（与两项改写测试的 gate 模型一致），`drainWaitForGenDone` 的轮询将跨越 30s 截止并依次命中上述分支进 QUARANTINED。路径不存在「到达不了超时分支」的旁路——唯一早退是 `oldGen==nil||oldGen.done==nil` 时返回 `writes()==0`（`:406-407`），对应无旧代可等，符合语义。

### ④ `drainAtSyncBoundary` 是否已删除或不可达（两定义并存消除）—— **PASS**

- `grep -rn drainAtSyncBoundary internal/` 全仓 **零命中**（含测试与注释）。函数定义已自 `handover_controller.go` 删除（`git diff` 中 `-func (c *handoverController) drainAtSyncBoundary` 为本轮唯一被删的函数），其失实注释「§5.5 第 5 步 / §8.3『接管路径不等待旧 reader 退出』」一并消失。
- 全仓 drain 定义只剩 `drainWaitForGenDone` 一个（`handover_controller.go:405`）。生产构造、TryComplete 回退、T07 测试三处引用同一函数；`review-fix.md` 曾指认的「全仓唯一 `c.drain = c.drainWaitForGenDone` 在测试文件」已不成立——现生产构造 `:223` 亦赋值该函数，测试侧改为只断言 `c.drain != nil`（见 ⑤）。
- 冻结任务书 §1.1:72「P1 显式裁定对齐计划定义，禁止两定义并存」的整改对象已消除。

### ⑤ 两冲突基线测试是否按等待语义改写且未被删除凑绿 —— **PASS**

对照 `55da3c4` 版本逐项 diff 核查，两项测试均保留函数名、保留原 fixture（`hobFixture`/`newHod2Sink` 等未改共用面），仅断言语义按所有者裁决 A 改写：

- `TestHandoverDoesNotBlockOnOldReaderExit`（`ho_missing_d2_test.go:189`，`55da3c4` 中存在）：原断言「客户端先拿满正文、旧 reader 仍阻塞」删除，改为先等 `old.closed && old.blocked`——即 FREEZE 已触达旧 Body——再以 400ms 窗口断言 `stream` 不返回、客户端未拿满正文、缓存未发布；释放 gate 后断言屏障放行、客户端拿满正文、缓存发布。函数名保留（语义已反转，文件名/注释明确记为「2026-12-22 改写」并引裁决 A 出处，非静默改名）。
- `TestRecoveryReleaseWaitsForAllReaderGenerations`（`ho_missing_c2_test.go:152`，`55da3c4` 中存在）：原「接管后客户端拿满、仅在退出屏障等旧代」删除，改为同款等待语义断言（屏障前 stream 不返回、缓存不发布、会话不释放；释放后正文完整并发布缓存）。`hoc2SessionBusy` 断言保留。
- `TestProbeSuccessDrainTimeoutNoEarlyCommit`（`handover_controller_test.go:257`）同步更新：旧的 `c.activeWrites = func() int { return 1 }` 恒假计数与手动 `c.drain = c.drainWaitForGenDone` 注入删除，改为真实计数 `c.beginWrite()` 构造活跃场景，并断言生产默认 `c.drain != nil`；新增 QUARANTINED 后 `beginWrite` 被拒的断言（②的门控证据），并以 `c.endWrite()` 清理后再关闭 `oldDone`。
- 未删除凑绿证据：`git diff 55da3c4..16433eb` 中被删的 `func` 仅 `drainAtSyncBoundary` 一个（生产代码），无任何测试函数被删；三项测试在 `55da3c4` 与 HEAD 均存在（逐文件 `grep -c "func <名>"` 对照一致）；改写都是「先断言屏障生效、后断言放行完成」的更强断言而非放宽，旧的「等待超时」`hobWait(12s, “…while old reader is still blocked”)` 目标已替换为屏障前置事件，不存在以删断言凑绿。

### ⑥ `handover.go` / `watch.go` diff 仍为 0 —— **PASS**

`git diff 55da3c4..16433eb -- '*handover.go' '*watch.go'` 输出为空（0 行）；`git diff --stat` 仅 5 个文件（`handover_controller.go`、`handover_controller_test.go`、`ho_missing_c2_test.go`、`ho_missing_d2_test.go`、`stream.go`），与 P1-b 白名单一致。两套速度门槛与两套样本门槛的数值（`handover.go:35, 38, 40, 341, 344, 408, 447-450, 550`；`watch.go:133-141, 167-175`）本轮零触碰。

### ⑦ 独立实跑 `go test ./internal/gateway -count=1` —— **PASS**

在 HEAD `16433eb`、`git status --short` 为空下独立实跑（不采用实施线日志）：

```
PATH=/opt/data/cache/scratch/toolchain/go/bin:$PATH TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false go test ./internal/gateway -count=1
ok  	github.com/zggnh12345/mirror-lens/internal/gateway	238.327s
RC=0
```

与基线单轮（任务书 §0.3：240.222s）无数量级回归；改写后的两项基线测试与 T07 在全包内一并通过，证明等待语义在单流集成面（`streamBody` 真实 reader gate）下自洽，不是仅在控制器单元层成立。

---

## 发现汇总

| 编号 | 项 | 结论 | 证据（HEAD 文件:行） |
|---|---|---|---|
| P1-4-① | 生产默认真实等待 | 关闭 | `handover_controller.go:223, 324-326, 405-452`（`< -oldGen.done` 等待 `:423, 437, 445`）；`stream.go:1119` |
| P1-4-② | 真实计数 + 准入门控 | 关闭 | `handover_controller.go:196, 368-375, 379-383, 397`；`stream.go:1174-1177`；门控读 `:372` |
| P1-4-③ | 30s / freezeAt 超时可达 | 关闭 | `handover_controller.go:57, 215, 218-222, 310-311, 409-413, 430-442`；`gateway.go:71, 323, 378` |
| P1-4-④ | 双定义消除 | 关闭 | `grep drainAtSyncBoundary` 全仓零命中；唯一 drain 定义 `handover_controller.go:405` |
| P1-4-⑤ | 基线测试改写未删除 | 关闭 | `ho_missing_d2_test.go:189`、`ho_missing_c2_test.go:152`、`handover_controller_test.go:257`；diff 无测试函数删除 |
| P1-4-⑥ | 门槛文件 diff 0 | 关闭 | `git diff 55da3c4..16433eb -- handover.go watch.go` 为空 |
| P1-4-⑦ | gateway 全包绿 | 关闭 | 独立实跑 `ok … 238.327s`，RC=0 |
| 观察-1 | `sent` 写所有权 | 未关闭（P2，非阻断，维持前轮） | `stream.go` 主循环写 `sent`，控制器只读观测；本轮未处理 |
| 观察-2 | 六态字符串标签无转移校验 | 未关闭（P2，非阻断，维持前轮） | `handover_controller.go` `state string` 直接赋值；本轮 `beginWrite` 新增 `state == hoStateQuarantined` 读点，但仍无统一转移校验 |

P0: 0；P1 阻断: 0（P1-4 七项全关）；P2 观察: 2（维持前轮判定，建议 G3 裁定）。

## 残留观察（非阻断，供后续线知悉）

- `drainWaitForGenDone` 在 `oldGen==nil || oldGen.done==nil` 时直接以 `writes()==0` 判定（`:406-407`）——无旧代可等时成立，但意味着若接线误把控制器用在没有 readerGen 的路径，屏障退化为仅计数谓词；当前单流接线恒有 `oldGen`，不构成本线缺陷。
- `beginWrite` 的 `errAdmissionClosed` 会使 FREEZE 期间到达的 `writeChunk` 整体失败（`stream.go:1174-1176` 直接返回错误）；由于 `TryComplete` 与 `writeChunk` 同在单流主循环同步执行，FREEZE 窗口内不存在并发 `writeChunk` 调用，该错误在生产实际不可达，仅作防御与测试断言点。若未来 P2 引入并发写者，需按 §3.4 重新定义该窗口的写语义。

（报告完。审查基线 `55da3c4` → 第二次整改 `16433eb`；全程只读，未改仓库；终审前后 `git status --short` 均为空，HEAD 未变。）
