# 3.5.36 G0 · 恢复分支矩阵（任务 A-3）

基线 HEAD `89b077a31f0a483de9c39e6dd25c10cf2ebc8786`。所有 `文件:行号` 来自只读 `read_file` / `grep -n`；路径相对 repo 根。
说明：本文的“入口条件/状态变量/失败路径”均指**基线 3.5.35** 实际代码；A1 尚未实现。

---

## 分支 A：`recoveryOwned` 冷流（本次 streamBody 建立并持有 session）

| 项 | 证据 | 内容 |
|---|---|---|
| 入口条件 | `internal/gateway/stream.go:920-921` | `sealed && cacheable && !recoveryCacheControlForbidden(resp.Header) && pm == nil && have == 0 && total > 0 && !g.lowDisk()`；再过 `qualifyRecovery` 且 `total <= q.maxBytes`。`qualifyRecovery` 细则见 `internal/gateway/blob_recovery.go:57-106`。 |
| 建立 | `internal/gateway/stream.go:922-962` | `AcquireRecovery` → `PeekMeta` → 三分支（meta 读失败 :935-942 / 已有进度 :943-947 / 其他 `Begin` :948-960）→ `newColdRecovery` (:957)。 |
| 状态变量 | `internal/gateway/stream.go:966`；`internal/gateway/blob_recovery.go:580-591`；`internal/gateway/stream.go:992-1000` | `recoveryOwned := rec != nil`（建立后固定，不随后续 `rec=nil` 重算）；`coldRecovery{sess,q,meta,have,since,asyncProgress,lastCheckpoint,failed,completed}`；`sent`、`written`、`unverified`、`crossSource`、`committed`；`outcome`。 |
| 写块 | `internal/gateway/stream.go:1070-1135`；`internal/gateway/blob_recovery.go:660-678` | `rec.append` → `out.Write` → `sent +=`；`rec.have` 按真实 `n` 增长（`internal/gateway/blob_recovery.go:661-665`）；`n != len(b)` → `io.ErrShortWrite` (:669-671)。 |
| 进度保存 | `internal/gateway/blob_recovery.go:604-626`、`:674-676` | 时间 ≥1s 或字节 ≥64MiB 时 `saveProgress()`；常量 `recoveryProgressInterval/bytes` 在 `:597-600`；不 fsync。 |
| 显式 checkpoint | `internal/gateway/blob_recovery.go:680-698` | `checkpoint()` 重建带身份 meta + 复制 Mixed/LastSource* (:687-689)，调 `sess.Checkpoint(m)` (:691)。 |
| 失败路径 1：append 失败 | `internal/gateway/stream.go:1079-1097` | `SnapshotDigestState` → `hasher.UnmarshalBinary`；接管失败 `failAndDrop + abortBlobResponse` (:1090-1092)；接管成功 `hasher.Write(b[rec.have-before:])` (:1094)，`rec.failAndDrop(); rec=nil` (:1095-1096) 后普通流继续。 |
| 失败路径 2：断流 | `internal/gateway/stream.go:1351-1365` | 非客户端取消则 `outcomeFail`；`savePartial()`；`sealed && ctx.Err()==nil` → `rec.checkpoint()` (:1361) + `abortBlobResponse` (:1363)。 |
| 失败路径 3：长度不符 | `internal/gateway/stream.go:1404-1417` | `DropPartial`；`rec.checkpoint()` (:1411)；`sealed` → abort (:1413-1415)。 |
| 失败路径 4：async checkpoint / Digest 失败 | `internal/gateway/stream.go:1432-1450` | `WaitAsyncCheckpoint` 或 `Digest` 失败 → `failAndDrop + outcomeFail + abortBlobResponse`。 |
| 失败路径 5：摘要不符 | `internal/gateway/stream.go:1454-1485` | ExpectSHA 或上游摘要不符 → Drop、`failAndDrop`、`verifyFail++`、`outcomeFail`、`sealed` → abort。 |
| 成功收尾 | `internal/gateway/stream.go:1486-1516`；`internal/gateway/blob_recovery.go:456-550` | `Digest` 与 `rec.q.sha` 一致 → `publishRecoveryBlobResult` (:1503) → `owned.Publish` (`blob_recovery.go:497-500`) + `CachePutRecoveryAtomic` (:545) → `rec.completed=true` (:1510)、`sess.Drop()` (:1511)。 |
| 退出屏障缺口 | `internal/gateway/stream.go:971-976`；`internal/gateway/blob_recovery.go:721-731` | `waitReaderDone(currentReaderDone, 2*time.Second)` 返回值被丢弃；超时仍 `finalRec.release()`。**超时不构成 Release 硬门禁**。 |
| 安全边界 | `internal/gateway/stream.go:1082-1097`、`:1116` | 全仓无 `rec.have == sent` / `sent == have` 断言（只读检索无命中）；`rec.have > sent` 只在写入过程中可推断，未在完整 `writeChunk()` 返回处显式验证 → **NOT_VERIFIED**。 |

## 分支 B：`tryRecovery()` 跨请求恢复

| 项 | 证据 | 内容 |
|---|---|---|
| 入口条件 | `internal/gateway/registry.go:354-356`；`internal/gateway/blob_recovery.go:762-766` | `serveBlob` 在缓存未命中、非 HEAD、无客户端 Range、持锁后调用；`tryRecovery` 先 `qualifyRecovery`，失败返回 false 交回 `fillStream`。 |
| 资格/预算 | `internal/gateway/blob_recovery.go:767-780` | Scope 耗尽 → 503 且 handled=true；`AcquireRecovery(ctx, q.identity)` 失败：ctx 取消 → 408，否则返回 false。 |
| LOAD | `internal/gateway/blob_recovery.go:784-830` | `sess.Load(q.identity)`；`ErrRecoveryMeta` → `Drop`，其他 IO 错误保留状态并 return false (:794-805)；`meta==nil && reader==nil` 时尝试 legacy 导入 (:806-826)；`recoveryMetaMatches(meta,q) && reader != nil` 才继续，否则 `Drop` + false (:827-830)。meta 匹配规则 `internal/gateway/blob_recovery.go:265-273`。 |
| 状态变量 | `internal/gateway/blob_recovery.go:833-845`；`:922-931` | `total, have := meta.Total, meta.Have`；`stream *recoveryStream`（GET 且 `have < total` 才创建）；`recoveryStream{w,plan,q,total,prefix,have,committed,flushed}`。 |
| 失败前置 | `internal/gateway/blob_recovery.go:834-838` | lowDisk → `Drop` + 507，handled=true。 |
| 流式提交 | `internal/gateway/blob_recovery.go:1082-1086`；`:946-960` | 第一个 `recoveryAccept` 才 `stream.commit(g)`：写 200 + `io.CopyN` 已校验前缀 + `Flush`；此后不可回退写错误状态。 |
| 失败路径 | `internal/gateway/blob_recovery.go:847-868` | `recoveryFetchLoop` 出错：已 committed 只能截断连接；非 `recoveryPendingFailure` 则 `sess.Drop()`；`recoveryFailure` 按 code/msg 写错误（未 committed 时）。 |
| 摘要/发布失败 | `internal/gateway/blob_recovery.go:871-901` | `Digest() != q.sha` → Drop + 502 或截断；`publishRecoveryBlobResult` 失败 → Drop + 对应错误（已 committed 只记截断）。 |
| 成功 | `internal/gateway/blob_recovery.go:902-915` | `sess.Drop()`；未 committed 时写 200 头并从发布文件 `io.Copy`。 |
| 与 A1 的关系 | `internal/gateway/blob_recovery.go:760-762` | 本分支是**跨请求**顺序恢复；A1 目标是 `recoveryOwned` 冷流协同，任务书 §4.3:225 明确不重写此路径。 |

## 分支 C：`recoveryFetchLoop()` 顺序多源追加 + `appendChecked` 元数据

| 项 | 证据 | 内容 |
|---|---|---|
| 入口 | `internal/gateway/blob_recovery.go:847-848`；`:975-979` | `tryRecovery` 在 `have < total` 时调用；`targets := g.targets(plan,nil)`，无目标直接 `errors.New("恢复没有可用目标")`。 |
| 状态变量 | `internal/gateway/blob_recovery.go:980-986` | `restart []fetchTarget`、`lastErr`、`progress := newColdRecovery(sess,q,total)`、`asyncProgress=true`、`progress.have=have`、`copyMeta := *meta`；`have` 为循环内更新的返回值。 |
| 目标筛选 | `internal/gateway/blob_recovery.go:1052-1089` | 每轮先查 ctx 取消 (:1053-1055) 与 Scope 耗尽 (:1056-1058)；`recoveryFetch` 拨号 (:1059)；可接力错误 `recoveryTargetRelayable` → 下一目标 (:1061-1064, 规则 :331-339)；`validateRecoveryResponse` 得 verdict (:1067)；`recoveryNoStore` 立即失败 (:1069-1072)、`recoveryRestartTarget` 入 restart (:1073-1076)、`recoveryProtocolError` 记 lastErr 继续 (:1077-1080)。 |
| 头校验规则 | `internal/gateway/blob_recovery.go:162-262` | `have==0` 仅接受严格 200(CL==total) 或严格 206(start=0/end=total-1/total==total/CL==total) (:182-218)；`have>0` 仅严格 206(start=have/end=total-1/total固定/CL=total-have) (:221-241)；200/412/416(N≤Have) → restart (:242-258)；重复头/编码/multipart/no-store 拒绝 (:142-180)。 |
| **`appendChecked` 元数据更新** | `internal/gateway/blob_recovery.go:1005-1016` | 每次成功追加前依次设置 `progress.meta.LastSourceKind = recoverySourceKind(t)` (:1006)、`LastSourceID = sourceIDFor(t)` (:1007)、`LastEndpointID = sourceIDFor(t)` (:1008)、`Mixed = true` (:1009)，然后 `progress.append(buf)` (:1010)、`have = progress.have` (:1011)；失败包装为 `recoveryFailure{507,...}` (:1012-1014)。`recoverySourceKind` 见 `internal/gateway/blob_recovery.go:1183-1188`（`t.c != nil` → `"candidate"`，否则 `"official"`）。 |
| 读体顺序 | `internal/gateway/blob_recovery.go:1018-1050` | 64KiB 缓冲 (:1024)；超长拒绝 (:1028-1030)；`appendChecked` 先于 `stream.send` (:1031-1036)；短读 `remain != 0` 报错 (:1046-1048)。 |
| 失败保留进度 | `internal/gateway/blob_recovery.go:987-1003` | 非 `recoveryFailure`、非成功路径才 `progress.checkpoint()`；checkpoint 再失败 → 507；否则 `have>0` 包装 `recoveryPendingFailure` 使上层不 Drop。 |
| 全局零起一次 | `internal/gateway/blob_recovery.go:1095-1124` | 所有目标未补齐且有 restart 目标：取 `restart[0]`、`sess.Reset()`、`have=0`、`progress` 归零、`stream.have=0`、重新 `recoveryFetch(...,0,total)` 并只接受 `recoveryAccept`。 |
| 探测资格 | `internal/gateway/blob_recovery.go:1152-1179` | `ReserveProbe` (:1156)；200/206 包装 `probeSettlingBody` (:1165-1175)；其他状态/错误立即 `ReleaseProbe`。 |
| 与 A1 的关系 | 任务书 §6.2:317-325 | A1 复用 `Mixed/LastSourceKind/LastSourceID/LastEndpointID` 更新规则，但不复用整条顺序循环；探测开始不改元数据，仅切换成功后更新。基线已具备该更新语义。 |

## 分支 D：legacy partial 导入

| 项 | 证据 | 内容 |
|---|---|---|
| 入口条件 | `internal/gateway/blob_recovery.go:806-808` | `tryRecovery` 的 LOAD 阶段：`meta == nil && reader == nil` 才尝试导入；不解析/拨号旧 metadata URL（注释 :735-739）。 |
| 资格 | `internal/gateway/blob_recovery.go:740-750` | `g.cache.ReadPartial(plan.CacheKey)` 成功；`pm.Size > 0 && <= q.maxBytes && pm.Have > 0 && pm.Have <= pm.Size`；`sess.ImportLegacy(plan.CacheKey, pm.Size)` 成功且 `0 < imported.Have <= imported.Total`。 |
| 身份补齐 | `internal/gateway/blob_recovery.go:752-757` | `newRecoveryMetaFor(q, imported.Total, imported.Have, "candidate", imported.PrefixSHA256)`；`full.Mixed = true`；`sess.Checkpoint(full)` 成功才返回 true。 |
| 底层原语 | `internal/cache/recovery.go:1360-1424` | `BeginFill` 登记 (:1370)；`O_NOFOLLOW` 打开旧 part (:1373)；严格 flock (:1389)；`resetPart` (:1396)；`io.CopyN` 复制 (:1399-1402)；锁内重算前缀 SHA (:1403-1408)；meta 持久化后 `DropPartial` (:1418-1422)。 |
| 导入后 | `internal/gateway/blob_recovery.go:808-825` | 再次 `sess.Load(q.identity)`；`ErrRecoveryMeta` → Drop，其他错误保留状态并 return false。 |
| 失败路径 | `internal/gateway/blob_recovery.go:741-750`、`:817-825` | 任一条件不满足 → `importLegacyRecovery` 返回 false，回退普通冷流；Hash 不符由 Load 自身 fail closed（`internal/cache/recovery.go:499-537` 的 meta 校验 / `hashFilePrefixInto` :488-495）。 |
| 与 A1 的关系 | 任务书 §4.3:220-223 | `have > 0` 的跨请求恢复路径被 A1 排除；本分支保持原义。 |

## 分支 E：写盘失败 SHA handoff（`SnapshotDigestState`）

| 项 | 证据 | 内容 |
|---|---|---|
| 入口条件 | `internal/gateway/stream.go:1082-1085` | `rec != nil` 且 `rec.append(b)` 返回错误（部分写入或短写）；此时 session 仍持真实落盘前缀的 SHA 状态。 |
| 原语 | `internal/cache/recovery.go:1229-1238` | `SnapshotDigestState()` 在 `stateMu` 内 `ensureActive()`，返回 `sess.hasher.(encoding.BinaryMarshaler).MarshalBinary()`；不落盘、不跨进程、不在热循环 clone。 |
| 接管状态变量 | `internal/gateway/stream.go:1083`、`:1094` | `before := rec.have`；`b[rec.have-before:]` 为“session 已落盘但普通 hasher 未计入”的部分。 |
| 接管路径 | `internal/gateway/stream.go:1085-1096` | `SnapshotDigestState` → `hasher.(encoding.BinaryUnmarshaler).UnmarshalBinary(state)`；若 snapshot/Unmarshal 失败 → `rec.failAndDrop() + abortBlobResponse` 并 return error (:1089-1093)；成功 → `hasher.Write(b[rec.have-before:])`，`rec.failAndDrop(); rec = nil` (:1094-1096)，之后按普通流 `out.Write`/`part.Write`/`hasher.Write(b)` 继续。 |
| 后续语义 | `internal/gateway/stream.go:1079-1081`、`:1486-1492` | `recoveryOwned && rec == nil` 时后续块只写普通 hasher；收尾 `rec == nil` 分支只记 Bypass 并 `outcomeOK, committed=true`，不再发布恢复缓存（:1487-1492）。 |
| 测试覆盖 | `internal/cache/recovery_async_failclosed_test.go:31`、`internal/cache/recovery_performance_test.go:122-131`、`internal/cache/recovery_concurrent_lifecycle_test.go:40` | 基线测试调用 SnapshotDigestState 与 UnmarshalBinary；**未找到** gateway 层针对 `b[rec.have-before:]` 偏移正确性的具名测试（只读检索 `grep -rn 'rec.have-before' --include='*_test.go' .` 无命中）→ 该接管偏移正确性 **NOT_VERIFIED**。 |
| 与 A1 的关系 | 任务书 §6.3-6.4:327-342 | Append/Checkpoint 故障后 `recoveryOwned` 立即失效；基线 `recoveryOwned` bool 不重算但实际判据是 `rec == nil`，A1 必须显式重算 `!rec.failed && !rec.completed`。 |

---

## 汇总：五分支的互斥/先后关系（证据）

1. `serveBlob` 先 `tryRecovery`（跨请求，分支 B/D/C），handled=true 即返回；否则进 `fillStream` → `streamBody`（分支 A/E）。证据：`internal/gateway/registry.go:354-357`。
2. 分支 A 只在 `pm == nil && have == 0`（冷流）建立；分支 B/C/D 要求 `meta.Have > 0` 或 legacy partial 存在。证据：`internal/gateway/stream.go:920`、`internal/gateway/blob_recovery.go:265-273`、`:745`。
3. 分支 E 是分支 A 的失败降级，不新增 writer：一旦 `rec = nil`，普通 `hasher` 接管 SHA（`internal/gateway/stream.go:1080`、`:1113`）。
4. 所有分支最终摘要校验都保留：`ExpectSHA` 比对在 `internal/gateway/stream.go:1454`（A/E）与 `internal/gateway/blob_recovery.go:871-882`（B/C/D）。
