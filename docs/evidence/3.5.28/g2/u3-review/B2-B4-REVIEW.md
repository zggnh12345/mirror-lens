# U3 批 2–4 独立复核报告（EP-P1-03/04、R-08、SN-06）

## 结论

- Verdict：**CHANGES_REQUIRED（P0=0 / P1=1 / P2=3）**。
- 代码、具名测试、5 项复核人变异：**PASS**；EP-P1-03、EP-P1-04、R-08、SN-06 在生产代码层面均具备关闭条件。
- 阻断项只在台账证据链：`G2-CURRENT-STATE.md:97` 仍把 R-08 记为 `OPEN_G2`，与同文件计数表及 `G2-FINDINGS-MATRIX.md:94` 的 `FIXED_PENDING_REVIEW` 直接冲突；另有 3 项 P2 证据绑定不精确。修正台账前不建议执行状态切换。
- 可关闭清单（修正 P1/P2 后）：`EP-P1-03`、`EP-P1-04`、`R-08`、`SN-06`。当前快照下不可直接关闭。

## 0. 冻结快照与只读纪律

- 固定代码快照：`4d8feb00171de2a0bff53d2654a80d8568ae21b9`（`fix(3.5.28): U3 batch 4 invalidate stale SN diagnostics`）。
- 复核对象通过 `git archive 4d8feb0` 解包到 `/opt/data/cache/scratch/u3-review/snap-4d8feb0`；原仓库未写入。所有变异只发生在 `/opt/data/cache/scratch/u3-review/mutants/` 的独立副本中。
- 明确排除：`51493f6`（U3 批 5）及其后提交、未提交改动。复核期间观察到分支 HEAD 外部前移到 `0add1cf`（U3 批 6）；该提交同样未纳入。
- 测试环境：`PATH=/opt/data/cache/tools/go/bin`，`GOPATH=/opt/data/cache/scratch/g0-gopath`，`GOCACHE=/opt/data/cache/scratch/g0-gocache`，`GOTOOLCHAIN=local`，`TMPDIR=/tmp`。

## 1. Diff 范围核验

`git diff --name-status 4b0789e^..4d8feb0`：15 文件，`396 insertions(+), 30 deletions(-)`。

| 批次 | 实际提交 | 本次范围 | 证据审计行 |
|---|---|---|---|
| U3-B2 | `4b0789e` | `internal/store/host.go`、`endpoints.go`、`ep_p1_0304_test.go` + 3 份台账 | `AUDIT-ENDPOINT-BATCH.md:20-115` |
| U3-B3 | `58287af` | `internal/safehttp/redirect_guard.go`、`redirect_guard_test.go`、`safehttp.go`；`internal/gateway/gateway.go`、`pin.go`、`registryauth.go` + 3 份台账 | `AUDIT-REDIRECT-BATCH.md:42-122` |
| U3-B4 | `4d8feb0` | `internal/store/endpoint_batch.go`、`endpoint_probe.go`、`sn06_test.go` + 3 份台账 | `AUDIT-GATEWAY-BATCH.md:160-203` |

- 三批均落在审计建议的文件边界内；无 schema / `canonical.sql` / 配置变更。
- `4d8feb0..HEAD` 的改动与工作区 `M internal/store/*`、`?? internal/store/realm_p2_05_test.go` 全部排除，未参与测试或判定。

## 2. 代码核验（按冻结快照行号）

### 2.1 EP-P1-03（ReplaceEndpoint）

- `internal/store/host.go:212`：`CheckEndpointAdmission(origin)` 在 `beginImmediate`（`:216`）之前调用，FakeIP 字面量在任何写入前失败；`internal/store/endpoints.go:185-197` 拒绝 `198.18.0.0/15` 与 `fc00::/18`。
- `:234-264`：读取全部 `instr(origin,'#retired-')=0` 行（含 disabled 但未退役），`len>1` 时返回 `ErrEndpointReplaceMultiActive`（`endpoints.go:54`），写前整笔不落库。
- `:268-273`：以规范化 `origin` 与唯一旧行比较，同址直接提交、`Changed=false`，不再与原始 `sources.base_url` 字符串比较。
- `:276-296`：一个 `BEGIN IMMEDIATE` 连接内先退役旧行（墓碑 + `gen+1`），再 `INSERT` 新行；避免出现旧 `UNIQUE(node_id, origin)` 冲突。
- 具名测试：`TestEP_P1_03_ReplaceSameRawAddressIdempotent`、`TestEP_P1_03_ReplaceRejectsMultipleActiveBeforeAnyWrite`、`TestEP_P1_03_ReplaceRejectsFakeIPLiteral`（均 PASS）。

### 2.2 EP-P1-04（Realm 来源）

- `internal/store/host.go:298-310`：仅当唯一旧行 `enabled=1 AND preferred=1` 时复制 Realm；旧行已在这一步之前退役。非 preferred 来源不复制、不猜测。
- `INSERT ... SELECT ... ON CONFLICT(endpoint_id,host) DO NOTHING` 防主键冲突；来源固定为 `olds[0].id`，不再遍历多旧行。
- 具名测试：`TestEP_P1_04_ReplaceCopiesRealmFromSinglePreferredSource`、`TestEP_P1_04_ReplaceDoesNotSeedFromNonPreferredSource`（均 PASS）。

### 2.3 R-08（外层 10 跳）

- `internal/safehttp/redirect_guard.go:11` 定义 `OuterRedirectLimit = 10`；`:17-21` 以 `len(via) > 10` 拒绝第 11 跳，返回 `ErrOuterRedirectLimit`，不读取 URL/凭据。
- 4 个自定义 `CheckRedirect` 首行均调用守卫：`safehttp.go:316`、`gateway.go:720`（`applyRedirectPolicyWithTrust` 入口）、`pin.go:239`、`registryauth.go:244`。生产代码中无第 5 处自定义回调（`probe/registryhost.go:769` 仅复用 `base.CheckRedirect`）。
- 既有路径上限（SafeHTTP `MaxRedirects`、Registry 5、Token 3、Pin 5）未改动；守卫只兜第 11 跳。
- 具名测试：`TestR08_OuterTenHopGuard`、`TestR08_PathCapsUnchangedByOuterGuard`（均 PASS）。

### 2.4 SN-06（陈旧诊断失效）

- `internal/store/endpoint_probe.go:79`：`NOT EXISTS` 子查询加入 `h.gen=e.gen`，SNI 配置变化后旧代次成功记录不再抑制入队。
- `internal/store/endpoint_batch.go:207-233`：只在 `enabled/preferred/sni` 实际变化（`continue` 之后）执行 `gen+1` 并 `DELETE FROM checks WHERE source_id=? AND endpoint_id=?`，同一 `BEGIN IMMEDIATE` 事务内完成。
- `health_aggregate.go:64/68/72/201/205/209`、`sources.go:224` 的 `h.gen=e.gen` 在批 4 之前已存在，本批未改；台账第 39 行把它们列为本批文件属于描述不精确（见 P2-03）。
- 具名测试：`TestSN06_SNITouchSchedulesImmediateProbe`、`TestSN06_SNITouchInvalidatesOldTLSFailure`（均 PASS）。

## 3. 实测结果

### 3.1 具名测试（冻结快照，均 PASS）

| 命令 | 结果 | 日志 SHA-256 |
|---|---|---|
| `go test ./internal/store -count=1 -run 'TestEP_P1_03_\|TestEP_P1_04_\|TestSN06_' -v` | 7 个顶层测试 PASS（FakeIP 含 2 子例） | `806e84937f4db4069bf327bef342bead8ccf91e7baee4bcae9b6e0e2d7ecf2bb` |
| `go test ./internal/safehttp -count=1 -run 'TestR08_' -v` | 2 PASS | `95a4e14a68ccfa4e6d5b5f5ebf8312d5c90e13f284132db97b649e33cce80fea` |
| `go test ./internal/store ./internal/safehttp ./internal/gateway ./internal/runner -count=1` | 4 包全 ok（store 29.709s、safehttp 0.006s、gateway 114.744s、runner 11.251s） | `83fcfbf770cc881b3dec220f5c12719f2984debe1d4fea55485cfb179f00b0c7` |

### 3.2 复核人独立变异（每个副本只改 1 个目标文件，均为 EXIT=1 / FAIL）

| 变异 | 修改 | 对应具名测试 | 实测失败点 | 日志 SHA-256 |
|---|---|---|---|---|
| 删多活跃拒绝 | 删除 `host.go:262-264` 的 `len(olds)>1` 分支 | `TestEP_P1_03_ReplaceRejectsMultipleActiveBeforeAnyWrite` | `多活跃必须硬拒绝，得到 <nil>` | `5743a4d75e82f64dcd573cca7b29abbc0cd597dbd69d46cb98bfb078fa3927df` |
| 关闭 preferred Realm 复制 | `host.go:298` 条件改为 `if false {` | `TestEP_P1_04_ReplaceCopiesRealmFromSinglePreferredSource` | `新 Endpoint 应继承两行 Realm，实际 0` | `be1a5d2ef97c2a46397be3aebf889338ed38d63f2bc258e9832c42e7a12d2a96` |
| 10 跳阈值改为 11 | `redirect_guard.go:11` 常量改为 11 | `TestR08_OuterTenHopGuard` | `第 11 跳必须被外层守卫拒绝，得到 <nil>` | `93b6530651f63949a9ab9bf0c10b4c17e17bb913f3d969ff61c5c58a6253934c` |
| 删 `h.gen` 过滤 | `endpoint_probe.go:79` 去掉 `AND h.gen=e.gen` | `TestSN06_SNITouchSchedulesImmediateProbe` | `SNI 变更后旧代次健康记录不得抑制重探` | `68a7646a3f68811875bd3a78501d652995cf0123baba6687347039c3c166168f` |
| 删 `DELETE checks` | `endpoint_batch.go:227-232` 整段删除 | `TestSN06_SNITouchInvalidatesOldTLSFailure` | `SNI 变更后旧 checks 必须删除: remaining=1 err=<nil>` | `5dceed7bdd14fac40b789d035211607222163e2be9497b78da6a7361cd9bcbf7` |

5/5 变异按预期 FAIL，证明具名测试对实现敏感，不是空跑。

## 4. 台账状态与计数

- `G2-FINDINGS-MATRIX.md` 共 81 行，按末列统计：`FIXED_PENDING_REVIEW=41`、`OPEN_G2=15`、`PARTIAL_PENDING_REVIEW=3`、`COVERED_BY_P0_POTENTIAL=7`、`CLOSED=15`，与 `G2-CURRENT-STATE.md:40-47` 的总表逐项一致。
- 子系统计数也与 `:51-62` 一致：Endpoint `0/1/10/1/5`、Redirect/Token `1/1/4/0/6`、Trust/SNI/出站 `3/0/1/0/0`。
- 四项目标行均标 `FIXED_PENDING_REVIEW`（矩阵 `:26/:27/:92/:94`），没有提前写 `CLOSED`，符合状态纪律。
- 但状态文本并非处处一致，见下列 findings。

## 5. Findings

### P1（阻断关闭）

**E-01：`G2-CURRENT-STATE.md:97` 的 R-08 状态未回写，与计数/矩阵冲突。**
- 证据：`:97` 为 `| R-08 | Redirect/Token | OPEN_G2 | — | — |`；同文件计数表把 R-08 计入 `FIXED_PENDING_REVIEW`（41），矩阵 `:94` 也写 `FIXED_PENDING_REVIEW` 并绑定 `TestR08_*`。该节标题为“未关闭/待复核项（矩阵原样）”，R-08 应随矩阵更新而保留在待复核列表但状态改为 `FIXED_PENDING_REVIEW`。
- 影响：独立复核者或后续批处理从当前状态表读到的是“未实施”，与代码和测试事实相反；在修正前无法形成一致的可关闭清单。
- 修复：把 `:97` 状态改为 `FIXED_PENDING_REVIEW`，关联提交改为冻结线上提交（见 P2-01），证据列填 `TestR08_OuterTenHopGuard`、`TestR08_PathCapsUnchangedByOuterGuard` 及本复核报告。

### P2（不阻断代码判定，须随台账一并修正）

**P2-01：矩阵/当前状态引用的 3 个提交不在冻结快照的祖先链上。**
- `G2-FINDINGS-MATRIX.md:26/27/92/94` 与 `G2-CURRENT-STATE.md:95` 引用 `91f8c56`、`4aa90f9`、`cf14c34`；`git merge-base --is-ancestor` 对 `4d8feb0` 均为否。
- 已核对：`91f8c56`↔`4b0789e`、`4aa90f9`↔`58287af`、`cf14c34`↔`4d8feb0` 的 diff 只涉及文档字段“关联提交”，生产/测试代码逐字相同，因此不影响本次代码判定；但证据哈希应改为 `4b0789e`/`58287af`/`4d8feb0`（或同时注明等价重放关系），否则无法从台账直接绑定到冻结快照。

**P2-02：`G2-CURRENT-STATE.md:6` 的“当前代码/测试快照”仍为 `7214b5f`。**
- 该标签早于 U3 批 1–5；应补记 U3-B2/B3/B4 的冻结提交 `4d8feb0` 及本复核报告路径，避免与矩阵的新状态行并存时产生基线歧义。

**P2-03：`G2-LEDGER.md:55`（第 39 行）文件列过度声明。**
- 台账写 `internal/store/{endpoint_probe,endpoint_batch,health_aggregate,sources,endpoints}.go`、`sn06_test.go`；实际 `cf14c34`/`4d8feb0` 只改 `endpoint_batch.go`、`endpoint_probe.go`、`sn06_test.go` 和 3 份台账。`health_aggregate.go`、`sources.go`、`endpoints.go` 的 `h.gen=e.gen` 属于更早基线，本批未改。应缩回真实文件列表或显式标注“已存在、本批未改”。

## 6. 可关闭清单与关闭前置条件

| Finding | 代码/测试/变异 | 台账 | 可关闭判定 |
|---|---|---|---|
| EP-P1-03 | PASS（3 具名 + 变异 FAIL） | `FIXED_PENDING_REVIEW`，无冲突 | 修正 P2-01/02 后可关闭 |
| EP-P1-04 | PASS（2 具名 + 变异 FAIL） | `FIXED_PENDING_REVIEW`，无冲突 | 修正 P2-01/02 后可关闭 |
| R-08 | PASS（2 具名 + 4 调用点 + 变异 FAIL） | **E-01 冲突、P2-01** | 修正 E-01 与 P2-01/02 后可关闭 |
| SN-06 | PASS（2 具名 + 2 变异 FAIL） | `FIXED_PENDING_REVIEW`；P2-03 描述过宽 | 修正 P2-01/02/03 后可关闭 |

本次不把任何项写成 `CLOSED`；未做全仓 `go test ./...` 与竞态门禁（不在指定核验四项内），不影响本批四项定向结论，但也不外溢为整体验收通过。

## 7. 限制与边界

- 仅核验冻结快照 `4d8feb0`；不含 `51493f6`、`0add1cf` 及工作区未提交改动。
- 变异测试为复核人自造、位于仓库外副本；不替代仓库内既有用例，但按任务要求逐项执行。
- 报告正文 SHA-256 见末行；完整文件 SHA-256 在交付摘要中给出。

报告正文 SHA-256（对本行之前全部字节，UTF-8）: 9a9d5c2420b13c149b70a7484114d074ff93628d992ac5c6043012c167db9489
