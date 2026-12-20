# 3.5.36 G0 · `sealed` 使用矩阵（任务 A-9）

基线 HEAD `89b077a31f0a483de9c39e6dd25c10cf2ebc8786`。所有行号来自只读 `grep -n` / `read_file`。
检索命令与原始输出（工作目录 `/opt/data/cache/scratch/ml-3.5.36/repo`）：

```
$ grep -rn '\bsealed\b' --include='*.go' .
./internal/gateway/stream.go:913:	sealed := plan.ResourceKind == adapter.ResourceBlob
./internal/gateway/stream.go:920:	if sealed && cacheable && !recoveryCacheControlForbidden(resp.Header) && pm == nil && have == 0 && total > 0 && !g.lowDisk() {
./internal/gateway/stream.go:1145:		if sealed {
./internal/gateway/stream.go:1356:				if sealed && r.Context().Err() == nil {
./internal/gateway/stream.go:1413:		if sealed {
./internal/gateway/stream.go:1466:		if sealed {
./internal/gateway/stream.go:1481:		if sealed {
./internal/runner/coord.go:165:// 共识规则版本快照（本版固定为 1）；sealed 表示注册期已结束。这三个字段
./internal/runner/coord.go:173:	sealed      bool // barrier 写锁保护
./internal/runner/round_lifecycle.go:56:	if rd.sealed || !rd.valid {
./internal/runner/round_lifecycle.go:75:// gate → barrier.Lock → sealed=true。seal 后不再接受注册，members 变为只读。
./internal/runner/round_lifecycle.go:83:	rd.sealed = true
```

- `grep -rn '\bsealed\b' --include='*_test.go' .` → **无任何命中**（`*_test.go` 中不出现 `sealed`）。
- `grep -rn 'blobIntegrity\|coldRecoveryEligible\|blobHandoverEligible' --include='*.go' .` → **无任何命中**：三个新概念在基线中均不存在，均为 G1/P2 待引入。
- 注释/文档（如 `internal/gateway/blob_recovery.go:37`、`docs/...`）出现 `serveBlob` 等字样但非 `sealed` 变量，不列入本矩阵。

---

## 1. 网关 Blob 的 `sealed`（`internal/gateway/stream.go` 局部变量，7 处）

| # | 位置 | 当前语义（证据） | 建议映射 | 拆分影响 / 必须保持原义 |
|---|---|---|---|---|
| 1 | `internal/gateway/stream.go:913` | 定义 `sealed := plan.ResourceKind == adapter.ResourceBlob`；注释 (:912) 说明 3.5.30 起 blob 首头提交后不再 `trySwitch/midFill`。 | `blobIntegrity`（此值即“是 Blob”）；另外**新定义** `coldRecoveryEligible` 与 `blobHandoverEligible`。 | 值本身应保持不变：`true` 当且仅当 Blob Plan（`internal/adapter/registryadapter/registry.go:414` 设 `ResourceKind=ResourceBlob`）。若把 `blobHandoverEligible` 直接赋给这里，会改变本变量所有下游含义。 |
| 2 | `internal/gateway/stream.go:920` | 冷恢复建立条件：`sealed && cacheable && !recoveryCacheControlForbidden(resp.Header) && pm == nil && have == 0 && total > 0 && !g.lowDisk()`；内层再 `qualifyRecovery(...)` 且 `total <= q.maxBytes` (:921)。 | `coldRecoveryEligible`（保持原合取式，逐项不改）。 | **必须保持原义**：不得把 `blobHandoverEligible` 塞进此条件，否则无 A1 资格的 Blob 将不再建立 RecoverySession，破坏 `recoveryOwned` 冷流（`internal/gateway/stream.go:966`）与任务书 §2.3:93-95 / §4.2:198。也不得删 `pm == nil`、`have == 0`、`total > 0`、no-store/private、低盘、上限任一条件。 |
| 3 | `internal/gateway/stream.go:1145` | `onSlow` 开头 `if sealed { return }`；注释 (:1143-1144) 明确封 `trySwitch` 与 `midFill`，慢而未断继续当前连接。 | **不属于三类**；应保留为独立的“Blob 旧换源禁用”语义（可命名 `blobLegacySwitchForbidden`），与 `blobHandoverEligible` 解耦。 | **必须保持原义**：所有 Blob 在发头后都不得进入旧 `trySwitchWithSpeed` (:1154) 或 `midFill` (:1163)；任务书 §3.2:146、§4.2:202 要求 A1 成功后只走新引擎、不回落旧路径。若改挂 `blobHandoverEligible`，会在“无合格目标”时错误地重新开放旧换源；若改挂 `blobIntegrity`，会把完整性保护与换源策略耦合。 |
| 4 | `internal/gateway/stream.go:1356` | 断流分支：`if sealed && r.Context().Err() == nil` → `rec.checkpoint()` (:1361) + `abortBlobResponse` (:1363)；注释 (:1357-1359) 说明防止伪成功 EOF。 | `blobIntegrity`。 | **必须保持原义**：保留 `r.Context().Err() == nil`（客户端取消不误判源故障，:1352-1354）、checkpoint 先于 abort、HTTP/1 RST / H2 `ErrAbortHandler`（`internal/gateway/abortconn.go:43-62`）。若误用 `blobHandoverEligible`，未获 A1 资格的 Blob 断流将不再异常终止。 |
| 5 | `internal/gateway/stream.go:1413` | 长度不符：`if sealed { abortBlobResponse }`；前文 `DropPartial` (:1405)、`outcomeFail` (:1408)、`rec.checkpoint()` (:1411)。 | `blobIntegrity`。 | **必须保持原义**：不提交缓存、不写第二个 HTTP 状态、checkpoint 先于 abort。 |
| 6 | `internal/gateway/stream.go:1466` | `ExpectSHA` 不符：`if sealed { abortBlobResponse }`；前文 `DropPartial` (:1457)、`failAndDrop` (:1458-1460)、`verifyFail.Add(1)` (:1462)、`recordIntegrityFailure` (:1463)。 | `blobIntegrity`。 | **必须保持原义**：最终 SHA 是缓存提交硬门槛；客户端已收字节不可撤回（任务书 §7.2:371-372）。不得因“已具备接管资格”而跳过。 |
| 7 | `internal/gateway/stream.go:1481` | 上游声明摘要不符：`if sealed { abortBlobResponse }`；前文 `checkDigest` (:1472)、`DropPartial` (:1473)、`failAndDrop` (:1474-1476)、`verifyFail.Add(1)` (:1478)。 | `blobIntegrity`。 | **必须保持原义**：`checkDigest` 当前只看 `Content-Digest`/`Digest`/`X-Checksum-Sha256`/`x-amz-checksum-sha256`（`internal/gateway/digest.go:16-33`），**未处理 `Docker-Content-Digest`**；A1 应新增 Blob 专用校验，不改本通用函数语义（任务书 §2.4:111）。 |

### 小结：`sealed` 实际承载的三种（实为四种）含义

1. **Blob 身份**（:913）→ `blobIntegrity` 的取值来源。
2. **冷恢复建会话资格**（:920）→ `coldRecoveryEligible`。
3. **旧换源禁用**（:1145）→ 独立不变量，三类中无对应项，必须原样保留。
4. **提交后完整性异常终止**（:1356、:1413、:1466、:1481）→ `blobIntegrity`。

`blobHandoverEligible` 在基线中**没有任何调用点**（新概念）；它只应出现在 A1 触发处，不得替换 2/3/4 任一处。

---

## 2. `internal/runner` 中的同名 `sealed`（与本任务无关，必须保持原义）

| 位置 | 当前语义 | 映射建议 | 说明 |
|---|---|---|---|
| `internal/runner/coord.go:165` | 注释：“sealed 表示注册期已结束”。 | 不适用（NOT_APPLICABLE） | 共识轮次屏障字段，非 Blob。 |
| `internal/runner/coord.go:173` | `round.sealed bool // barrier 写锁保护`。 | 不适用 | 与 Gateway 局部变量无数据流关系。 |
| `internal/runner/round_lifecycle.go:56` | `if rd.sealed || !rd.valid { return false }`：拒绝已封口轮次的成员注册。 | 不适用 | 保持原义。 |
| `internal/runner/round_lifecycle.go:75` | 注释：`gate → barrier.Lock → sealed=true`，seal 后 members 只读。 | 不适用 | 保持原义。 |
| `internal/runner/round_lifecycle.go:83` | `rd.sealed = true` 唯一写点。 | 不适用 | 保持原义。 |

---

## 3. 拆分会改变的行为 vs 必须保持原义

### 会改变的行为（仅当错误替换时发生，均属禁止项）

- 把 :920 的条件改成 `blobHandoverEligible`：冷 Blob 不再建立 RecoverySession → `recoveryOwned` 路径消失，跨请求恢复/冷流发布语义被破坏（对照 `internal/gateway/blob_recovery.go:57-106`、`:628-639`）。
- 把 :1145 改成 `blobHandoverEligible` 或删除：Blob 发头后重新进入 `trySwitchWithSpeed`/`midFill`（`internal/gateway/stream.go:1154`、`:1163`），直接违反任务书 §4.2:202。
- 把 :1356/:1413/:1466/:1481 任一处改成 `blobHandoverEligible`：无 A1 资格的 Blob 断流/长度不符/摘要错误不再异常终止，变成伪成功 EOF，违反任务书 §11.6:669-679。
- 让 `blobIntegrity` 在成功接管后变 false：违反 §3.1:138“Blob 原有完整性保护、最终 SHA-256、缓存发布和失败异常终止语义保持不变”。

### 必须逐字保持的原义（A1 接入时不得改动）

- `sealed` 取值 = `plan.ResourceKind == adapter.ResourceBlob`（:913）。
- 冷恢复建会话的**完整合取式**（:920-921）。
- `onSlow` 对 Blob 无条件 return（:1145-1147）。
- 4 个 abort 点的调用顺序：先 `savePartial`/`DropPartial`/`checkpoint`/`failAndDrop`/`verifyFail`，后 `abortBlobResponse`（:1355-1364、:1405-1415、:1457-1469、:1473-1483）。
- 客户端取消不记源故障的 `r.Context().Err() == nil` 条件（:1352-1356、:1407-1413）。
- `abortBlobResponse` 仅在 ServeHTTP goroutine 调用、HTTP/1 RST / H2 `panic(http.ErrAbortHandler)`（`internal/gateway/abortconn.go:43-62`）。

### 无法验证 / 未覆盖

- **NOT_VERIFIED**：`*_test.go` 中无任何 `sealed` 具名测试，因此“拆分后不丢失 Blob abort 与恢复路径语义”目前只能由上述代码路径静态证明，尚无基线测试直接钉死；任务书 §11.6 的具名测试需在实施阶段补齐。
- **NOT_VERIFIED**：`blobHandoverEligible` 的严格条件在基线代码中不存在（检索无命中），无法从现有代码给出其判定式；只能引用任务书 §4.3:204-225 的设计约束。
