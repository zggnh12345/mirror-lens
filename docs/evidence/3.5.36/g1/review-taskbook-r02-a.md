# Mirror Lens 3.5.36 R0.2 任务书独立审核报告（审核人 A）

**待审文件**：`docs/3.5.36-unattended-delivery-R0.2.md`
SHA-256 `1a244a734e9c62e129e364ef54deedef95904844b2512f60e7bf10ff3f77f4e4`，commit `1c3c8e5`（已实测复核一致）
基线：`89b077a31f0a483de9c39e6dd25c10cf2ebc8786`，版本常量 `3.5.35`（`internal/version/version.go:13`），`go1.27.3 linux/amd64`（`go.mod:3`）

**VERDICT=CHANGES_REQUIRED**

冻结前必须关闭：P1 × 1（F1）。其余为 P2，建议同批修订。

---

## 一、核验范围与总体结论

### 1. file:line 锚点核验（已抽查 60+ 处，全部真实存在）

| 文件 | 已核验锚点（节选，均存在且语义与任务书一致） | 备注 |
|---|---|---|
| `internal/gateway/stream.go` | 805, 913, 919, 920-921, 966, 974-975, 1009, 1040, 1070-1135, 1079, 1084, 1091, 1096, **1099**, 1107, **1116**, 1142-1154, 1145, 1177, 1258-1269, 1312-1314, 1356, 1391, 1413, 1438, 1448, 1460, 1466, 1476, 1481, 1486, 1496, 1510, 1519, 1524 | `1099` 丢弃 `n`、`1116` 按 `len(b)` 加 `sent`、`1269` 读自由变量 `resp.Body`、`1177` 改 `resp`、`974` 丢弃 wait 返回值、`805` defer 晚于 `972-976` 执行——与任务书/ G0 描述一致 |
| `internal/gateway/watch.go` | 135, 154-159, 190, 317-334, 338-375, 412, 422-427, 439-444 | `slow()` 现状、`RangeCap==1`、`Preferred`、`len(sp)<3`、`KindHandover` 租约均属实 |
| `internal/scheduler/scheduler.go` | 77, 615-669, 693-704, 992-994, 1000-1015, 1020-1022, 1025-1027, 1028-1036, 1503-1505, 1827-1842 | Sticky `+0.5`、GroupRank/Preferred 次序、`KeepProbe` 不挂 ctx、`SettleProbe` 空操作、OutcomeOK 写 Sticky 均属实 |
| `internal/store/sources.go` | 15-18, 20-40, 42-44, 603-668, 685-694, 726-743 | `minProxySpeedBytes=16<<20`、7 天期限、72h 半衰期加权、minN 3/ghcr 2、`RecentProxySpeeds` 无条数门槛均属实 |
| `internal/gateway/parallel.go` | 808-855, 877-889, 1159-1204, 1208-1259 | `done bool` 非原子、`settle()` 看 `ctx.Err()`、`Close` 先关后判、共享派发 ctx、1 字节预检双记账均属实 |
| `internal/cache/recovery.go` | 456-480, 794-831（含 814-819）, 1229-1238 | `Append` 按真实 `n` 更新 hasher、`Release` 内部自带 `waitProgress/waitAsyncCheckpoint`、`SnapshotDigestState` 属实 |
| 其他 | `blob_recovery.go:376-396/705/722-724/1005-1016`；`digest.go:16-33/70-77`；`pin.go:239-252`；`abortconn.go:53-62`；`tasks.go:357-363`；`gateway.go:2262-2267`；`check-version.sh:30-33` | 均一致；`Docker-Content-Digest` 现仅透传/补头/清除，不参与 `digestFromHeader` 校验，属实 |
| G0 证据 | `offset-contract.md:163-179/437-471/502`、`worker-lifecycle.md` §2.2/§3/§6、`probe-settlement-matrix.md` §1-4、`sealed-usage-matrix.md` §1、`source-pool-matrix.md` §1/§4、`baseline-tests.txt`/`baseline-gates.txt`/`run-baseline.sh` | 引用行号存在；`sealed` 共 12 处（gateway 7 + runner 5）属实 |

结论：任务书没有编造行号。发现 3 处"锚点存在但表述不精确/不完整"（F2、F3、F6）。

### 1.1 安全不变量自洽性

`§5.1` 偏移定义、3.5 MiB 算术（4 MiB − 512 KiB）、背压非放弃、`§8.4` 预算（4×(4+4)=32 MiB）、`leadBytes=8×64 KiB`、`crossSource` 默认不置位、`recoveryOwned` 快照 vs `recoveryHealthy` 运行态拆分——内部自洽，无发现阻断性矛盾。`§6.3` 短写无条件前置修复、`§8.3` 退出屏障顺序与 generation 注册表要求均可执行。

### 1.2 G0 六门禁与 D-1..D-10

六门禁裁定表本身与 G0 证据对应；D-2..D-10 与证据/冻结值一致。D-1 存在一处与 R0.1 硬门禁回退条款的冲突，见 F1。

### 1.3 P0–P4 / §11 覆盖

P0 数据来源（`proxySpeedBatch` 上追加 `SpeedRecentKBps`/`SpeedRecentN`，无新查询/表/字段/配置键）明确；P1 前置修复 4 项无条件生效、引擎挂测试开关；探测四类结算、`KeepProbe` 自持令牌、`KindHandover` 租约、探测不写 `proxy_speed`/Sticky（探测阶段）均明确且与 `scheduler.go`/`parallel.go` 现状一致。§11 覆盖 G0 三项基线缺陷（短写、reader generation/退出屏障、`probeSettlingBody` 结算）；仅 Preferred 门槛缺具名测试（F7）。

### 1.4 授权边界 §20

未发现残留"所有者批准内部事项"措辞；`1075` 明确内部阶段主控自定，`1077-1089` 外部边界逐项列出，`1091` 冻结外新事实停边界由主控裁定。F1 只涉及版本范围回退条款的显式覆盖记录，不改变外部边界划分。

---

## 二、Findings

### F1 — P1 — §10.0 门禁 4 / D-1（行 528、532）/ §18.1（行 1038）

- **问题**：R0.1 §"G0 硬门禁"明文规定"任一 G0 硬门禁失败：本版缩回 A2（不开放 `recoveryOwned` Blob 接管），并由所有者重新裁定版本范围；不得自行放宽规则"。R0.2 对基线 FAIL 的门禁 4 改标 `CONDITIONAL`，并由主控裁定"继续 A1，不缩回 A2"，但未显式声明本冻结稿覆盖 R0.1 该回退条款，也未在 `PLAN-FREEZE.txt` 记录该裁定理由。紧接着 §18.1 写成"G0 六项硬门禁全部 PASS 或 CONDITIONAL"，把 G0 证据层尚未证明、只能靠候选代码 P1 修复闭合的项，表述为门禁已闭合，存在降低门槛/自相矛盾。
- **建议修法**：
  1. D-1 增加一句："本冻结稿取代 R0.1 §G0 的 A2 回退/所有者裁定条款；该裁定属内部技术范围，不涉及 §20 外部授权。"
  2. §18.1 改为："G0 证据层为 1 PASS + 5 CONDITIONAL，其中门禁 4 基线为 FAIL；仅在 §10.5 第一批 P1 修复落入候选代码且 §11.9 具名测试全绿后，才允许 CANDIDATE_READY。"
  3. `PLAN-FREEZE.txt` 记录该裁定、理由与对应 P1 提交 SHA。

### F2 — P2 — §4.2 `blobIntegrity` 段（行 215）/ §10.0 门禁 6（行 530）

- **问题**：把 `stream.go:1091`/`:1438`/`:1448`/`:1496` 描述为"绑定 `blobIntegrity` 的既有 abort 路径"。这些行号真实存在，但代码上它们**不是**由 `sealed`/`blobIntegrity` 条件守卫，而是位于 `rec != nil` / `recoveryOwned` 的隐式 Blob 失败路径中**无条件** `abortBlobResponse`（见 `stream.go:1082-1097`、`:1432-1440`、`:1442-1450`、`:1486-1497`）。若实现者按"绑定"字面加 `if blobIntegrity`，会改动这些 fail-closed 路径。
- **建议修法**：改述为"由 `rec`/`recoveryOwned` 隐含的 Blob 失败路径，保持原无条件 fail-closed 语义，不得新增 `sealed`/`blobIntegrity` 条件守卫，也不得因 A1 资格判断而跳过"。

### F3 — P2 — §4.2 `recoveryOwned` 段（行 218）

- **问题**：列出"`:1009`、`:1040`、`:1079`、`:1486` 对它的使用不得改写"，遗漏第 5 处使用点 `stream.go:1391`（`if part == nil && !recoveryOwned`），与"快照语义全部保持"的强表述不一致；若该处被误改为运行态谓词，legacy partial 收尾会变化。
- **建议修法**：改为"定义 `:966`；使用点 `:1009`、`:1040`、`:1079`、`:1391`、`:1486` 逐处不得改写"，并在 §11.6/§12 G3-A 增加对 `:1391` 的回归断言。

### F4 — P2 — §3.1 第 9 条（行 146）/ D-1（行 532）vs §10.5 第一批（行 602-607）

- **问题**：前者称 P1 前置修复为"三个基线前置缺陷"，后者第一批实际列出 4 项无条件项（第 4 项 `slow()` 拆分为结构重构）。计数不一致，易让 G3/G4 漏审 `slowMeasured()`/`switchAllowed()` 的具名测试。
- **建议修法**：统一表述为"三项缺陷修复 + 一项结构拆分，共 4 项均无条件生效"，或把 `slow()` 拆分移出"缺陷"清单但保留在 §10.5 第一批。

### F5 — P2 — §5.5 第 9 条（行 323）

- **问题**："是否保留该默认值由 G1 冻结结论执行"与文首"G1 冻结即本文件"时态冲突；既然本稿已是冻结稿，该裁定应已落定。
- **建议修法**：改为"本冻结稿裁定 `crossSource` 不置位；G3/G5 若证明必须置位，按 §0.2 另起 R0.3，不覆盖本文件"。

### F6 — P2 — §2.4 第 3 条（行 116）/ §19 第 10 条（行 1066）

- **问题**：把 `probeTarget` "先 `settle(true)` 后 `reportSource(false)`"双记账窗口写成确定事实；G0 `probe-settlement-matrix.md` §2.1/§6 的结论是代码层面存在窗口，但"是否稳定复现依赖 `t.c.ProbeTok` 的具体值，标 `NOT_VERIFIED`"。任务书丢失了证据边界限定。
- **建议修法**：两处均加"代码层面存在该窗口；生产是否稳定复现 `NOT_VERIFIED`（G0 `probe-settlement-matrix.md` §2.1）"。

### F7 — P2 — §11.2 / §11.7（行 685-705、788-797）

- **问题**：D-9/§4.3/§10.6.11 把"目标必须 Preferred"作为信任边界冻结条件，但 §11 无对应具名测试；§11.7 源池矩阵也未列 Preferred 行。G0 `digest-range-matrix.md` §4.2 已核实现状，属可测契约。
- **建议修法**：补 `TestHandoverRequiresPreferredTarget`，并在 §11.7 增加"非 Preferred 候选一律排除"行。

### F8 — P2 — §10.7 末句（行 648）

- **问题**："补 `scripts/g4_named_tests.sh` 不能直接复用（硬编码 `<workdir>`）"语句不完整，与 §13.1 同义表述不一致。
- **建议修法**：改为"因 `scripts/g4_named_tests.sh` 硬编码 `<workdir>`，不能直接复用；G4 另写命令并归档"。

---

## 三、冻结判定

- 锚点真实性：**通过**（无编造行号）。
- 安全不变量、3.5 MiB 算术、背压/放弃条件、`lead`、`recoveryOwned` 快照与 `recoveryHealthy`、`crossSource` 默认、退出屏障、预算耦合：**自洽**。
- G0 六门禁与 D-2..D-10、P0–P4 契约、四类结算、`KeepProbe`/租约、§20 外部边界：**基本忠实于证据**。
- 阻断项：F1（P1）——G0 硬门禁回退条款被覆盖而未声明、§18.1 把证据层未闭合项写成已闭合。**F1 未修不得冻结**；F2–F8 建议同批修订。

审核人 A（只读），未修改仓库；报告仅写入 `/opt/data/cache/scratch/ml-3.5.36/g1/review-taskbook-a.md`。
