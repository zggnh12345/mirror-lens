# 3.5.36 G0 任务 C（一）：probe 结算矩阵（只读取证）

- 基线：`89b077a31f0a483de9c39e6dd25c10cf2ebc8786`，版本常量 `3.5.35`（BRIEF.md:4；taskbook §2.1:69-70）。
- 仓库：`/opt/data/cache/scratch/ml-3.5.36/repo`，本次只做 `read_file`/`search_files`/`grep -n`，未写入、未提交。
- 行号均来自实际 `grep -n` / `read_file` 输出；无法在基线代码中验证的项显式标 `NOT_VERIFIED`。
- 契约依据：`BRIEF.md` 铁律 1–3（11-13 行）、taskbook §8.1（389-399 行）、§8.2（401-407 行）、§10 第 7 项（489 行）、§2.4（104-112 行）。

---

## 1. 全量调用点/定义清单（grep 证据）

检索命令：`grep -rnE '\b(probeSettlingBody|ReserveProbe|SettleProbe|ReleaseProbe|rangeReq)\b' --include='*.go' . | sort`（只读）。

### 1.1 `probeSettlingBody`（7 处，全部在 `internal/gateway/`）

| file:line | 性质 | 摘录 |
|---|---|---|
| `internal/gateway/parallel.go:1156` | 注释 | `// probeSettlingBody 把直连派发的探测结算延后到正文真正读完：` |
| `internal/gateway/parallel.go:1159` | **定义** | `type probeSettlingBody struct {` |
| `internal/gateway/parallel.go:1170` | 方法 | `func (b *probeSettlingBody) settle(ok bool) {` |
| `internal/gateway/parallel.go:1183` | 方法 | `func (b *probeSettlingBody) Read(p []byte) (int, error) {` |
| `internal/gateway/parallel.go:1198` | 方法 | `func (b *probeSettlingBody) Close() error {` |
| `internal/gateway/parallel.go:1245` | **构造点 1**（`rangeReq`） | `resp.Body = &probeSettlingBody{` |
| `internal/gateway/blob_recovery.go:1167` | **构造点 2**（`recoveryFetch`） | `resp.Body = &probeSettlingBody{` |

结论：**全仓没有测试文件直接引用 `probeSettlingBody`**（grep 结果仅上述 7 行，无 `*_test.go`）；其并发结算行为在本基线无具名测试覆盖（`NOT_VERIFIED` 是否存在隐式 race 回归保护）。

### 1.2 `rangeReq`（9 处）

| file:line | 性质 | 摘录 |
|---|---|---|
| `internal/gateway/parallel.go:1208` | **定义** | `func (g *Gateway) rangeReq(ctx context.Context, plan *adapter.Plan, u *url.URL, from, to int64, sourceID int64, logicalHost string) (*http.Response, error) {` |
| `internal/gateway/parallel.go:241` | 调用 | `resp0, err := g.rangeReq(ctx, plan, srcs[0].t.u, 0, firstLen-1, sourceIDFor(srcs[0].t), ...)` |
| `internal/gateway/parallel.go:808` | 调用（`probeTarget`） | `resp, err := g.rangeReq(ctx, plan, t.u, 0, 0, sourceIDFor(t), ...)` |
| `internal/gateway/parallel.go:1068` | 调用（`parChunk`） | `resp, err := g.rangeReq(actx, plan, a.u, off, off+length-1, a.sourceID, ...)` |
| `internal/gateway/midparallel.go:151` | 调用 | `resp0, err := g.rangeReq(requestCtx, plan, srcs[0].t.u, sent, sent+firstLen-1, ...)` |
| `internal/gateway/official_parallel.go:42` | 调用（`sourceID=0`） | `resp, err := g.rangeReq(ctx, plan, plan.Upstream, 0, 0, 0, plan.LogicalHost)` |
| `internal/gateway/official_parallel.go:210` | 调用（`sourceID=0`） | `resp, err := g.rangeReq(ctx, plan, plan.Upstream, off, total-1, 0, plan.LogicalHost)` |
| `internal/gateway/official_parallel.go:256` | 调用（`sourceID=0`） | `resp, err := g.rangeReq(ctx, plan, plan.Upstream, off, off+ln-1, 0, plan.LogicalHost)` |
| `internal/gateway/parallel.go:1206` | 注释 | `// rangeReq 发一个带 Range 的上游请求。` |

重要区分：`rangeReq` 只在 `sourceID != 0 && g.sched != nil` 时 `ReserveProbe` 并包装 `probeSettlingBody`（`parallel.go:1230-1236`、`:1239-1257`）。因此 `official_parallel.go:42/210/256` 三处（`sourceID=0`）**不产生** probe 结算。

```go
// internal/gateway/parallel.go:1230-1257
1230| var cand *scheduler.Candidate
1231| if sourceID != 0 && g.sched != nil {
1232|     cand = &scheduler.Candidate{ID: sourceID}
1233|     if !g.sched.ReserveProbe(ctx, plan.Sched(), cand) {
1234|         return nil, errProbeBusy
1235|     }
1236| }
1237| kind := plan.Sched()
1238| resp, err := g.cli.Do(req)
1239| if cand != nil {
1240|     switch {
1241|     case err != nil:
1242|         g.sched.ReleaseProbe(kind, cand)
1243|     case resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent:
1244|         // 头部成功只代表可以开始读；结算留到正文读完/短读/关闭。
1245|         resp.Body = &probeSettlingBody{ ... remain: resp.ContentLength, known: resp.ContentLength >= 0 }
1254|     default:
1255|         g.sched.ReleaseProbe(kind, cand)
1256|     }
1257| }
```

### 1.3 `ReserveProbe`（定义 1 + 生产调用 5 + 测试调用若干）

- 定义：`internal/scheduler/scheduler.go:615`（注释 610-614），令牌写回 `c.ProbeTok` 在 `:658`，`KeepProbe` 时**不**挂 ctx 自动回收在 `:660-667`。
- 生产调用：`internal/gateway/blob_recovery.go:1156`、`internal/gateway/gateway.go:2028`（`probeGate`）、`internal/gateway/gateway.go:2085`（`openUpstreamAs`）、`internal/gateway/parallel.go:1233`（`rangeReq`）、`internal/gateway/stream.go:698`（`doUpstream`）。
- 测试调用：`internal/gateway/g3_fix_test.go:126`、`internal/gateway/hedge_test.go:102/:179`、`internal/gateway/t_gaps_test.go:258/:269`、`internal/scheduler/breaker_test.go:34/:37/:42`、`internal/scheduler/g1_a_test.go:361/:463/:547/:554/:718`、`internal/scheduler/g3_fix_test.go:68/:71/:75/:78/:82/:108/:115/:139/:149/:172/:192/:215/:226/:233`、`internal/scheduler/retryafter_test.go:83`、`internal/scheduler/scheduler_test.go:109`。
- 其它为注释：`gateway.go:1360/:1962`、`scheduler.go:610/:753/:985`、`hedge_test.go:47/:110`、`breaker_test.go:55`、`g1_a_test.go:450`、`g3_fix_test.go:62/:203`。

### 1.4 `SettleProbe`（定义 1 + 生产调用 3）

- 定义：`internal/scheduler/scheduler.go:685`（注释 681-684）。成功删熔断 `:702-704`；失败 `fails++` + 冷却 `:706-720`。
- 生产调用：`internal/gateway/parallel.go:1180`（`probeSettlingBody.settle`）、`internal/gateway/replica.go:476`（`ok=true`）、`internal/gateway/replica.go:491`（`ok=false`）。
- 测试调用：`internal/scheduler/g3_fix_test.go:218/:236`；注释 `gateway.go:2022`、`g3_fix_test.go:203`。

### 1.5 `ReleaseProbe`（定义 1 + 生产调用 34 + 测试调用 7 + 注释 1）

- 定义：`internal/scheduler/scheduler.go:674`（注释 671-673），实际委托 `releaseProbeToken`（`:723-743`）；令牌/gen/epoch 三匹配才清资格（`:729-742`）。
- 生产调用（按文件分组）：
  - `internal/gateway/blob_recovery.go:1164/:1177`
  - `internal/gateway/fakeip_errors.go:50`
  - `internal/gateway/gateway.go:1384/:1391/:1398/:1406/:1429/:1471/:1485/:1491/:1497/:1517/:1804/:1846/:1879/:1970/:2032/:2092`
  - `internal/gateway/parallel.go:1177/:1242/:1255`
  - `internal/gateway/registryrace.go:370/:377/:394`
  - `internal/gateway/replica.go:483/:489`
  - `internal/gateway/stream.go:195/:541/:559/:567/:612/:822/:1777`
- 测试调用：`internal/scheduler/breaker_test.go:41`、`internal/scheduler/g1_a_test.go:477/:568/:569`、`internal/scheduler/g3_fix_test.go:74/:85/:200`、`internal/gateway/t_gaps_test.go:244`（注释）。
- 注释：`stream.go:513`、`gateway.go:2022`、`t_gaps_test.go:244`。

---

## 2. 逐类结算归属表（对照 taskbook §8.1:389-399 与 G0 第 7 项）

> 说明：A1 引擎在基线中**不存在**（taskbook 状态 `NOT_IMPLEMENTED`，第 3 行；`sealed` 在 `stream.go:913`，判慢直接 `return` 在 `stream.go:1145-1147`）。因此凡是只在 A1 设计中出现的类别，必须以 `NOT_VERIFIED` 标注，只能用基线最接近的结算路径作对照。

| 类别 | 基线中可验证的路径（file:line） | 当前实际结算动作 | 与 §8.1 契约的关系 |
|---|---|---|---|
| **主动放弃：旧源完成** | `stream.go:1301-1308` 通道关闭 `finished=true`；`stream.go:1388-1400` 完整成功 | `stream.go:814-830` 的 `outcomeOK` → `reportSource`；无 probe 参与 | A1 专属「旧源完成→取消目标→中性 ReleaseProbe」`NOT_VERIFIED`；基线无目标 worker |
| **主动放弃：缓冲上限** | 无 | 无 | `NOT_VERIFIED`（全仓无 probe buffer/ring 实现；见 §4 证据） |
| **主动放弃：速度不足** | `stream.go:1145-1147` `if sealed { return }`；`stream.go:786-795` `noteLive` 只写 live_speed | 判慢不换源、不产生 probe 结算；不写 `proxy_speed` | A1 目标速度门槛 `NOT_VERIFIED`；基线未把探测当完整样本（符合 §9.2:464） |
| **主动放弃：无 lead** | 无 | 无 | `NOT_VERIFIED` |
| **主动放弃：请求结束/中性早退** | `stream.go:191-197` `releaseEarly`；`stream.go:814-824` `outcomeNeutral` → `ReleaseProbe`；`gateway.go:1381-1406` hedge 取消/竞速输了/被抑制/预算耗尽 | 中性 `ReleaseProbe`，不记失败 | 与 §8.1 主动放弃一致（不记失败） |
| **主动放弃：预算不足** | `stream.go:1328-1334`（已发正文后耗尽）、`stream.go:1419-1429`（未完整提交）、`gateway.go:1402-1408`、`stream.go:1773-1779`（直通耗尽） | `ReleaseProbe` + `outcomeNeutral`，不写失败样本 | 与 §8.1 一致 |
| **主动放弃：全局探测预算不足** | `parallel.go:1233-1235` `errProbeBusy`；`gateway.go:1373-1376`；`stream.go:517-522` 同 | 未拨号、未占令牌 → 不 Release、不 Settle | 与 §8.4:438/445「不等待获取」同向；A1 全局 32 MiB 预算 `NOT_VERIFIED` |
| **真实目标故障：短读** | `parallel.go:1191-1194`（`probeSettlingBody` EOF 提前）；`parallel.go:1121-1134`（分片短读）；`blob_recovery.go:1046-1048`；`official_parallel.go:269-274` | `SettleProbe(false)`（若 ctx 未取消）/ `stats.fail++` + `Observe(false)`（`parallel.go:1126-1132`） | 与 §8.1 失败结算一致；注意与 `probeSettlingBody` 自动成功存在竞态（见 §3） |
| **真实目标故障：超时** | `parallel.go:1175-1178` 只看 `ctx.Err()`；`pin.go:241/:252` 仅 `ResponseHeaderTimeout: 8s` | ctx 取消 → 中性 `ReleaseProbe`；基线未区分「读超时」与「客户端取消」 | 独立超时分类 `NOT_VERIFIED`；§8.1 要求超时按真实故障分类，当前做不到 |
| **真实目标故障：连接错误** | `parallel.go:1241-1242` `cli.Do` 失败 → `ReleaseProbe`；`parallel.go:1069-1082` `reportSourceError`；`gateway.go:1505-1517` `Report(false)` + `ReleaseProbe` | 视调用点不同：预检/头部阶段中性释放，分片阶段记失败 | 分类不统一；A1 要求「先定失败类型再 Close」`NOT_VERIFIED` |
| **真实目标故障：Range 协议错误** | `parallel.go:1092-1103`（206/Content-Range 校验）；`parallel.go:850-859`（预检 206 但 Range 非法）；`official_parallel.go:261-266` | `reportSource(false)` + `stats.fail++`；但 `probeSettlingBody` 可能已在 `parallel.go:1188` 读满 1 字节后 `SettleProbe(true)` 删除熔断（`scheduler.go:702-704`） | **存在双重结算/提前成功风险**：先删熔断再记失败（见 §4） |
| **真实目标故障：digest 不一致** | `stream.go:1454-1470`（`ExpectSHA`）、`stream.go:1472-1485`（`checkDigest`）：`outcomeFail` + `abortBlobResponse`，无 probe 结算 | 按 Blob 异常终止，不提交缓存 | 目标 Docker digest 校验 `NOT_VERIFIED`（全仓仅转发/设置头：`blob_recovery.go:379/:392`、`stream.go:1728/:1737-1741`；未见解析校验，与 taskbook §2.4:111 一致） |
| **真实目标故障：重叠字节不一致** | 无 | 无 | `NOT_VERIFIED`（生产代码无 overlap/ring 实现；grep 仅命中 `internal/metrics/lease.go:15` 注释） |
| **正常接管并完成** | `stream.go:826-829` 完整成功 `reportSource(..., outcomeOK, ...)`；`stream.go:1388-1390` `noteSpeedWithBucket` 仅在完整（`sent==total`）时记样本 | `SettleProbe(true)` 只发生在 `probeSettlingBody` 读满声明长度（`parallel.go:1187-1189`） | 短探测不会写 `proxy_speed`（符合 §8.2:407）；但「读满即成功」≠「完整正文结束才成功」（§8.1:397） |
| **客户端取消** | `parallel.go:1175-1178`：`ctx.Err()!=nil` → `ReleaseProbe`；`gateway.go:1381-1386` `errHedgeCanceled`；`stream.go:1351-1354` 取消不记失败 | 中性释放，不记源故障 | 与 §8.1/§8.3.8:429 一致 |

### 2.1 关键代码摘录（归属依据）

```go
// internal/gateway/parallel.go:1170-1204 —— 全部结算逻辑
1170| func (b *probeSettlingBody) settle(ok bool) {
1171|     if b.done { return }
1174|     b.done = true
1175|     if b.ctx != nil && b.ctx.Err() != nil {
1177|         b.sched.ReleaseProbe(b.kind, b.cand)   // 取消 → 中性
1178|         return
1179|     }
1180|     b.sched.SettleProbe(b.kind, b.cand, ok)    // 非取消 → 成功/失败
1181| }
1183| func (b *probeSettlingBody) Read(p []byte) (int, error) {
1184|     n, err := b.ReadCloser.Read(p)
1185|     if b.remain > 0 {
1186|         b.remain -= int64(n)
1187|         if b.remain <= 0 {
1188|             b.settle(true)                    // 读满声明长度 → 自动成功
1189|         }
1190|     }
1191|     if err == io.EOF && !b.done {
1193|         b.settle(!b.known || b.remain <= 0)   // 提前 EOF → 失败
1194|     }
1198| func (b *probeSettlingBody) Close() error {
1199|     err := b.ReadCloser.Close()
1200|     if !b.done {
1201|         b.settle(false)                       // 未读完就关 → 失败（取消除外）
1202|     }
```

```go
// internal/gateway/parallel.go:808-822 —— 1 字节预检：先读/read-full 再 Close，再判协议
 808| resp, err := g.rangeReq(ctx, plan, t.u, 0, 0, sourceIDFor(t), logicalHostFor(t, plan))
 819| start, _, tot, perr := parseContentRange(resp.Header.Get("Content-Range"))
 821| io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
 822| resp.Body.Close()
 850| if perr != nil || start != 0 || tot <= 0 {
 853|     metrics.PreflightProbe("bad_range")
 855|     g.reportSource(plan.Sched(), t, false, time.Since(st), ...)
```

对 1 字节 206 响应：`remain=1`（`parallel.go:1251`），`io.Copy` 读到 1 字节即触发 `settle(true)`（`:1188`），随后 `:855` 再记失败；两次结算作用在不同 Candidate 副本上（`rangeReq` 内部新建 `cand` 于 `:1232`，`probeTarget` 的 `t.c` 另算），是否互相覆盖需要令牌级比对：`scheduler.go:685-705` 只看 `c.ProbeTok`；`ReportOutcome` 的陈旧判定在 `scheduler.go:1452-1474`。**结论：当前代码存在“先成功清熔断、后记失败”的双记账窗口**；是否在生产中稳定复现依赖 `t.c.ProbeTok` 的具体值，标 `NOT_VERIFIED`。

---

## 3. `probeSettlingBody.done bool` 的并发安全性

**结论：在基线代码中不具备可证明的并发安全性，也不具备 exactly-once 保证。**

1. `done` 是普通 `bool`，无锁、无原子、无 `sync.Once`：

```go
// internal/gateway/parallel.go:1159-1168
1159| type probeSettlingBody struct {
1160|     io.ReadCloser
1161|     sched  *scheduler.Scheduler
1162|     kind   string
1163|     cand   *scheduler.Candidate
1164|     ctx    context.Context
1165|     remain int64
1166|     known  bool
1167|     done   bool          // 无 mutex/atomic/Once
1168| }
```

2. `settle` 的「检查—置位」不是原子操作（`:1171-1174`）；两个 goroutine 可同时通过 `if b.done` 然后都置 true 并各自调用 `SettleProbe`/`ReleaseProbe`。`remain` 的无保护递减（`:1185-1186`）同样存在数据竞争。

3. `Close` 与 `Read` 并发时：`Close` 先关底层 Body（`:1199`）再判断 `!b.done`（`:1200`），可能在 `Read` 仍持有/正在返回数据时把本次探测结算为失败；而 `Read` 的 EOF 分支（`:1191-1194`）也会尝试结算。两条路径的 `done` 读写没有任何同步。

4. `ctx.Err()` 检查放在 `done=true` 之后（`:1174-1175`）：若并发的 `cancel` 发生在 `done` 检查与 `SettleProbe` 之间，失败结算已经写入，取消保护失效。

5. 结算副作用不可重入保护：`SettleProbe` 在 `scheduler.go:689-720` 持 `s.mu` 串行，但 `ok=true` 会 `delete(s.brk, k)`（`:702-704`），`ok=false` 会 `fails++` 并设冷却（`:706-720`）；重复调用/顺序颠倒会改变熔断状态。

6. 证据边界：grep 全仓 `probeSettlingBody` 仅 7 处（§1.1），无测试覆盖其并发；是否有外部调用方保证「Close 与 Read 永不并发」——`NOT_VERIFIED`。已知调用链中 `cl.finish(resp.Body)`（`parallel.go:1087-1091`）和 `defer resp0.Body.Close()`（`midparallel.go:183`）都在读结束后调用，但这只是调用约定，不是代码强制。

对照 taskbook §8.2:404 的要求（「P1 必须用锁/原子/`sync.Once` 建立可证明的实现」）：**基线未满足**。

---

## 4. “读满声明长度自动成功结算”对 A1 的影响与需要的新语义

### 4.1 现状与代码证据

- 自动成功：`parallel.go:1185-1189`，`remain` 来自 `resp.ContentLength`（`parallel.go:1251`、恢复路径 `blob_recovery.go:1173-1174`）。只要读到声明长度，立即 `settle(true)`，不检查 digest/重叠字节/速度/lead。
- 成功结算的含义：`scheduler.go:702-704` `delete(s.brk, k)`，即提前清除熔断、让该源重新成为健康候选；短探测的 1 字节/有限段被当作一次完整成功。
- 失败结算的含义：`scheduler.go:706-720` `fails++` + 冷却退避；若调用方未先 cancel child ctx，`Close()`（`parallel.go:1198-1202`）会把「主动放弃」算成真实故障，与 §8.1:395 冲突。
- 中性结算依赖 `ctx.Err()!=nil`（`parallel.go:1175-1178`），且该 ctx 是派发请求 ctx（`parallel.go:1212-1213`、`blob_recovery.go:1134`），不是每代 worker 独立的 child ctx；A1 要求的固定顺序 `cancel(childCtx) → Close → wait worker → ReleaseProbe`（§8.2:405）在基线中**不可表达**：`NOT_VERIFIED`。

### 4.2 对 A1 的具体影响

1. **提前成功**：目标 Range 段读满即 `delete(brk)`，但此时 Docker-Content-Digest、重叠字节、速度门槛、lead 全都还没裁决（taskbook §5.2-5.4:249-280、§7.1:356-365）。一旦后续校验失败，熔断已被清掉，无法用 `SettleProbe(false)` 抵消（删除后 `b==nil`，`scheduler.go:692-695` 直接返回）。
2. **把放弃误判为故障**：A1 中「旧源正常完成/缓冲上限/无 lead/速度不足」都要中性释放（§8.1:395），但 `Close()` 默认 `settle(false)`（`:1201`）；必须先确保 child ctx 已取消且 `ctx.Err()` 可被 `settle` 看到，当前共享/父 ctx 语义做不到可靠区分。
3. **取消与故障混淆**：`settle` 只看 `ctx.Err()`（`:1175`），客户端取消、预算耗尽、本地资源不足都会走中性释放；但「读超时」同样表现为 ctx 取消，无法按 §8.1:396 作为真实故障分类（见 §2「超时」行）。
4. **速度样本污染边界**：完整样本只在 `stream.go:1388-1390` 的 `noteSpeedWithBucket` 写入；probe 不写 `proxy_speed`（符合 §9.2:464）。但是「读满即成功」使短探测在熔断层面等价于成功，仍可能间接影响选源（Sticky/熔断），这点在当前基线只能算**风险**，实际投放效果 `NOT_VERIFIED`。

### 4.3 需要的新语义（供 P1 设计，非本次实现）

| 需求 | 依据 | 基线缺口（证据） |
|---|---|---|
| 显式结算模式：`AUTO_ON_FULL_READ`（保留现有 Parallel 使用者）与 `DEFERRED_EXPLICIT`（A1）分开 | §8.2:403 | `parallel.go:1185-1189` 只有一种自动成功 |
| 读满探测段**不**成功结算；仅在目标正式接管并最终完成全文后成功 | §8.1:397 | `parallel.go:1188` 提前 `settle(true)` |
| 每代 worker 独立 child ctx/Cancel；放弃顺序固定 `cancel→Close→wait→ReleaseProbe` | §8.2:405、§8.3:418 | `parallel.go:1164` 只有单个共享 `ctx`；无 wait |
| 失败分类先于 Close/取消（短读、超时、连接、Range、digest、重叠字节） | §8.2:406 | `parallel.go:1199-1201` 先 Close 后 `settle(false)` |
| 中性释放不记失败（`ReleaseProbe`），真实故障才 `SettleProbe(false)` | §8.1:395-396 | `parallel.go:1175-1180` 仅靠 `ctx.Err()` 二分 |
| exactly-once：`sync.Once`/互斥保护 `done`、`remain` 与结算副作用 | §8.2:404 | `parallel.go:1167/:1171-1174/:1185-1186` 无同步 |
| 重叠字节不一致 → 真实故障结算，目标字节不进 RecoverySession/客户端 | §5.4:280 | 生产代码无实现（`NOT_VERIFIED`） |
| 短探测不得写 `proxy_speed` | §8.2:407 | 已满足：`stream.go:1388-1390` 仅完整流写样本 |

---

## 5. 证据边界汇总（`NOT_VERIFIED`）

- A1 目标 worker、probe buffer、overlap ring、lead、目标速度门槛、Docker digest 校验：基线中均无实现；只找到 `sealed` 在 `stream.go:913` 与判慢直接返回 `stream.go:1145-1147`，以及头的转发/设置在 `blob_recovery.go:379/:392`、`stream.go:1728/:1737-1741`。
- 69/54/88/638 现场源：本次未访问网络/生产源，按铁律 4 不取证，标 `NOT_VERIFIED`。
- `probeSettlingBody` 是否存在并发调用方：grep 仅 7 处定义/构造，无测试直接覆盖；调用方约定期序不等于代码强制，标 `NOT_VERIFIED`。
