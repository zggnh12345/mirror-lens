# G0 全仓代码取证 — B 线（B-01～B-09）复核报告

- **证据对象**：`/opt/data/cache/scratch/3.5.27-review/wt-g0-b`
- **基线核验**：`git -C <wt> rev-parse HEAD` = `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`（与任务书冻结 SHA 一致）；`git status --porcelain` = 空（启动、测试中、结束三次核验均为空）
- **版本常量**：`internal/version/version.go` → `const Version = "3.5.26"`（目标 3.5.27 尚未实施）
- **Go 工具链**：`/opt/data/cache/tools/go/bin/go`，`go version go1.27.3 linux/amd64`（真实可用，本报告所有测试均为真实执行）
- **性质**：只读事实取证。未修改 worktree 任何文件、未提交、未迁移、未部署。所有临时探针放在 worktree 外的 `/opt/data/cache/scratch/3.5.27-review/g0/`，通过 `go test -overlay` 映射为不存在的包内文件执行，执行后 `git status --porcelain` 仍为空。
- **方法论声明**：B 线原报告 `/opt/data/cache/scratch/3.5.27-review/line-B/report.md` 的结论属于**外部审查输入**，本报告逐项用当前基线真实代码与真实执行重证，不照抄其分类。任务书 §0.5 明确「设计修订阶段，尚不能据此认定 3.5.27 生产实现存在新增代码缺陷」；因此凡现状代码与任务书 G1 冻结要求存在差异者，一律定性为**设计缺口（G1 待冻结）**，不升格为 3.5.27 生产 bug；反之，也不因现有测试全绿而断言无缺陷。

---

## 0. 真实执行结果总表（命令 + 输出 + 退出码）

| 命令 | 真实结果 | 退出码 |
| --- | --- | --- |
| `go test ./internal/runner/ -count=1` | `ok github.com/zggnh12345/mirror-lens/internal/runner 7.088s` | 0 |
| `go test -race ./internal/runner/ -count=1` | `ok ... 30.670s` | 0 |
| `go test -race ./internal/runner/ -run 'TestConsensus|TestConsensusFixed|TestRoundLifecycle|TestRoundBarrier|TestCommitIfRoundValid|TestSlotInvalidate|TestP1_T19|TestP1_T41' -count=1` | `ok ... 1.287s` | 0 |
| `go test -overlay=<g0_overlay.json> ./internal/runner/ -run 'TestG0Forensic' -count=1 -v` | 4 个真实生产函数探针全部 PASS，详见下文各项 | 0 |

Overlay 探针文件：`/opt/data/cache/scratch/3.5.27-review/g0/g0_probe_test.go`；映射配置：`/opt/data/cache/scratch/3.5.27-review/g0/g0_overlay.json`。映射目标 `internal/runner/g0_forensic_probe_test.go` 在 worktree 磁盘上确认不存在（执行前后均 `ls` 报 `No such file`）。

---

## B-01 consensus 分母：调用方预筛动态缩小，`rd.candidates` 是死数据

- **来源**：B 线原报告 B-01（P1）；清单 B-01 [P1]。
- **文件:行号 + 函数**：
  - `internal/runner/runner.go:610-634` `consensus[T any](items []T, digest func(T) string) string`：分母 `len(items)`，空票 `d == ""` 只 `continue`、不缩小分母（:615-617，:623-631 注释自述）。
  - `internal/runner/runner.go:375-385` `(*Engine).Run` 共识阶段：`if v, ok := p.outcome.results["docker"]; ok && v.kind == "docker" && p.sl.epochSnapshot() == p.token.runGen { votes = append(...) }`，随后 `expected = consensus(votes, ...)`（:385）。
  - `internal/runner/coord.go:289-293` `(*sourceSlot).epochSnapshot`：持 `sl.mu` 读当前 `gen` 标量，注释明确「返回值使用瞬间可能过时，不得描述为跨 Source 快照」。
  - `internal/runner/round_lifecycle.go:18-38` `(*Engine).roundBegin`：`candidates: ids`（:25-31）构造冻结候选集合；`internal/runner/coord.go:147-155` `round.candidates []int64` 声明。
- **调用链/状态转换**：`Run(tier>=3)` → `EnabledSources` → `selected` 预筛（:291-320）→ `roundBegin(selected)` 冻结 `rd.candidates` → phase1 fanout（:350-367）→ `roundSeal`（:369-371）→ `epochSnapshot()` 逐 Source 过滤（:381）→ `consensus(votes)` 用 `len(votes)` 作分母。
- **全文检索证据**：`grep -rn '\.candidates' internal/runner/*.go | grep -v _test.go` 在配置好 `;` 分隔后输出仅有 `coord.go:144` 注释、`coord.go:149` 声明、`round_lifecycle.go:25/26/31/33` 构造；**生产代码零读取**。`rd.candidates` 确为死数据（仅 `TestRoundLifecycle:280` 在测试里断言 `len(rd.candidates)==2`）。
- **相关测试及真实执行**：`TestConsensusFixedDenominatorNoShrinking`（`internal/runner/consensus_fixed_test.go:9-25`）断言 `consensus(["a","a","",""])==""` 等，但只固定**函数内部**分母；`TestConsensusRequiresStrictMajority`。overlay 真实生产函数探针 `TestG0ForensicDenominator` / `TestG0ForensicPrescreenShrinksDenominator` 输出：
  ```
  consensus([A,A,"",""])=="" (len=4, threshold=3 -> need 3) ; consensus([A,A])=="A" (len=2 -> need 2)
  epochSnapshot=9 tokenRunGen=8 -> prescreen keeps vote=false
  caller prescreen votes=[A,A] consensus="A" ; frozen 4-candidate denominator would reject
  ```
- **触发条件/影响范围**：4 候选中 2 个在探测期间被管理操作失效 → `epochSnapshot` 不等 → 2 票整票不进 `votes` → `consensus([A,A])` 以 2 为分母、`2*2>2` 成立，钉死一个只有 2 票的 digest；若按冻结 `rd.candidates` 分母 4 则应拒绝（`2*2=4<=4`）。M2/M3 若把同 Node 多 Endpoint 结果分别 append 进 `votes`，分母/分子进一步漂移，直接破坏「一 Node 一票」。
- **证据强度限定**：`TestG0ForensicPrescreenShrinksDenominator` 是**生产函数组合探针**——直接调用 `epochSnapshot()`、手工模拟调用方的代次比较、手工构造两张有效票、再调用 `consensus()`；它**没有执行完整 `Engine.Run()` 的端到端调用链**。B-01 的证据强度为「生产函数组合探针 + `runner.go:375-385` 真实调用点静态核验」，不得描述为完整生产调用链的端到端动态验证。代码事实由静态调用点与函数本体证据独立支撑，不依赖该探针的端到端性。（B-02/B-03 的 overlay 探针则直接调用生产函数验证覆盖/双提交，属直接验证，不受本限定影响。）
- **不确定性/边界**：`epochSnapshot` 预筛是 3.5.26 已验收的「逐 Source 局部有效性」语义（runner.go:626-630 注释自述，不承诺跨 Source 原子快照）；任务书 §6.6 第 5 条要求「分子与分母必须基于同一份冻结参与集合」是 **G1 冻结项**。因此本条是相对 §6.6 的设计缺口，不是 3.5.26 既有生产 bug。
- **结论**：**部分成立** — 代码事实全部成立（`len(items)`、调用方预筛缩小、`rd.candidates` 死数据均证实）；「破坏冻结参与集合」是相对任务书冻结要求的推论。
- **分类**：**设计缺口**（含测试缺口成分：固定分母单测无法拦截调用方缩小）。

---

## B-02 roundRegister 覆盖写

- **来源**：B 线原报告 B-02（P1）；清单 B-02 [P1]。
- **文件:行号 + 函数**：`internal/runner/round_lifecycle.go:45-66` `(*Engine).roundRegister`，写入点 `:59` `rd.members[id] = roundMember{baseURL: baseURL, gen: gen}`；调用点 `internal/runner/p0_1_pipeline.go:100-103`（持 `sl.mu` 后调用）。
- **调用链/状态转换**：`collectOneWithRound` → `tryStartTicket`（coord.go:67-82，attempt++）→ `sl.mu.Lock()` → `roundRegister` → 校验 `activeRound==rd && !sealed && valid`（:51-58）→ **无条件**写 `members[id]` 并回写 `tk.member/bound`（:59-64）→ 返回 true。全文检索 `grep -n 'members' internal/runner/*.go | grep -v _test.go` 仅 `coord.go:173`（读）与 `round_lifecycle.go:59`（无条件写），**无 `if _, exists := rd.members[id]; exists { return false }` 检查**。
- **相关测试及真实执行**：`TestRoundLifecycle`（`coord_test.go:276-316`）注册 id=1 和 id=2 两个不同 ID，未覆盖「同 id 二次注册」；七类拒绝用例（`TestCommitIfRoundValidRejections:146-191`）无「已注册成员再注册」场景。overlay 真实生产函数探针 `TestG0ForensicRoundRegisterOverwrite` 输出：
  ```
  register#1 ok=true baseURL=https://first.example ; register#2 ok=true baseURL=https://second.example ; final member={baseURL:https://second.example gen:0}
  ticket#1 member={baseURL:https://first.example gen:0} -> baseURL mismatch with final member (would be rejected)
  ```
- **触发条件/影响范围**：同一 Round 未 seal 时同一 `sourceID` 注册两次 → 后者覆盖前者；先注册任务票据的 `baseURL` 与最终成员不符，`commitIfRoundValid` 第③步 `m.baseURL != tk.member.baseURL` 拒绝旧任务（这一层安全）。若覆盖发生在 `gen` 相同、`attempt` 不同的 rerun（seal 前派发），两个票据都能通过第③步，结合 B-03 可双次提交。任务书 §6.5 R2-10 要求「第二个 Endpoint 的注册必须返回 false」、§6.6「每 Node 每轮最多一个成员」，当前代码未提供该行为。
- **边界**：3.5.26 单飞 + `invalidateLocked` 清 `inflight` 使同 id 双注册窗口很窄；本报告未声称在现有生产路径中稳定复现「同 gen 不同 attempt 双注册」（属 G1 待冻结时序）。
- **结论**：**成立** — 覆盖写代码事实、缺乏重复注册检查、现有测试不覆盖均已证实；风险本身是相对多 Endpoint 模型的设计缺口。
- **分类**：**设计缺口**。

---

## B-03 commitIfRoundValid 一次性提交位缺失

- **来源**：B 线原报告 B-03（P1）；清单 B-03 [P1]。
- **文件:行号 + 函数**：`internal/runner/coord.go:247-284` `(*sourceSlot).commitIfRoundValid`；`round` 结构 `coord.go:147-155` 字段仅 `id/candidates/ruleVersion/members/barrier/sealed/valid`；`roundTicket` `coord.go:177-185`。
- **调用链/状态转换**：`commitAndFinish`（`p0_1_pipeline.go:145-179`）→ `commitIfRoundValid(gen, attempt, tk, fn)` 四步校验：① `sl.gen==gen && sl.attempt==attempt`（:253）② `rd.id==tk.id && rd.valid`（:267）③ `memberTicket` + baseURL/gen 匹配（:271-274）④ `m.gen==sl.gen`（:276）→ 持 `sl.mu + barrier.RLock` 执行 `fn`（`commitWithToken`：AddCheck/TouchProbe/CommitHubProbe 至 COMMIT）→ 返回 `(accepted, committed, err)`。**四步中无任何「该 (roundID, sourceID) 是否已提交」检查**，round 结构无 `committed/voted` 集合。
- **全文检索证据**：`grep -n 'committed\|voted\|committedOnce\|hasVoted' internal/runner/coord.go internal/runner/round_lifecycle.go` 只命中 `commitIfRoundValid` 的返回参数命名（:241-249），无状态位。
- **相关测试及真实执行**：`TestCommitIfRoundValidAccepts`（`coord_test.go:195-231`）只调用一次并断言 `calls==1`；`TestCommitIfRoundValidBarrierCoversCommit`（:235-273）证明 barrier 读锁覆盖 COMMIT 窗口，但不涉及二次提交。overlay 真实生产函数探针 `TestG0ForensicDoubleCommit` 输出：
  ```
  commit#1 accepted=true committed=true err=<nil> ; commit#2 accepted=true committed=true err=<nil> ; fn calls=2
  ```
- **触发条件/影响范围**：同一 Round 内两个有效票据（B-02 覆盖或 M3 竞争）可各自调用 `commitIfRoundValid` 成功 → 同一 Node 重复投票、重复写 checks/health/status。任务书 §6.6「Node 级结果提交：每 Round 只能成功一次；线性化点为 `commitIfRoundValid`」当前不满足。
- **边界**：3.5.26 路径中 `settler.once`（`p0_1_engine.go:96-109`）保证单任务只收尾一次，`finishWithTicket` 防 ABA；缺口只在「多任务同 Node 同 Round」暴露，正是 M2/M3 要引入的场景。
- **结论**：**成立** — 无一次性状态、同票据双次提交均被真实执行证实。
- **分类**：**设计缺口**。

---

## B-04 双层代次（Node/Endpoint）未实现

- **来源**：B 线原报告 B-04（P1）；清单 B-04 [P1]。
- **文件:行号 + 函数**：
  - `internal/runner/coord.go:19-27` `sourceSlot`：`gen`（运行代次）、`attempt`（任务实例）、`inflight/rerun/cancel` 单层。
  - `coord.go:135-139` `roundMember{baseURL, gen}`（地址快照 + 单 gen）；`coord.go:177-185` `roundTicket{rd,id,sourceID,member,bound}`。
  - `coord.go:247-284` 提交守卫四步（见 B-03）。
  - `internal/runner/p0_1_engine.go:63-72` `probeRunToken`：`runGen/attempt/baseURL/gens/host→policy_gen/round`，无 Endpoint ID/gen。
  - `internal/store/hubcommit.go:149-155`（`BaseURLSnapshot` 守卫）、`:720-749`（`policy_gen` 守卫）。
  - `internal/endpoint/endpoint.go:45-51`：Endpoint 是地址身份值对象，无 ID/gen；文件头注释「本包只做解析与规范化，不做网络访问」。
  - `internal/store/schema/canonical.sql`：全文无 `endpoint` / `node` 表或列。
- **证据**：`grep -rni 'endpoint_gen\|node_gen\|Endpoint generation\|Node generation' internal/ --include='*.go'` → 零匹配（在设置正确分隔符后确认）；`grep -ni 'endpoint\|node' internal/store/schema/canonical.sql` → 零匹配。
- **相关测试及真实执行**：`TestP1_T19_SameGenDifferentAttempt`（`p0_1_acceptance_test.go:69-82`）验证同 gen 不同 attempt 的 ABA 防护；`TestP1_T42_RoundTicketMemberBinding`（`p0_1_round_host_test.go:301`）验证票据成员绑定。这些测试都在**单层**模型内，不覆盖双层。
- **调用链/状态转换**：票据身份 = `(sourceID, runGen, attempt, baseURL, gens{host→policy_gen}, roundTicket{rd,id,sourceID,member{baseURL,gen},bound})`。提交时同时验证：槽位 gen/attempt（Node=Source 层）、Round 成员 baseURL/gen（地址层）、Store 事务内 `BaseURLSnapshot` 与 `policy_gen`（Host 层）。**无独立 Endpoint ID / Endpoint generation 维度**。
- **影响范围**：任务书 §6.4 要求五层身份（Node gen、Endpoint gen、task attempt、Round ID、Endpoint selection identity），§6.5 要求提交守卫同时验证 Node 身份+Node gen 与 Endpoint 身份+Endpoint gen。若 M2 让 Node/Endpoint 共用 `slot.gen`：只查 Node gen 会放行「被删除/改址 Endpoint 的迟到结果」；只查 Endpoint gen 会放行「Node 整体状态变化后的旧结果」。`BaseURLSnapshot` 是字符串快照，无法区分「同 Origin 删后重加的新 Endpoint」。
- **结论**：**成立** — 现状确为单层 Source gen + attempt + Host policy_gen，无 Node/Endpoint 双层；任务书 §6.4 自述此为其明确标注的「G1 待冻结设计不变量，不是 3.5.26 既有实现事实」。
- **分类**：**设计缺口**。

---

## B-05 双层健康状态机不存在，反向写回风险

- **来源**：B 线原报告 B-05（P2）；清单 B-05 [P2]。
- **文件:行号 + 函数**：
  - `internal/store/schema/canonical.sql`：`source_health` PK `(source_id, family)`（:258-265）、`source_health_archive` PK `(source_id, family, batch)`（:267-276）、`source_health_scope` PK `(source_id, family, scope, gen)`（:278-287）、`breaker_state` PK `(source_id, kind)`（:381-389）、`registry_host_recovery` PK `(source_id, family, scope)`（:289-303）——全部 Source 维度，**无 `endpoint_id` 列**。
  - `internal/store/hubcommit.go:354-370` `noteProbeConn`：写 `source_health` / 按 family/scope 写 `source_health_scope`（Source 级）。
  - `internal/store/hubcommit.go:481+` `computeHubStatus`：按 Source 聚合算最终 status。
  - `internal/store/commit.go:225-260`：`CommitHubProbe` 事务内 health 写入与 scope 派生。
  - `internal/store/hostcaps.go:451-454` `AddSourceHost` 内 `DELETE FROM source_health_scope WHERE source_id=? AND family='registry' AND scope=?`（Host 维度清理）。
- **调用链/状态转换**：`CommitHubProbe` 对 `in.Results` 每 kind 调 `noteProbeConn` → 写 Source 级 health → `computeHubStatus` 聚合为 Source 的 `status`。无 Endpoint 健康表、无 Node 聚合层。
- **相关测试及真实执行**：`TestApplyRecordsPerProtocolHealth`、`TestOutcomeInconsistentBlocksAndBacksOff`、`health_scope_test.go`、`TestP1_T15_*` 覆盖**现有 Source/family/scope** 健康语义；全量 `go test ./internal/runner/ -count=1` 与 `-race` 均 PASS（见总表），但这些测试不覆盖任何 Endpoint 维度。
- **触发条件/影响范围**：任务书 §4.5 D2 / §11 要求 Endpoint 独立健康 + Node 聚合健康两层，并明确禁止「Node 聚合健康反向写回 Endpoint 健康状态，造成状态污染」。M2 若直接把 `source_health` 当 Endpoint 健康复用，或 `AddSourceHost` 这类 Host 级写路径按 `source_id` 清 health_scope，就会污染另一 Endpoint 的状态；「A 失败 B 成功不得简单判 Node 失败」在当前表结构下无法表达。
- **结论**：**成立** — 双层健康表/状态机不存在、现有表均为 Source 维度均已证实；反向写回是**未来复用时的设计风险**，当前代码中没有「Node 聚合写回 Endpoint」的路径（因为根本没有 Endpoint 层），不应当成 3.5.26 生产 bug。
- **分类**：**设计缺口**。

---

## B-06 三层并发配额未落地

- **来源**：B 线原报告 B-06（P2）；清单 B-06 [P2]。
- **文件:行号 + 函数**：
  - `internal/runner/runner.go:34` `Options.Concurrency`（注释「同时探测的源数量」）、`:49-51` 默认 8、`:351` `sem := make(chan struct{}, e.opt.Concurrency)`、`:358-365` fanout goroutine 内 `sem <- struct{}{}` / `defer <-sem`。
  - `internal/runner/runner.go:67-68` `Engine.inflight/queued`、`:252-272` `Run` 的**整轮**单飞（不是全局任务配额）。
  - `internal/runner/coord.go:70-81` `tryStartTicket` per-Source 单飞。
  - `internal/runner/hostprobe.go:47` `Options.Concurrency`、`:128-129` 默认 **2**、`:210` 独立 `sem`、`:212-224` Host 探测 fanout（与 Run 的 sem 不是同一个）。
  - `internal/runner/p0_1_engine.go:123-145` `launchProbe`、`:151-175` `dispatchRerun`：直接 `go func(l lease)`，**不经 `sem`**，只取 `activeRuns` 生命周期租约（`runner.go:87` WaitGroup，供 `Close` 等待，不是配额）。
  - `internal/runner/p0_1_pipeline.go:36-58` `probeAll` 按协议 kind 并发，无 Endpoint 维度。
- **证据**：`grep -rn 'Concurrency\|sem :=\|sem <-\|make(chan struct{}' internal/runner/*.go | grep -v _test.go` 只见 runner.go 的 sem 与 hostprobe.go 的独立 sem；无 `K_node`、无单 Endpoint 配额原语。
- **相关测试及真实执行**：`TestP1_T02_UnifiedEntryNoConcurrentStart`、`TestP1_T01_T07_RerunMergeHighestTier`、`TestHostProbeScanDoesNotDuplicateInflight` 覆盖**单飞与去重**，不覆盖三层配额；全量 runner 测试 + race PASS（见总表）。
- **触发条件/影响范围**：任务书 §6.2 定义三层（`N_global` 全局探测任务、`K_node` 候选 2、单 Endpoint 1）及「取消不等于释放」「旧任务失效但 goroutine 未退出仍计入配额」。现状：全局只有 Run fanout 的 sem（默认 8）与 HostProbe 另一个 sem（默认 2）两套预算；`launchProbe`/`dispatchRerun` 起的 goroutine 完全不占 sem；无 Node/Endpoint 层上限。M3 有限竞争下无法证明 `K_node`，也无法证明多 Node 故障切换有统一全局 fanout 限制与调度公平性。
- **结论**：**成立** — 三层配额（全局/Node/Endpoint）中只有近似全局的 Run fanout 信号量，Node/Endpoint 层不存在；多入口预算不统一。
- **分类**：**设计缺口**。

---

## B-07 AddSourceHost 放弃 Round guard，线性化顺序不完整

- **来源**：B 线原报告 B-07（P2）；清单 B-07 [P2]。
- **文件:行号 + 函数**：
  - `internal/runner/manage.go:36-39` 注释：`withRound=false` **只用于 AddSourceHost（C8 明确不取 Round 共享许可）**。
  - `manage.go:44-87` `coordinateSource`：`:58-64` 仅 `withRound` 时 `acquireRoundGuard`；`:75-78` COMMIT 后 `invalidateLocked()` + `guard.commit()`（`guard.commit()` 才置 `rd.valid=false`，见 `round_invalidate.go:69-76`）。
  - `manage.go:194-204` `(*Engine).AddSourceHost`：`coordinateSource(id, false, false, false, ...)`（`:197`）——全文唯一 `withRound=false` 入口（`grep -n 'coordinateSource(' manage.go` 确认其余 6 处均 `true`）。
  - `internal/store/hostcaps.go:395-460` `(*Store).AddSourceHost`：`beginImmediate` 单事务内 `policy_gen=policy_gen+1`（:435-441）、caps `effective_status` 重置（:446-450）、`DELETE source_health_scope`（:451-454）等。
  - `internal/store/hubcommit.go:720-749` `policy_gen` guarded 写回 + `BaseURLSnapshot` 守卫（:149-155）。
- **调用链/状态转换**：`AddSourceHost` → 持 `sl.mu` → Store 事务（`policy_gen++`）→ `invalidateLocked()`（`gen++`/`cancel`/清 `inflight`）→ **不取 `roundGate`/`barrier`、不置 `rd.valid=false`**。提交方 `commitIfRoundValid` 走 `sl.mu → barrier.RLock`，**不取 gate**。因此「失效方（AddSourceHost）」与「提交方（commitIfRoundValid）」之间没有共享 `barrier` 线性化点。
- **相关测试及真实执行**：`TestP1_T41_AddSourceHostF1Race`（`p0_1_round_host_test.go:129-259`）真实并发 AddSourceHost 与 ChangeEndpoint + 在途探测，断言旧探测 `checks`/`hubCommit` 均为 0、最终 realm/base_url 正确；该测试在本次全量与 `-race` 运行中 PASS。它证明 **Store 层 `policy_gen` 守卫对该特定路径等价覆盖了内存侧 Round 未失效的缺口**。
- **触发条件/影响范围**：Round 成员的 Host 策略在探测期间被 `AddSourceHost` 改变时，内存 `rd.valid` 仍为 true；不依赖 `policy_gen` 的写入路径缺少 Round 屏障。任务书 §6.7 要求「失效方和提交方存在明确的线性化顺序」，此处顺序不完整。
- **结论**：**部分成立** — `withRound=false` 主动放弃 Round guard、内存侧不置 `rd.valid=false` 的代码事实成立；但 Store 层 `policy_gen`/`BaseURLSnapshot` 守卫对已测路径提供等价保护，原 B 线所称「线性化不完整」的影响范围需限定为「不经过 policy_gen 守卫的路径」。C8 冻结裁定明确「不取 Round 共享许可」，其完整等价性论证本报告未读到裁定全文（与 B 线同样标注为待确认）。
- **分类**：**设计缺口**（相对 §6.7 的线性化要求；非 3.5.26 生产 bug）。

---

## B-08 取消与释放：goroutine / 配额 / 重跑信号回收

- **来源**：B 线原报告 B-08（P2）；清单 B-08 [P2]。
- **文件:行号 + 函数**：
  - `internal/runner/coord.go:109-118` `invalidateLocked`：`gen++`、`cancel()`、`inflight=false`（:115）、`rerun=false`（:116）、`rerunTier=0`（:117）——**取消立即释放槽位所有权**。
  - `coord.go:194-203` `setCancelWithTicket`（票据不符立即执行 cancel）；`:209-220` `finishWithTicket`（旧票据 no-op）。
  - `internal/runner/p0_1_engine.go:86-109` `settler.once` 恰好一次收尾、`:104-107` 仅 `ok&&rerun` 才 `dispatchRerun`；`:123-145` `launchProbe`、`:151-175` `dispatchRerun` 用 `acquireLease`/`defer l.release()`（生命周期租约，`Close` 用 `activeRuns.Wait()` 等待，见 :43-60）。
  - `internal/runner/manage.go:165-181` `Wake`：idle 分支 `launchProbe`，inflight 分支 `markRerunLocked` 合并。
  - `internal/runner/runner.go:358-365` fanout goroutine 内 `sem <- struct{}{}` / `defer <-sem`（配额随 goroutine 退出释放，但只对 `Run` 的 fanout 有效）。
- **调用链/状态转换**：管理变更 → `invalidateLocked` 取消 ctx 且立即 `inflight=false/rerun=false` → 旧 goroutine 可能仍在 `probeAll` 网络阶段 → 新任务可立即 `tryStartTicket`。旧票据 `finishWithTicket` no-op、`commitIfRoundValid` 因 gen 不符拒绝、`rerun` 已清不会误派发——**这部分当前实现正确**。但旧 goroutine 仍占 `Run` fanout 的 `sem` 直到退出（无硬上限，仅 `e.opt.Timeout` 默认 45s 的 ctx 截止），`launchProbe`/`dispatchRerun` 起的 goroutine 根本不占 `sem`。
- **相关测试及真实执行**：`TestSlotInvalidateAdvancesGen`、`TestSlotInvalidateCancelsNetwork`、`TestP1_T33_InvalidateClearsRerun`、`TestP1_T04_T19_FinishTicketABA`、`TestP1_T27/T28_*PanicSettles`、`TestP1_T30_CloseBarrier`、`TestP1_T09_T23_LifecycleCancel` 覆盖现有单实例回收语义；全量 runner 测试 + `-race` PASS（见总表）。
- **触发条件/影响范围**：任务书 §6.2 要求「旧任务失效但 goroutine 未退出时仍计入配额」「取消不等于释放」「Endpoint 删除后槽位在请求结束后释放」。现状槽位在取消时即释放（符合 3.5.26 契约），但生命周期 WaitGroup 只用于 `Close` 收敛、不是配额；M3 有限竞争下可能出现实际并发超过 `K_node`。
- **结论**：**部分成立** — 代码事实（取消立即释放槽位、配额未绑定 goroutine 退出、`launchProbe`/`dispatchRerun` 不经 sem）成立；但「旧任务迟到结果污染」在当前单实例路径已被票据/gen 机制正确防护，问题只在多 Endpoint/多层配额模型下暴露。
- **分类**：**设计缺口**。

---

## B-09 关键竞态测试缺口

- **来源**：B 线原报告 B-09（P2）；清单 B-09 [P2]。
- **现有测试覆盖（实测命令输出）**：`grep -rhoE '^func (Test|Benchmark)[A-Za-z0-9_]+' --include='*_test.go' internal/runner | ... | sort -u` 得到 140+ 个测试名，其中与本线直接相关的：
  - `TestConsensusFixedDenominatorNoShrinking`（函数内固定分母）、`TestConsensusRequiresStrictMajority`；
  - `TestRoundLifecycle`（仅不同 id 注册）、`TestRoundBarrier`、`TestCommitIfRoundValidRejections`（七类拒绝）、`TestCommitIfRoundValidAccepts`（单次调用）、`TestCommitIfRoundValidBarrierCoversCommit`；
  - `TestP1_T19_SameGenDifferentAttempt`、`TestP1_T41_AddSourceHostF1Race`、`TestP1_T42_RoundTicketMemberBinding`、`TestP1_T39_ArchivedRoundTicketNotInConsensus`、`TestSlotTryStartMergesRerun`、`TestP1_T30_CloseBarrier` 等。
  - 真实执行：`go test ./internal/runner/ -count=1` → ok 7.088s；`go test -race ./internal/runner/ -count=1` → ok 30.670s；overlay 4 个取证探针全部 PASS。**全绿只证明现有断言通过，不证明缺失场景无缺陷。**
- **缺口（对照 B-01/B-02/B-03）**：
  1. 无「同 id 二次 `roundRegister` 必须返回 false / 先注册优先」断言；
  2. 无「同 Round 同票据二次 `commitIfRoundValid` 第二次被拒」（一次性提交位）断言；
  3. 无「调用方 `epochSnapshot` 预筛后分母仍等于冻结参与集合」的端到端断言（`TestConsensusFixedDenominatorNoShrinking` 只测函数内部）；
  4. 无「同 Node 多 Endpoint 结果不增加投票权重」断言（当前无 Endpoint 概念）；
  5. 无 Node gen + Endpoint gen 双层同时校验的守卫断言（当前无双层）。
- **触发条件/影响范围**：M2/M3 实施后，上述竞态无回归保护；B-01/B-02/B-03 的缺口不会被现有门禁拦截。任务书 §24.6.3 规定本线只写报告、不建 `_test.go`，故本报告只记录断言建议（G1/G2 阶段补）。
- **结论**：**成立** — 现有测试确实不覆盖三项核心竞态；真实执行结果证明现有门禁全绿但不构成缺失场景的通过证据。
- **分类**：**测试缺口**。

---

## 补充：全仓并发/代次/Slot/Round/健康的未覆盖关联风险（6 项）

1. **Engine 整轮单飞成为全局串行点**（`runner.go:252-272`）：`e.inflight` 使任意 tier 的 `Run` 全局同时只有一轮；多 Node 场景中一个慢 Node 的探测会推迟其它 Node 的 Round 开始/提交。与 §6.2「一个 Node 的多个 Endpoint 不挤占其他 Node 的调度公平性」的验证需求相关，当前无公平性测试。
2. **两套独立全局并发预算**（`runner.go:351` 的 Run sem 默认 8；`hostprobe.go:210` 的 HostProbe sem 默认 2）：两者互不感知，合计 fanout 无统一上限；多入口同时高负载时缺少 `N_global` 语义。
3. **`activeRuns` 是生命周期计数而非配额**（`p0_1_engine.go:21-39`、`runner.go:87`）：`Close` 会等待所有在途 goroutine（:43-60），但取消路径无硬超时（仅 `e.opt.Timeout` 默认 45s），与「取消不等于释放」的配额语义不是同一原语。
4. **`roundMember` 无 Endpoint 选择身份**（`coord.go:135-139` 仅 `{baseURL, gen}`）：字符串 `baseURL` 无法区分「同 Origin 删除后重加的新 Endpoint」，B-04 的双层身份缺口在 Round 成员层的具体表现。
5. **`rd.candidates` 死数据的未来误用风险**（`round_lifecycle.go:31` 构造、生产零读取）：G1 若把 consensus 接到 `rd.candidates`，必须同时保证预筛后的票集合与分母来自同一快照，否则 B-01 会换个入口复现。
6. **单实例假设与测试注入缝**（`coord.go:16`「单实例部署假设：内存代次只保证单进程内顺序」；`runner.go:96-100` `e.test` / `probeFn` 生产约定为 nil）：多进程部署下所有内存 gen/ticket 守卫失效，任务书 §6.7 未覆盖跨进程线性化；测试注入缝靠约定而非运行时强制，误设置可改变 consensus/commit 行为（低概率，记录为残余风险）。

---

## 结论统计

| 结论 | 项 |
| --- | --- |
| 成立 | B-02, B-03, B-04, B-05, B-06, B-09（6 项） |
| 部分成立 | B-01, B-07, B-08（3 项） |
| 不成立 | 0 |
| 证据不足 | 0（C8 裁定全文未读仅影响 B-07 影响范围界定，不影响其代码事实结论） |

| 分类 | 项 |
| --- | --- |
| 设计缺口 | B-01～B-08（8 项） |
| 测试缺口 | B-09（1 项） |
| 生产代码缺陷 | 0（全部为相对任务书 G1 冻结要求的设计差异；3.5.27 生产代码尚不存在） |

**总判定**：9 项核验项中，6 项成立、3 项部分成立；无一项被定性为 3.5.27 生产代码缺陷。全部发现均为「当前 3.5.26 基线代码与任务书 G1 待冻结不变量之间的差异」，符合任务书 §0.5 的阶段约束。真实 Go 执行（全量 runner 测试、竞态测试、overlay 生产函数探针）为 B-01/B-02/B-03 提供了函数级运行证据，同时确认现有测试全绿不能替代 G1 冻结后的回归覆盖。
