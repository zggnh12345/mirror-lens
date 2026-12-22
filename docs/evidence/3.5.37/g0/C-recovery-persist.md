# G0 取证 C：Recovery 与持久化（基线 7fe8d62）

- 仓库：`/opt/data/cache/scratch/ml-3.5.36/repo`（`feat/3.5.37-parallel-handover` @ `7fe8d62beb98496f0a3fee77350da617a151286d`）
- 简报：`/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/g0-evidence/BRIEF.md`
- 对照计划：`docs/3.5.37-parallel-handover-remediation-plan.md`（R2.8，sha256 `9ca9f5fd…f70f`）
- 方式：只读 read/search/write/terminal 类工具；未修改仓库、未提交、未跑长测试、未访问生产源/库/凭据。
- 结论口径：`VERIFIED`＝源码原文可直接确认；`NOT_VERIFIED`＝只读检索无法证明（含缺具名测试）。分级见文末。

---

## 1. blob_recovery.go：append / saveProgress / checkpoint 语义与 Sync 顺序

**文件：`internal/gateway/blob_recovery.go`**

### 1.1 `coldRecovery.append`（:660-678）——`VERIFIED`
关键原文：
- `:661` `n, err := r.sess.Append(b)`
- `:662-665` `if n > 0 { r.have += int64(n); r.since += int64(n) }`
- `:666-668` `if err != nil { return err }`
- `:669-671` `if n != len(b) { return io.ErrShortWrite }`
- `:674-676` `if r.have < r.meta.Total && (time.Since(r.lastCheckpoint) >= recoveryProgressInterval || r.since >= recoveryProgressBytes) { return r.saveProgress() }`

语义：先按真实返回 `n` 推进 `have/since`，再判 err，短写再转 `io.ErrShortWrite`，最后按时间/字节间隔触发进度保存；与计划 `:70`「append 按返回 n 推 have、短写返回 ErrShortWrite」一致。

### 1.2 `saveProgress`（:604-626）——`VERIFIED`（尽力而为，无 fsync）
关键原文：
- `:593-600` 注释：`进度只做「尽力而为」，热路径不做任何持久化屏障`；`meta 定期写一次（不 fsync）`；常量 `recoveryProgressInterval = time.Second`、`recoveryProgressBytes = 64 << 20`
- `:605` 守卫 `r == nil || r.failed || r.completed || r.have <= 0 || r.since == 0`
- `:608-612` `newRecoveryMetaFor(...)` 并回填 `Mixed/LastSourceID/LastEndpointID/Samples`
- `:614-618` `if r.asyncProgress { err = r.sess.SaveProgressAsync(m) } else { err = r.sess.SaveProgress(m) }`
- `:622-624` `r.meta = m; r.lastCheckpoint = time.Now(); r.since = 0`

对照 `internal/cache/recovery.go`：
- `:1085-1087` 注释 `SaveProgress 只写进度槽：不做 fdatasync/fsync，也不等待任何落盘`
- `:1119` `return sess.writeMetaWith(&cm, false)`（非持久化模式）

### 1.3 `checkpoint`（:680-698）——`VERIFIED`（durable 屏障）
关键原文：
- `:681` 同 1.2 守卫
- `:685` `m := newRecoveryMetaFor(r.q, r.meta.Total, r.have, r.meta.LastSourceKind, "")`（注释 `:684`「同步完整身份字段，禁止落盘丢身份的 meta」）
- `:691` `if err := r.sess.Checkpoint(m); err != nil { return err }`
- `:694-696` 更新 `meta/lastCheckpoint/since`

对照 `internal/cache/recovery.go:980-984`：`Checkpoint` 持 `stateMu` 调内部 `checkpoint(m)`。

### 1.4 Sync 顺序 —— `VERIFIED`
- `internal/cache/recovery.go:978-979` 注释冻结顺序：`data Sync → Close/重开 stat 一致 → meta 临时文件 → Sync → rename → 目录 Sync`
- 实现链：
  - `:1166` `if err := h.doDataSync(f); err != nil`
  - `:1169` `if err := h.doClose(f); err != nil`
  - `:1174-1193` `after, statErr := h.doStat(sess.part)` → 重开 FD → `after.Size() != fi.Size()` 判不一致
  - `:1216` `return sess.writeMeta(&cm)`
  - `writeMetaJSON`（`:544-575`）：`:555` `tmp := sess.meta + ".tmp"` → `:564` `doMetaSync(f)` → `:568` `f.Close()` → `:571` `doRename(tmp, sess.meta)` → `:574` `doDirSync(sess.store.recoveryDir())`
  - hook 默认实现 `:207-225`：`doMetaSync`→`f.Sync()`；`doRename`→`os.Rename`；`doDirSync`→`syncDir(dir)`
- 与计划 `:49`「`durableFrontier` 只在 Checkpoint 完整持久化屏障完成后推进；`saveProgress` 永不推进」逐项对应；`saveProgress` 走 `SaveProgress/SaveProgressAsync`（非 durable），`checkpoint` 走 `Checkpoint`（durable）。

### 1.5 退出/失败收尾 —— `VERIFIED`
- `failAndDrop`（`:700-707`）：`:705` `r.failed = true`；`:706` `_ = r.sess.Drop()`
- `release`（`:709-718`）：`:714-716` `if !r.failed && r.have > 0 { _ = r.checkpoint() }`；`:717` `r.sess.Release()`
- `recoveryFetchLoop` 的 defer（`blob_recovery.go:987-1003`）：`recoveryFailure` 不保留；`:995-997` `if retErr == nil { return }` 成功路径交给 Publish 不再 checkpoint；`:998-1002` 仅错误路径 checkpoint 并包 `recoveryPendingFailure`

### 1.6 `RecoverySession.Append` 增量摘要 —— `VERIFIED`
`internal/cache/recovery.go:794-831`：
- `:813-819` `defer func(){ if n > 0 { _, _ = sess.hasher.Write(p[:n]); sess.hashed += int64(n) } }()`
- `:820-830` 写循环，`:827` `return n, io.ErrShortWrite`（w==0）
- 证明「健康 session 是唯一 SHA owner，按真实写入 n 更新摘要」。

---

## 2. stream.go：普通路径三步顺序（客户端 → part → hasher）

**文件：`internal/gateway/stream.go`，`writeChunk`（:1139-1204）** —— `VERIFIED`
关键原文（严格按源码顺序）：
- `:1140-1143` 先判超长 `if total >= 0 && sent+int64(len(b)) > total { return errOverrun }`（超出字节绝不进客户端或 `.part`）
- `:1168` `_, werr := checkedWrite(out, b)` ← **第一步：客户端**
- `:1170-1172` 客户端失败 → `savePartial()` → `return werr`
- `:1176` `_, werr := checkedWrite(part, b)` ← **第二步：part**（仅 `part != nil`）
- `:1178-1181` 数据失败 → `savePartial()` → `return werr`
- `:1182` `hasher.Write(b)` ← **第三步：hasher**（仅 `part != nil` 分支内）
- `:1183` `written += int64(len(b))`（仅整块成功后累加）
- `:1185` `sent += int64(len(b))`（三步全过才推进）
- `:1186-1189` 再次判 `sent > total` → `errOverrun`

与计划 `:69`「普通路径（`:1168-1184`）：客户端写 → `part` 写 → `hasher.Write`；三步任一失败即 abort；`sent` 仅三步全过后推进（`:1185`）」逐字吻合。计划 `:53`「本方案不改动普通路径现有顺序」成立。

Recovery 路径顺序另见 `:1151-1167`（`rec.append` 数据+摘要 → 之后 `:1168` 客户端写），与计划 `:68` 一致。

---

## 3. checkedWrite 短写（p1_fix.go）

**文件：`internal/gateway/p1_fix.go`（:5-14）** —— `VERIFIED`
关键原文：
- `:5-7` 注释：`checkedWrite 把短写（n < len(b) 且 err == nil）统一转为 io.ErrShortWrite`；`writeChunk 的 sent 只在完整成功写入后推进`
- `:8` `func checkedWrite(w io.Writer, b []byte) (int, error) {`
- `:9` `n, err := w.Write(b)`
- `:10-12` `if err == nil && n != len(b) { err = io.ErrShortWrite }`
- `:13` `return n, err`

调用点：`stream.go:1168`（out）、`stream.go:1176`（part）；两处均按 `werr != nil` 走 `savePartial()` 并返回。

---

## 4. p1_fix.go 的 ErrShortWrite 语义

**文件：`internal/gateway/p1_fix.go:10-12`** —— `VERIFIED`
`err = io.ErrShortWrite`（标准库 `io.ErrShortWrite`，非自定义哨兵）。
下游识别：**`internal/gateway/blob_recovery.go:1190-1197`**
- `:1194` `return errors.Is(err, io.ErrShortWrite) ||`
- `:1195-1196` `strings.Contains(strings.ToLower(err.Error()), "no space left") || strings.Contains(..., "disk quota")`

与计划 `:60`「短写整块原子语义：`dataFrontier`/`hashFrontier` 都不推进，`written` 不累加（`:1183`），随后 abort（`:1179-1181`）」一致：`:1182` 的 `hasher.Write` 在 `:1176` 失败后不会执行，`:1183` 不累加，物理多出的 n 字节由 `keepPartial` 对账丢弃闭合（见 §5）。

---

## 5. savePartial → savePartialOrDrop → keepPartial 对账

**文件：`internal/gateway/stream.go`** —— 整体 `VERIFIED`

### 5.1 `savePartial`（:1056-1061）
- `:1057-1059` `if recoveryOwned { return }`（Recovery 路径不走普通对账）
- `:1060` `g.savePartialOrDrop(plan, resp, total, have+written, part, unverified || crossSource)`

注：`persisted = have + written`，`written` 短写时不累加（`:1183`），因此物理长度与逻辑前沿的差异会进入对账。

### 5.2 `savePartialOrDrop`（:1740-1753）
- `:1740-1746` 注释：`无 ETag/Last-Modified 就丢`；`续传点只认盘上真实字节（persisted）`；`unverified 表示...版本无法自证：宁可丢掉`
- `:1748-1751` `if unverified { g.cache.DropPartial(plan.CacheKey); return }`
- `:1752` `g.keepPartial(plan, resp, total, persisted, part)`

### 5.3 `keepPartial`（:1769-1806）
- `:1770` `partPath, metaPath := g.cache.PartialPaths(plan.CacheKey)`
- `:1771-1779` `part != nil` → `part.Close()`；否则（没写盘）只在数据文件不存在/空时删 meta 并 return
- `:1781-1785` `fi, err := os.Stat(partPath)`；`err != nil || fi.Size() == 0` → `DropPartial`
- `:1786-1788` `et := resp.Header.Get("ETag")`；`lm := ...`；`size := fi.Size()`
- `:1789-1793` **对账核心**：`if size != persisted || total < 0 || size >= total || (et == "" && lm == "") { g.cache.DropPartial(plan.CacheKey); return }`
- `:1794-1805` 一致则 `g.cache.WritePartial(... Have: size ...)`；写失败再 `DropPartial`

与计划 `:61`「`savePartial()`→`savePartialOrDrop()`→`keepPartial()` 对账（文件实际长度 vs `persisted`），一致保留、不一致 `DropPartial`」、`:62`「Recovery `.part`：`savePartial()` 直接返回（`:1058`）」、`:60`「物理短写尾部靠对账丢弃闭合，不要求 Truncate」全部吻合。

`savePartial()` 调用点：`:1171`、`:1179`、`:1281`、`:1304`、`:1534`、`:1563`；其中 `:1535-1543` 断流路径在 `sealed && r.Context().Err() == nil` 时另调 `rec.checkpoint()`（`:1540`）后 `abortBlobResponse`。

---

## 6. 摘要接管 SnapshotDigestState

**文件：`internal/gateway/stream.go:1151-1167` + `internal/cache/recovery.go:1229-1238`**

### 6.1 原语（`cache/recovery.go:1229-1238`）—— `VERIFIED`
- `:1229-1230` 注释：`SnapshotDigestState 仅在 Append/checkpoint 故障、Drop 前移交 SHA 状态。不落盘、不跨进程，不在热循环 clone；覆盖真实写入 n，调用方补算本块 [n:]。`
- `:1231` `func (sess *RecoverySession) SnapshotDigestState() ([]byte, error) {`
- `:1232-1234` `sess.stateMu.Lock()` / `defer Unlock()` / `if err := sess.ensureActive(); err != nil`
- `:1237` `return sess.hasher.(encoding.BinaryMarshaler).MarshalBinary()`

### 6.2 接管链（stream.go:1151-1167）—— `VERIFIED`
- `:1151` `if rec != nil {`
- `:1152-1153` `before := rec.have`；`if aerr := rec.append(b); aerr != nil {`
- `:1154` `state, serr := rec.sess.SnapshotDigestState()`
- `:1155-1157` `if serr == nil { serr = hasher.(encoding.BinaryUnmarshaler).UnmarshalBinary(state) }`
- `:1158-1162` `if serr != nil { rec.failAndDrop(); abortBlobResponse(w, r); return serr }` // 注释 `:1161`「无法接管摘要时 fail closed，不透传伪成功」
- `:1163` `_, _ = hasher.Write(b[rec.have-before:])`
- `:1164-1165` `rec.failAndDrop(); rec = nil`

与计划 `:118`「默认保持现行 writeChunk 语义：`rec.append` 失败先 `SnapshotDigestState` 恢复摘要到普通 hasher、把未进入 Recovery 的剩余字节补进普通 hasher、废弃 Recovery 会话、继续流式交付；仅摘要状态也无法接管时才 fail-closed 中止响应」一致。

### 6.3 切换后 A1 失效 —— `VERIFIED`
`:1165` `rec = nil`；`blobHandoverEligible`（`:1116-1121`）要求 `rec != nil`（`:1117`）且 `!rec.failed && !rec.completed`，故接管后不再满足 A1；计划 `:66`「切换至多一次、切换后不得再触发 A1」成立。

### 6.4 偏移正确性 —— `NOT_VERIFIED`
`b[rec.have-before:]`（`:1163`）的具名测试覆盖：对 `*_test.go` 只读检索 `rec\.have-before` 命中 **0**；已有证据文档 `docs/evidence/3.5.36/g0/recovery-branch-matrix.md:78` 亦标 `NOT_VERIFIED`。本次只读无法证明该偏移在「`n < len(b)` 部分落盘」场景的正确性。

### 6.5 最终摘要读取 —— `VERIFIED`
`stream.go:1620-1642`：`:1624` `rec.sess.WaitAsyncCheckpoint()`（发布前等后台 checkpoint 完成，失败 `failAndDrop`+abort）；`:1633` `sha, err = rec.sess.Digest()`；`:1641` `sha = hex.EncodeToString(hasher.Sum(nil))`（普通流）。

---

## 7. qualifyRecovery 与「Recovery 不合格透传三分」

### 7.1 `qualifyRecovery`（blob_recovery.go:53-106）—— `VERIFIED`
关键原文（逐项硬校验）：
- `:59-61` nil 守卫 `g == nil || g.regAd == nil || r == nil || plan == nil`
- `:62-64` `r.Method != http.MethodGet || r.Header.Get("Range") != ""` → false
- `:65-67` `!v2auth.IsRegistryRequest(r.Context())` → false
- `:68-71` `ParsePath` 失败或 `parsed.Kind != registryadapter.KindBlob` → false
- `:72-75` `claimHost, claimRepo, claimDigest, ok := parsed.BlobClaim()`；空值 → false
- `:77-79` `parsed.Host != claimHost || parsed.Name != claimRepo || parsed.Ref != claimDigest` → false
- `:81-84` `!plan.Registry || plan.ResourceKind != adapter.ResourceBlob || !plan.Immutable || !plan.Cacheable || plan.NoStore` → false
- `:85-87` `plan.Repo != claimRepo || plan.Ref != claimDigest` → false
- `:88-91` `sha := strings.TrimPrefix(claimDigest, "sha256:")`；`!validRecoverySha(sha) || !strings.EqualFold(plan.ExpectSHA, sha)` → false
- `:92-95` `maxBytes := g.limitFor(plan)`；`<= 0` → false
- `:96-105` 构造 `recoveryQualified{cacheKey, identity, host, repo, digest, sha, maxBytes}` 并 `return q, true`
- `:108-114` `validRecoverySha`：长度 64 且 hex 可解码

资格只来自真实请求路径 + 私有 claim + Plan 一致性，与注释 `:53-56` 一致。

### 7.2 不合格透传入口 —— `VERIFIED`
- `blob_recovery.go:762-766`：`q, ok := g.qualifyRecovery(r, plan)`；`if !ok { return false }` → 调用方回落普通流。
- 调用点：`internal/gateway/registry.go:354` `if g.tryRecovery(w, r, plan) { ... }`（冷路径 GET/无 Range/未命中）。
- 另一资格入口：`stream.go:961-1005` 冷建会话条件 `coldRecoveryEligible && cacheable && !recoveryCacheControlForbidden(resp.Header) && pm == nil && have == 0 && total > 0 && !g.lowDisk()`，且 `:962` 再过 `qualifyRecovery` + `total <= q.maxBytes`。
- 持锁后二次确认（`:974-1002`）：`PeekMeta` 失败/已有进度均 `sess.Release()` 不 Begin；仅 `default` 分支 `:997-998` `sess.Begin(total)` + `newColdRecovery`。

### 7.3 三分表核对（计划 §3.4 `:171-179`）—— `VERIFIED`（第 3 行的摘要上报说法除外，见下）

| 请求类型 | 代码路径 | 结论 |
|---|---|---|
| Recovery 合格（`qualifyRecovery` 通过） | `stream.go:961-1005` 建会话；`:1151-1167` `rec.append` 数据+摘要同属会话；`:1692` `publishRecoveryBlobResult` 发布；A1 由 `blobHandoverEligible`（`:1116-1121`）判条件 | `VERIFIED` |
| Recovery 不合格（普通可缓存） | `stream.go:1088-1105` `cacheable && !recoveryOwned` 开普通 `.part`；`:1182` 普通 `hasher`；`:1117` `blobHandoverEligible` 要求 `recoveryOwned` → 不触发 A1；`blob_recovery.go:764-766` 返回 false 走普通流 | `VERIFIED` |
| no-store/private 等不允许落盘 | `stream.go:844` `cacheable := plan.Cacheable && !g.lowDisk()`；`:846-853` `OnResponse`/低盘覆盖；`:855-857` 超上限 `cacheable=false`；`:1088` 条件不成立 → `part` 保持 nil；`:1580-1589` `part == nil && !recoveryOwned` 直接 `RecordTraffic(TrafficBypass)` 返回；`:1117/1119` 要求 `recoveryOwned && cacheable` → 不进入缓存恢复交接 | 后端隔离与「不进入交接」`VERIFIED`；「仅 hasher 算整份摘要供上报」`NOT_VERIFIED`（见下） |

### 7.4 透传摘要说法反证
计划 `:54` 与 `:177` 称「透传整份仍算 SHA 供上报/校验」；但只读源码显示：
- `hasher.Write(b)` 仅出现在 `stream.go:1182`（`if part != nil` 分支内）与 `:1149/:1163`（Recovery 故障接管分支）；
- 透传 `part == nil` 且 `recoveryOwned == false` 时在 `:1580-1589` 提前 `return`，未调用 `hasher.Sum`；
- `checkDigest`（`:1661`）亦在该 return 之后，透传路径不执行。
→ 该计划描述与当前基线不符，标 `NOT_VERIFIED`（反证成立）。

---

## 8. 偏离与风险汇总

- **P2-1（行号漂移）**：计划 `:49` 锚点 `blob_recovery.go:602 saveProgress` 实际为 `:604`；计划 `:49` 锚点 `cache/recovery.go:1085 SaveProgress` 实际为 `:1088`；计划 `:61` 锚点 `keepPartial` 对账 `:1788-1792` 实际为 `:1789-1793`。语义一致，仅行号引用漂移，实施时按当前基线下锚点复核。
- **P2-2（测试缺口）**：摘要接管偏移 `b[rec.have-before:]`（`stream.go:1163`）无具名测试（`*_test.go` 检索 0 命中），`NOT_VERIFIED`；T12/T13 落地时应补部分落盘场景的偏移断言。
- **P2-3（计划-代码描述不符）**：透传路径「仅 hasher 算整份摘要供上报」（计划 `:54/:177`）在基线中不成立（`stream.go:1580-1589` 提前返回、`:1182` 仅在 `part != nil` 执行）；若统一引擎需保留该能力，须单列为行为变更，不得默认沿用。

未发现 P0（核心不变量破坏）或 P1（需降级/阻塞实施）级偏离：7 个取证项的主链条在基线中均可直接确认，五项半失败语义（计划 `:56-65`）与三分表（`:171-179`）的后端隔离部分落地一致。

---

## 9. P0/P1/P2 计数

| 级别 | 计数 |
|---|---|
| **P0** | **0** |
| **P1** | **0** |
| **P2** | **3** |

（P2 为上述 P2-1/P2-2/P2-3；`NOT_VERIFIED` 项共 2 处：§6.4 摘要接管偏移、§7.4 透传摘要上报。）
