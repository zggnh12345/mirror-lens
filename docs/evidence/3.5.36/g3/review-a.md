# G3 独立只读审查 A —— 字节一致性与恢复语义

- 角色：独立审查人 A（未参与实现，只读）
- 候选 commit：`de8e68c`（HEAD `de8e68cf2b15d037fd9260f9ce56291586509c82`）
- 基线：`89b077a3`（`89b077a31f0a483de9c39e6dd25c10cf2ebc8786`）
- 冻结任务书：`docs/3.5.36-unattended-delivery-R0.5.md`，实测 SHA-256 `08c27405f2cf324dad66c34c5484e4c3245753b0213cb440fa5720e3faaa8252`（与任务书给定前缀一致）
- 审查方式：静态只读（read_file / search_files / terminal 只读）。未修改 repo、未提交、未运行测试。
- 行号均指候选 commit `de8e68c`；涉及基线的行号会显式标注「基线」。

## 结论摘要

四个审查点在「代码文本层面」大体符合冻结契约（§5–§8），但发现 **2 个真实缺陷**：

| ID | 级别 | 一句话 |
| --- | --- | --- |
| D1 | **P1** | handover 目标 worker 在 `activate` 激活边界存在 check-then-act 竞态，会丢失一块目标字节并让 worker 提前退出，破坏「不重不漏」，并使主循环在接管后挂起/截断。 |
| D2 | **P2** | 接管成功后 `KindHandover` 租约未归还，违反 §4.3「在请求退出/最终结算时归还一次」，造成该源名额永久泄漏。 |

两者都只在内部测试开关 `zeroStallHandover`（`internal/gateway/gateway.go:105,360`；默认 false，仅经 `Options.ZeroStallBlobHandoverEnabled` 注入，`internal/gateway/handover_test.go:13`）打开时可达。D1 直接命中本次委托的第 (1)(2) 项，D2 为相邻账务缺陷。

---

## 逐条审查

### (1) handover.go：`overlapRing` / `probeBuffer` / `activate` / `verifyOverlap`

**结论：存在真实缺陷 D1（P1），其余静态语义符合冻结契约。**

- `overlapRing.append`（`internal/gateway/handover.go:97-107`）：以 `off == r.start+int64(r.n)` 强制连续追加，`r.n+len(b) > len(r.data)` 直接 `errRingOverflow`，不覆盖、不前移。符合任务书 §5.1-6、§5.4（`ring.start==probeOffset`、`ring.end==本次 writeChunk 入口 sent`），且 `ring.end == handoverOffset` 由 `rec.have==sent` 保证。`bytesAt`（`:111-116`）做 `[off, off+n)` 边界校验，越界返回 false。静态无重无漏。
- `probeBuffer.append`（`:136-151`）：同样强制 `off == b.start+int64(b.n)` 连续；满时 `cond.Wait()` 背压不扩容，符合 §5.3「目标缓冲满不是放弃条件」。`bytesAt`（`:159-166`）返回拷贝，避免并发读污染，正确。
- `activate`（`:168-178`，由 `handoverProbe.activate` 在 `:322-333` 调用）：`CAS(0→1)` 后置 `b.active=true`、`Broadcast`，返回 `[off-start : b.n]` 即 `[handoverOffset, buffer.end)` 的拷贝。范围正确：丢弃 `[probeOffset, handoverOffset)` 重叠段、从 `handoverOffset` 起逐字交给主循环，符合 §5.5-6。
- `verifyOverlap`（`:280-295`）在 `readyFor`（`:306-320`）内、于 `activate` 之前调用（`stream.go:1308` → `:1311`），逐字节 `bytes.Equal` 比较 `[probeOffset, handoverOffset)`，`n<0 || n>hoMaxOverlap(3.5MiB)` 直接拒绝。符合 §5.4「重叠校验在切换前完成」。上限 `hoMaxOverlap=3.5MiB`（`:40`）与 §5.3 冻结值一致；`buffer.end() >= handoverOffset+hoLeadBytes`（`:313`）与 `(handoverOffset-probeOffset)+lead <= 4MiB` 等价。校验期间 ring/buffer 只增不减，无 TOCTOU。

**D1（P1）—— 目标 worker 激活边界丢字节（不重不漏被破坏）：**
- 位置：`handover.go:450-460` 与 `:168-178`、`:322-333`。
- 机制：worker 每轮 `Read` 后先 `if h.state.Load() == 1`（`:450`）决定走 `h.ch` 还是 `h.buffer.append`（`:457`）。`activate` 的顺序是先把 `h.state` CAS 为 1（`:324`），再 `h.buffer.activate` 置 `b.active=true`（`:174`）。二者没有联合锁/原子。
- 可达交错：worker 读到新块 C 后 `state.Load()` 读到 0（激活尚未发生）→ 进入 `buffer.append` 分支 → 此时主循环完成激活（`state=1`，`b.active=true`，`activate` 拷贝出的 `pendingHO` 只到当前 `b.n`，**不含 C**）→ worker 的 `buffer.append` 取到 `b.mu` 后因 `b.active` 返回 `errProbeStopped`（`:142`）→ worker 调 `h.abandon("buffer_stopped")`（`:458`），但此时 `state==1`，`abandon` 的 `CAS(0,2)`（`:236`）失败成为空操作 → worker `return`（`:459`）退出 `run`。
- 后果：C 及其后所有目标字节丢失；`pendingHO` 止于 `buffer.end`，而 worker 已退出且从不 `close(h.ch)`，主循环在 `up = ho.ch` 后（`stream.go:1343`）会一直阻塞在 `<-up`（`stream.go:1421`）直到客户端断开。表现为接管后截断/挂起，而非静默错误发布（因 `sent != total` 不会提交缓存）。这是对冻结「不重不漏」与 §5.5-7「同一 Body 继续供数，不允许第二个 Read owner 中途停摆」的实质违反。
- 同一窗口的另一个入口：若 worker 正阻塞在 `cond.Wait()` 背压中，激活 `Broadcast` 后同样返回 `errProbeStopped` → 同一丢字节路径。
- 修复方向（供主控参考，本审查不实施）：把「state 判定 + 入缓冲」置于同一临界区（例如 `buffer.append` 内在 `b.mu` 下判定 active，激活时把状态与 buffer 切换做成一次原子交接），或在 `activate` 交接时把「已读未入缓冲的块」一并纳入 `pendingHO`。

### (2) stream.go：`tryCompleteHO` 安全边界与相关语义

**结论：除 D1 外，文本层面符合冻结契约。**

- 安全边界：`tryCompleteHO` 仅在两处调用——`writeChunk(ck.b)` 完整返回且 `keep==(werr==nil)` 之后（`stream.go:1449`），以及 ticker 分支（`:1501`，单线程 select 中无 `writeChunk` 在途）。符合 §5.1-3「接管裁决点只允许两处」。未在任何 `writeChunk` 执行窗口内裁决。
- `rec.have==sent` 校验：`stream.go:1303` 显式检查 `rec==nil || rec.failed || rec.completed || rec.have!=sent || crossSource || tgt==nil` → 返回 false；随后 `handoverOffset := rec.have`（`:1307`）。符合 §5.1-2/4 与 §6.3。
- 旧 generation 失效：`stream.go:1317-1322` 在切换点 `close(currentGen.stop)`、`cancel()`、`body.Close()`、`currentGen=nil`，并在 `:1343` 把 `up` 改指 `ho.ch`，旧通道内预读块不再进入写入链；不等待旧 gen 的 Done，Done 登记在 `gens` 由退出屏障 `waitAllReaderGens`（`:1005-1007`）统一等待。符合 §5.5-5。
- `pendingHO` 按 ≤64KiB 喂入：`stream.go:1402-1419` 用 `hoChunk(64<<10)` 截断（`:1404-1406`），每块仍经 `writeChunk`（`:1410`）→ `rec.append`/`out.Write`/`sent+=`/`Flush` 原链，未合并成大块。符合 §5.1-8。
- `recoveryOwned` 快照语义（任务书点位 `:1391/:1486`，基线编号；候选对应 `stream.go:1532`/`:1627`）：
  - 快照建立 `recoveryOwned := rec != nil`（`stream.go:996`）在候选与基线均未改动；
  - 使用点 `savePartial`（`:1040-1045`）、`cacheable && !recoveryOwned`（`:1072`）、`part==nil && !recoveryOwned`（`:1532`）、`if recoveryOwned`（`:1627`）逐处仍引用快照变量，未被改成运行态谓词；`finalRec := rec`（`:1001`）保证退出释放原会话。
  - `:1627-1633` 的 `rec==nil` 旁路收尾仍可达，不会落入普通缓存提交路径。**快照语义未被破坏。**
- `blobIntegrity` / `blobLegacySwitchForbidden` 拆分（`stream.go:913-918`、`:1199-1202`）：Blob 失败路径的 `abortBlobResponse`（`:1145`、`:1494`、`:1579`、`:1589`、`:1609`、`:1623`、`:1637`）保持无条件 fail-closed，未因 A1 资格跳过。符合 §4.2。

### (3) Mixed / LastSource* 更新时点、crossSource 默认不置位、最终 SHA/Publish/abort

**结论：符合冻结契约。**

- 更新时点：`stream.go:1335-1341` 在 `tryCompleteHO` 内、`pendingHO = pending`（`:1342`）之前设置 `rec.meta.Mixed=true`、`LastSourceKind/LastSourceID/LastEndpointID`（均取目标 `tgt`）。即「首个目标正文块进入 writeChunk 前」，符合 §6.2「仅在切换裁决成功、目标第一段字节即将进入 writeChunk 时更新」；探测开始不改元数据，校验失败提前 return（`:1304`、`:1309`、`:1314`）不写 `LastSource*`。
  - 注：`LastEndpointID` 与 `LastSourceID` 同取 `sourceIDFor(*tgt)`，与基线 `appendChecked`（`blob_recovery.go:1005-1008`）写入方式一致，不引入新字段（§6.5）。
- crossSource：`tryCompleteHO` 未对 `crossSource` 赋值（对照 `onSlow` 旧换源路径 `stream.go:1248` 才置位）。符合 §5.5-9「本冻结稿裁定 crossSource 不置位」。A1 接管后 `savePartial`（`:1040`）因 `recoveryOwned` 早退、`:1046` 的 crossSource 清理 defer 不触发，`.part` 由恢复路径管理。
- 最终 SHA/Publish/abort：
  - 完整结束仍走 `WaitAsyncCheckpoint()`（`:1576`）、`rec.sess.Digest()`（`:1585`）、`ExpectSHA` 比对（`:1595`）、`publishRecoveryBlobResult`（`:1644`）、索引提交（`:1660-1687`），未被 A1 改动。
  - `rec.q.sha` 比对（`:1634`）与 `!strings.EqualFold(sha, rec.q.sha)` 失败即 `failAndDrop + abortBlobResponse`（`:1635-1638`）保留。
  - 目标响应身份校验 `validateHandoverResponse` / `validateBlobDigest`（`handover.go:496-551`）拒绝 200、重复/歧义头、非规范/不匹配 Docker digest，确保目标与 `plan.ExpectSHA` 同身份；最终 SHA 仍以整份字节为准。
  - 长度不符、摘要不符、checkpoint 失败各路径的 `abortBlobResponse` 均保留（`:1555`、`:1579`、`:1589`、`:1609`、`:1623`）。

### (4) `checkedWrite` 短写检查使 `sent` 只在完整写入后推进

**结论：符合冻结契约（§6.3）。**

- `checkedWrite`（`internal/gateway/p1_fix.go:8-14`）：`n != len(b) && err==nil` 时转为 `io.ErrShortWrite`，正确覆盖静默短写。
- `writeChunk`（`stream.go:1124-1189`）中 `out` 与 `part` 均改用 `checkedWrite`（`:1153`、`:1161`），任一失败即 `savePartial()` 并 `return`，`sent += int64(len(b))`（`:1170`）仅当两者都成功且无 `errOverrun` 才执行。因此 `sent` 只在完整写入后推进，`rec.have==sent` 不会因短写成为伪边界。
- 超长保护 `sent+len(b) > total` 在写入前判（`:1125-1128`），超出字节不进客户端/`.part`。
- 该检查不挂 A1 开关，符合 §6.3「无条件生效」。`part.Write` 同样受检（G4 声明为非 Blob 行为变化，本审查不评判门禁声明）。

---

## 其他发现

**D2（P2）—— 接管成功后 `KindHandover` 租约未归还（相邻账务缺陷）：**
- 位置：`handover.go:367`（`leaseFor(KindHandover)`）、`:225-231`（`releaseSlot`/`releaseMemory`）、`:235-251`（`abandon` 含 `releaseLease`）、`:253-271`（`fail` 含 `releaseLease`）、`:322-333`（`activate` 无 lease 释放）；`stream.go` 全文无 `releaseLease` 调用。
- 机制：租约在 `startHandover` 取得后存于 `h.lease`。放弃/失败路径归还（`:244-245`、`:264-265`）；但 `activate` 成功（state 0→1）后既不释放、也不见请求退出/最终结算处释放。任务书 §4.3 明确要求「接管成功后随 tgt 移交，不提前释放，在请求退出/最终结算时归还一次」。
- 后果：每次成功接管都在该源留下一个 `held` 名额（`scheduler/lease.go:326-336,339-351` 中 `newLeaseLocked` 增 `held`，无 ctx 自动回收——`:414` 的 `ctx.Done()` 仅作用于等待入队路径）。`KindHandover` 准入要求 `held < hardMax`（`:319-324`），且普通派发要求 `held < dispatch`。持续泄漏会使该源的交接名额乃至普通并发槽被占满。
- 属资源/账务问题，不在字节一致性核心范围，但为真实缺陷，故单列 P2。

## 未验证项 / 限制

- 本次为静态只读审查，未运行 `go test` / `-race`，未做运行期复现。D1 为基于代码交错的静态推断（逻辑确定，但无具名测试证据）；D2 为控制流核查结论。
- 整个 A1 路径默认关闭（`gateway.go:105,360`），生产默认行为不受 D1/D2 影响；但任务书 §4.3/§5.5 对启用态有明确契约，缺陷应在解除默认关闭前修复。
- 未审查 `probeSettlingBody` exactly-once 结算（属前置修复 aa91401，非本委托四项）。
