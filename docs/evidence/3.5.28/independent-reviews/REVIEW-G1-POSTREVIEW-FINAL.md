# REVIEW-G1-POSTREVIEW-FINAL — Mirror Lens 3.5.28 G1 事后补证独立终审

- 报告版本：FINAL-1（2026-12-09 20:25 CST）
- 审查者身份：独立 Reviewer，未参与本项目任何代码修复、测试编写、证据整理或文档修订；本报告全部判定以本人亲手命令、代码阅读与原始日志为准，不采信实施方自报结论。
- 被测工作树：`/opt/data/cache/scratch/ml3528-delivery-candidate-r2`
- 预期最终代码 SHA：`22c22050be17b6ac9b8fcdb5080cc039d7592e93`
- 审查锚定 HEAD：`e264f0ae3ffb5dd040112f1519d4b69f698351b0`
- 输出目录：`/opt/data/cache/scratch/ml3528-g1-postreview-20261209/`
- 约束遵守：未修改被测仓库任何 tracked 文件；未 push/tag/release；未接触生产；未使用 `pkill -f`；变异测试只在 scratch 副本 `mut/` 执行。

---

## 0. 最终裁定（先给结论）

**G1_POSTREVIEW = `CHANGES_REQUIRED`。**

拆分说明，避免含糊：

| 事项 | 裁定 | 依据 |
|---|---|---|
| G1 设计集合 P0/P1（提交 `e264f0a` 快照） | **0 项未关闭** | 第 6 节；A P0-1 已按 §26.3 七字段补证，A P1-1/P1-2、B P1、C P1-1…P1-5 均已消解或由独立证据关闭 |
| G1 设计子门禁是否 BLOCKED | **否（P0/P1 已清零）** | §8.4 只在 P0/P1 未关闭时 BLOCKED |
| 最终快照是否可签发 G1_POSTREVIEW_ACCEPTED | **否** | `DRIFT-01`：复核期间工作树出现 4 项非 docs 未提交变更（20:17–20:41），候选未冻结；设计集合本身已清零，见第 6 节 |
| §26.6 入场条件②（G1 事后补证及偏差补证独立完成） | **当前未满足** | 本报告为 CHANGES_REQUIRED；待冻结快照后重签 |
| §26.6 入场条件④（对应全范围 G3 独立 PASS） | **当前未满足** | `G3-SCOPE-01`：独立 G3 仅 9/36 包 + 4 包 race；`BIND-01`：未重绑 |
| G3 现有 PASS 报告 | **仅窄范围独立复核可保留；不能作为条件④的全范围 G3** | 独立出具，但只跑 9/36 包 + 4 包 race，且绑定 HEAD `06336f2`，未登记 `e264f0a` 等价 |
| G4 现有 PASS 报告 | **不可接受为正式 G4** | 见第 9 节：pre-gate、非独立全仓、无独立 G0 对照 |
| `RELEASE_READY` | **仍为 false** | 无发布授权；本报告不构成发布、合并或 Tag 授权 |

> 关键区分：**设计内容已补齐，不等于候选快照已冻结、也不等于正式 G4 已通过。** 本报告不把任何既有 `G3_PASS`/`G4_PASS`/DEC/文档合并当作自己的判定。

---

## 1. 身份、环境与时间线

### 1.1 工具链

```
GOROOT=/opt/data/cache/scratch/ml3528-followup-20261209/toolchain/go
GOTOOLCHAIN=local
GOPATH=/opt/data/cache/scratch/g0-gopath
GOCACHE=/opt/data/cache/scratch/g0-gocache
TMPDIR=/tmp
go version go1.27.3 linux/amd64
CGO_ENABLED=0（build/vet/test）；CGO_ENABLED=1（race）
```

### 1.2 HEAD 与工作树时间线

| 时点 | HEAD | 工作树 | 非 docs 差异 `22c2205..HEAD` |
|---|---|---|---|
| 19:50 入场 | `6ac835b2df53da1a6c56e70cc47592af460e419d` | **脏**：5 个 tracked docs 修改 | 0 |
| 19:53 门禁开始 | `e264f0ae3ffb5dd040112f1519d4b69f698351b0`（他方提交） | 干净 | 0 |
| 20:00 门禁结束 | `e264f0a` | 干净 | 0 |
| 20:17–20:41 复核末段 | `e264f0a`（未前移） | **脏**：`internal/api/web/app.css`、`internal/api/web/index.html`、`internal/api/f5_endpoint_test.go` 修改；`internal/api/endpoint_ui_edit_batch_test.go` 未跟踪 | 0 |

- 入场时工作树不干净（5 个 docs 修改），违反“进入前工作树必须干净”的复核前置；该批 docs 修改随后由他方提交为 `e264f0a`，本 Reviewer 未参与、未修改。
- 门禁日志 01–09 均在 **干净 `e264f0a` 树**上产生，可绑定 `e264f0a`；但不能绑定 20:17 之后带未提交变更的当前工作树。
- 20:17 之后出现的是**非 docs 代码/测试/UI 变更**，未被任何提交固定。详见第 8 节 `DRIFT-01`。

### 1.3 原始三线报告完整性

实测 SHA-256（`logs/11-hashes.log`）：

| 文件 | SHA-256 | 与 `CROSS-REVIEW-G1.md` 记录 |
|---|---|---|
| `REVIEW-G1-A.md` | `0a0a5cc62822bb97dcb9ba34cc4de45c8231ceb779130b4339f735ae84fc4c38` | 一致 |
| `REVIEW-G1-B.md` | `f96785a3712a19098fa29e842ef650e55d5eff9f003744aa98548e9d7913e76c` | 一致 |
| `REVIEW-G1-C.md` | `e459a405aaf34e7f047d1c1b3cd381f70418808ead282b867111569e990eb0af` | 一致 |
| `CROSS-REVIEW-G1.md` | `c599d5a76927de50871af5faa9a85d968c7e2556980bf9814013c93eee111cd6` | 自记录一致 |
| `COMPLETION-RECORD.md` | `344581db88bf1e8617a801aadb5b742d6df79f47b4ea426df90be4e89d3653d4` | 内容记载 CROSS 哈希一致 |

结论：原件字节未改；旧报告可作缺陷来源，不作关闭证据。

---

## 2. 独立门禁重跑（干净 `e264f0a` 树）

| # | 命令 | 起–止 | rc | 结果 | 日志 |
|---|---|---|---|---|---|
| 01 | `gofmt -l .` | 19:53:31 | 0 | 输出空 | `logs/01-gofmt.log` |
| 02 | `git diff --check` | 19:53:31 | 0 | 输出空 | `logs/02-diffcheck.log` |
| 03 | `CGO_ENABLED=0 go build ./...` | 19:53:31–32 | 0 | 通过 | `logs/03-build.log` |
| 04 | `CGO_ENABLED=0 go vet ./...` | 19:53:32 | 0 | 通过 | `logs/04-vet.log` |
| 05 | `CGO_ENABLED=0 go test ./... -count=1 -timeout=90m` | 19:53:44–19:55:42 | 0 | **36 ok / 0 FAIL** | `logs/05-test-full.log` |
| 06 | `CGO_ENABLED=1 go test -race ./... -count=1 -timeout=120m` | 19:56:03–20:00:37 | 0 | **36 ok / 0 FAIL** | `logs/06-race-full.log` |
| 07 | 具名 store 8 项 | 20:01:41 | 0 | 8 PASS / 0 FAIL（含子测试） | `logs/07-named-store.log` |
| 08 | 具名 api 7 项 | 20:01:41–43 | 0 | 7 PASS / 0 FAIL | `logs/08-named-api.log` |
| 09 | 具名 gateway 5 项 | 20:01:43 | 0 | 5 PASS / 0 FAIL | `logs/09-named-gateway.log` |

- `05/06` 的 36 个 `ok` 包包含全仓所有可测试包；`FAIL` 计数 0。
- `07/08/09` 是六条代码修复对应的具名集补充，共 20 个顶层测试全部 PASS。
- 原始日志 SHA-256 见第 12 节；`00-meta.txt` 记录 argv、起止、rc、字节数与哈希。

**限制**：`01–09` 对应“干净 `e264f0a` + 代码树等价 `22c2205`”。它们**不能**证明 20:21 之后带 3 个修改文件和 1 个新测试文件的当前工作树。

---

## 3. 六条代码类修复逐条复核

| # | 修复 | 实现落点 | 具名测试 | 反向变异 | 判定 |
|---|---|---|---|---|---|
| 1 | AddSource `BEGIN IMMEDIATE` + admission | `internal/store/store.go:540`（beginImmediate）、`:592/:616`（CheckEndpointAdmission） | `TestAddSourceUsesBeginImmediate`、`TestAddSourceRejectsFakeIPLiteral`、`TestG4AddSourceHostRollsBackAllWrites` | M1 删除 admission 调用 → **CAUGHT**（`add_source_endpoints_test.go:48`） | 实现与测试成立；事务模式本身由代码阅读 + 全仓 race 佐证 |
| 2 | Endpoint 批量契约与 Realm 初始化 | `internal/store/endpoint_batch.go`（显式 `Enabled/Preferred`；`initializeEndpointRealms:379`；`defaultRealmSeed:475`） | `TestEP_BATCH_ExplicitStateSinglePreferred`、`TestEP_BATCH_StateChangeBumpsGenOnce`、`TestEP_BATCH_MissingCapsSucceedsWithSkippedStatus` | M6 把 `skipped_no_caps` 改为 `completed` → **CAUGHT**（`ep_batch_contract_test.go:201`） | 成立 |
| 3 | preferred/enabled 幂等，不无谓 bump gen | `internal/store/endpoints.go:508`（SetEndpointPreferred）、`:565`（SetEndpointEnabled） | `TestEP_GEN_PreferredIdempotent`、`TestEP_GEN_EnabledIdempotent` | M2 删除 preferred 幂等短路 → **CAUGHT**（`ep_gen_test.go:25`：gen 1→2） | 成立 |
| 4 | 官方跨 Origin CDN allowlist，空表 fail-closed | `internal/gateway/redirect_classify.go`（`MatchOfficialCDN`） | `TestOfficialCrossOriginRedirectRequiresAllowlist`、`TestOfficialAllowlistedCDNChainContinuesWithoutPolicy`、`TestRedirectCDN302FixtureFailsClosed`、`TestOpenUpstreamCDN302` | M3 使 allowlist 错误分支失效 → **CAUGHT** | 成立 |
| 5 | Realm 归属与退役 Endpoint 校验 | `internal/store/endpoint_realm.go:226–253`（node 归属 + `#retired-` 守卫） | `TestREALM_P1_01_NoFallbackFromPreferred`、`TestREALM_P1_02_NoFanoutToRetired`、`TestREALM_P1_03_*`、`TestREALM_P1_04_*` | M4c 禁用 `#retired-` 守卫 → **CAUGHT**（`TestREALM_P1_02_NoFanoutToRetired` FAIL） | 成立；但 P0 名称测试判别力不足（见 §10 TEST-01） |
| 6 | G0-REALM-P1-08 Endpoint 级 CRUD/稳定错误码 | `internal/api/endpoints.go:407–440`（`realmPolicyErrStatus/Code`）、`internal/api/policy.go:39–42/:49–52/:89`（summary/legacy 直接 500） | 5 个 `TestG0_REALM_P1_08_*`（`realm_p108_codes_test.go:16/62/95/108/122`） | M5 系列：endpoints 映射 500→409 被 `StableRealmErrorCodes` **CAUGHT**；policy summary 分支 500→409 被 `SummaryPreferredConflictIs500` **CAUGHT**；legacy 分支被 `LegacySingleRouteConflictIs500` **CAUGHT** | 成立，无覆盖缺口 |

### 3.1 M5 的判别力说明（如实登记）

- 只变异 `internal/api/endpoints.go` 的 preferred→500 映射时，`SummaryPreferredConflictIs500` 仍 PASS：该路由实际走 `internal/api/policy.go` 的直接 500 分支，不经过该映射函数。这**不是**产品缺陷，也**不是**测试缺口：同一变异被 `TestG0_REALM_P1_08_StableRealmErrorCodes` 捕获。
- 变异 summary 实际分支（`policy.go:49–52` 的 `it.Reason` 500→409）后，`SummaryPreferredConflictIs500` FAIL，证明具名测试对实际路由有判别力。
- 变异 legacy 分支（`policy.go:39–42`）后，`LegacySingleRouteConflictIs500` FAIL。

### 3.2 M4 的判别力说明（如实登记）

- 初次 M4 删除守卫导致 `"strings"` 未使用、编译失败；该日志 `mut-M4-realm-retired.log` **不作为“捕获”证据**。
- 改用可编译变异 `if false && strings.Contains(...)` 后：
  - `TestREALM_P0_RetiredEndpointRejected` **PASS（未捕获）**：该测试在到达守卫前已因其它校验拒绝；
  - `TestREALM_P1_02_NoFanoutToRetired` **FAIL（捕获）**：真正覆盖 `#retired-` 守卫的具名测试是 P1_02。
- 结论：守卫实现有效；证据引用应改指 P1_02，P0 测试名称与判别对象不一致（P2，见 §10 TEST-01）。

---

## 4. A/B/C 三线全部意见逐项三态判定（含差距分析 17 条）

三态定义：**confirmed** = 原意见对当时事实成立且当前仍可指认；**superseded** = 原意见成立但已被后续修订/裁决/新证据取代；**unverified** = 无法用现有证据独立确认。修复者标注“已修订待独立验收”不构成关闭。

| # | 来源/ID | 严重度 | 原意见（摘要） | 三态 | 独立依据（当前树） | 处置 |
|---|---|---|---|---|---|---|
| 1 | A P0-1 (`REVIEW-G1-A.md:41`) | P0 | G1 未通过即进入 G2，执行顺序偏差 | **confirmed**（事实）/ 治理 **superseded**（追认） | `15b6dd6`、`66331a1` 在 G1 基线 `d92f391` 之前提交；12 个含非 docs 变更的整改提交始于 `054c61f`；§26.1/:3146 追认，§26.3 要求补证 | 偏差补证 CLOSED（§5 七字段表）；历史 `NOT_COMPLIANT` 保留 |
| 2 | A P1-1 (`:48`) | P1 | `G2-BASELINE-LOCK.md:31` 自引基线 `8315dd57` 不含该文件 | **superseded** | 现文件 `:31` 为 `d92f391...`，并注明 `8315dd57` 为报告修正提交；`5d20d03` 为含该文件提交 | 已修正 |
| 3 | A P1-2 (`:54`) | P1 | §8.4 与 §25.2 两套 G1 PASS 口径 | **superseded** | §26.2 明确两集合分列；§25 降为 R0.28 历史快照（:3162） | 已消解 |
| 4 | A P2-1 (`:60`) | P2 | P1/P2 映射未按 ID 逐项落地 | **superseded** | `G2-FINDINGS-MATRIX.md` 81 条数据行、`81-FINAL-LEDGER.csv` 81 行，覆盖 G0 全 ID；头部历史计数仍有残留（P2） | 主体已由 81 行台账承担 |
| 5 | A P2-2 (`:65`) | P2 | FakeIP Resolver/Dial 的 G2 范围口径不一 | **superseded** | §26.4 与 `OWNER-ADJUDICATION-R29.md` 裁决 A 链、排除生产实现；守卫保留（`safehttp`、`CheckEndpointAdmission`） | 所有者范围裁决 |
| 6 | A P2-3 (`:70`) | P2 | DEC 登记对所有者裁决句引用不完整（仅指针） | **confirmed** | `DECISION-REGISTER.md` 15 行均 `APPROVED`，但引用仍为指针式，未逐字复述 | P2 非阻断；建议补逐字引用 |
| 7 | B P1 (`REVIEW-G1-B.md:48`) | P1 | R0.28 阶段二提交说明未登记清单最终 SHA-256 | **superseded** | `G2-IDENTITY-COMMIT-ERRATA.md` 补记 `49afaa27...`；清单 `R28_IDENTITY_MANIFEST_FINAL_SHA256_RECORDED_IN_COMMIT=false`；历史未改写 | 补记 + false 登记成立 |
| 8 | B P2-1 (`:85`) | P2 | `UI_WAIVER_REQUIRED_LINES` 跨记录表述不一致 | **confirmed** | `UI-MERGE-RECORD.md` 相关行未改（原报告已定位） | P2 非阻断；文档措辞待统一 |
| 9 | B P2-2 (`:91`) | P2 | “Realm 按 Endpoint ID 保留”易误读为全部删除 | **confirmed** | 同上，措辞未改 | P2 非阻断；建议加限定语 |
| 10 | C P1-1 (`REVIEW-G1-C.md:39`) | P1 | P1/P2 未逐项列入台账（举例 REALM-P1-03/04/07/08、GW-03、TP-03、OB-02 等） | **superseded** | 81 行矩阵 + 81 行台账逐 ID 存在；`G0-REALM-P1-08` 行补 5 个具名测试；7 行 `COVERED_BY_P0_POTENTIAL` 已改 `CLOSED` | 已修正 |
| 11 | C P1-2 (`:51`) | P1 | AddSource 事务/准入缺口 | **superseded** | §3 第 1 项；M1 捕获；race 全仓通过 | 已修复 |
| 12 | C P1-3 (`:58`) | P1 | EndpointUpdate 字段/Realm 初始化缺口 | **superseded** | §3 第 2 项；M6 捕获；`initializeEndpointRealms` 零 caps 返回 `skipped_no_caps` | 已修复 |
| 13 | C P1-4 (`:65`) | P1 | EP-007 幂等代际缺口 | **superseded** | §3 第 3 项；M2 捕获；`endpoints.go:508/565` 幂等短路 | 已修复 |
| 14 | C P1-5 (`:77`) | P1 | CDN allowlist 假闭合 | **superseded** | §3 第 4 项；M3 捕获；4 个 OB-02 测试存在且被 `-list` 命中 | 已修复 |
| 15 | C P2-1 (`:83`) | P2 | Token Guard/Transport 代际未完全闭合 | **superseded**（范围） | `6e17cb4` 已实现 Guard/Transport 代际；A2/§5.9 由 TOKEN-GEN-RULING 排除；台账 `DEFERRED_BY_OWNER_SCOPE` | 范围外延期，不计 CLOSED |
| 16 | C P2-2 (`:71`) | P2 | Realm GET 退役校验部分存在 | **superseded** | `endpointRealmTarget` 退役守卫 + `TestREALM_P1_02` 捕获 M4c | 已修复 |
| 17 | C §4 (`:85`) | 待验证 | TMPDIR 权限差异、真实 Registry、CI/branch protection | **unverified** | `TMPDIR=/opt/data` 下 `TestMigrateModePreserved` 仍报 700/640；`/tmp` 通过；G5 C 类 `BLOCKED_BY_ENVIRONMENT`；CI 规则未取证 | 不作 PASS；非 G1 设计 P0/P1 |

统计：17 条中 **superseded 12、confirmed 4（A P0-1 另计治理已追认；A P2-3、B P2-1、B P2-2 为 P2）、unverified 1（环境类待验证）**。P0/P1 中无未关闭项；P2 残留均非阻断并已逐项处置。

---

## 5. §26.3 七字段逐项补证表

### 5.1 A P0-1 主表

| 字段 | 内容 |
|---|---|
| 偏差发生提交 | `15b6dd6`（G2 实施授权）、`66331a1`（G2 台账）先于 G1 基线；首批代码 `054c61f`；后续至 `c6f1fc1`，详见 5.2 |
| 原要求 file:line | 任务书 §8.4（`docs/drafts/3.5.28-r29/3.5.28-版本总任务书-R0.29.md` :2140–2160）；§25.2 :3112–3120；§16 :2730 禁止未过 G1 进入 G2 |
| 影响范围 | G2 授权/台账与 12 个含非 docs 变更的提交（store/api/gateway/db-migrate）；最终代码收口 `22c2205`；无 Schema 新增、无生产部署 |
| 追认依据 | §26.1 :3139 所有者裁决原文；状态表 :3146 `ORDER_DEVIATION_RATIFIED`；§26.3 :3166 “已发生事实不改” |
| 纠正措施 | 三线事后复核（A/B/C + 交叉）+ 本轮整改 + 本报告七字段补证 + 独立重跑门禁/具名测试/反向变异 |
| 独立复核者 | 本 Reviewer（未参与实施与文档修订），2026-12-09 |
| 最终状态 | **偏差补证 CLOSED**；历史启动仍 `NOT_COMPLIANT`；技术 G1 另行判定（本报告 §0/§6） |

### 5.2 A P0-1 逐提交清单（`15b6dd6^..d92f391`，按时间正序）

| 提交 | 时间 | 非 docs 文件数 | 角色 |
|---|---|---|---|
| `15b6dd6` | 2026-12-06 14:10 UTC | 0 | G2 实施授权（偏差起点） |
| `66331a1` | 2026-12-06 14:12 UTC | 0 | G2 台账（偏差起点） |
| `054c61f` | 2026-12-06 22:56 +0800 | 5 | EP-P0-01 代码 |
| `3282506` | 2026-12-06 23:03 +0800 | 7 | EP-P0-02 代码 |
| `aa9a0fd` | 2026-12-06 23:25 +0800 | 8 | G0-REALM-P0-01 代码 |
| `28a34b4` | 2026-12-06 23:35 +0800 | 4 | GW-01 代码 |
| `6416d27` | 2026-12-06 23:46 +0800 | 5 | GW-02/R-01/R-02 代码 |
| `ce21441` | 2026-12-07 01:13 +0800 | 17 | P1 批次 1 |
| `e8bfdf1` | 2026-12-07 01:22 +0800 | 10 | P1 批次 2 |
| `0504b4a` | 2026-12-07 01:39 +0800 | 2 | P2 批次 1 |
| `71b594a` | 2026-12-07 01:46 +0800 | 1 | G0-CANCEL-02 |
| `0f2b5cd` | 2026-12-07 01:46 +0800 | 0 | 台账 |
| `367150a` | 2026-12-07 01:49 +0800 | 2 | REALM-P1-01/09 |
| `dfbb4f3` | 2026-12-07 01:51 +0800 | 2 | REALM-P1-02 |
| `a868a73` | 2026-12-07 01:57 +0800 | 0 | 台账 |
| `c6f1fc1` | 2026-12-07 02:00 +0800 | 1 | realm race 测试 |
| `47384a3` | 2026-12-07 02:07 +0800 | 0 | G2 验收状态 |
| `8315dd5` | 2026-12-07 07:20 +0800 | 0 | G2 报告修正 |
| `d92f391` | 2026-12-07 07:21 +0800 | 0 | G2 基线锁定（G1 事后基线） |

- 12 个含非 docs 变更的提交均发生在 G1 独立门禁完成之前，偏差客观成立。
- 后续 `22c2205`（2026-12-09 17:10）为最终代码收口；`22c2205..e264f0a` 非 docs 差异 0。

---

## 6. G1 设计集合 P0/P1 关闭清单（§8.4 + §26.2）

| 设计集合项 | 独立证据 | P0/P1 状态 |
|---|---|---|
| 规格矛盾（§8.4 vs §25.2 双口径） | §26.2 分列两集合；§25 降历史快照；A P1-2 `superseded` | **0 未关闭** |
| 身份链（§1.2 七字段 + R28 六字段 + UI 字段） | 任务书 blob `1272ab8e…` / SHA `e380adca…`；阶段一 `926f190`；清单 blob `36f0c2d9…` / SHA `c23db906…`；阶段二 `d324130`，提交说明含精确键值与 Taskbook-Commit；R28 六字段与 PREVIOUS 同值；UI blob `25709183…` / SHA `ea096190…` 且 `MERGED` | **0 未关闭** |
| DEC 效力 | `DECISION-REGISTER.md` 15 行 `APPROVED`，0 REJECTED/PENDING；`OWNER-ADJUDICATION-R29.md` 裁决 A 链、无冲突 | **0 未关闭** |
| 审查覆盖与证据可审计性 | A/B/C/CROSS/COMPLETION 原件哈希与记录一致；81 行矩阵 + 81 行台账；日志/报告哈希可复算 | **0 未关闭**（P2 文档残留见 §10） |
| 执行顺序处置 | §5 七字段表 + 逐提交清单；追认依据在位；历史不合规保留 | **0 未关闭** |
| 完整设计→产品→测试映射 | 81 行矩阵/台账；`81-FINAL-LEDGER.csv` 11 处具名引用全部存在（0 missing）；`G0-REALM-P1-08` 5 个测试全部 PASS | **0 未关闭** |
| **合计** | — | **P0=0 / P1=0** |

**结论**：在提交 `e264f0a` 的内容层面，G1 设计子门禁**不 BLOCKED**。但“最终快照冻结 + 证据重绑”未完成，故不能签发 G1_POSTREVIEW_ACCEPTED（见 §8/§9）。

---

## 7. R29-01…R29-08 独立核验

| ID | 修订点 | 独立核验 | 结论 |
|---|---|---|---|
| R29-01 | 冻结状态与 R28 `NOT_FROZEN` 时点不一致 | 任务书头部 :9 为 `OWNER_SPEC_FROZEN / G1_POSTREVIEW_PENDING / …`；§26.1 :3143–3150 分列；§25.4 保留 R28 历史值 | **通过**（时点分列成立） |
| R29-02 | A P0-1 顺序偏差 | §26.3 + §5 七字段表 + 19 提交清单 | **通过**（补证材料齐备） |
| R29-03 | §8.4/§25.2 双口径 | §26.2 两集合分列；未以映射替代产品关闭 | **通过** |
| R29-04 | FakeIP 排除但守卫保留 | `safehttp` 特殊用途段含 `198.18.0.0/15`、`fc00::/18`；`CheckEndpointAdmission` 拒绝 FakeIP 字面量；`redirecttrust`/`tokenguard` 有拒绝测试 | **通过** |
| R29-05 | 授权边界/停点 | §26.5–26.6 自动范围与禁止项明确；无代批 DEC、无生产操作 | **通过**（文本层） |
| R29-06 | 旧证据原绑定 | 原件哈希与 CROSS 记录一致；旧报告未改写 | **通过** |
| R29-07 | 父版本身份/R28 漏记 | 5.1 身份链实测全部一致；`R28_IDENTITY_MANIFEST_FINAL_SHA256_RECORDED_IN_COMMIT=false` | **通过** |
| R29-08 | 最终 G4 绑定 | `FINAL_CODE_SHA`/`DOCUMENT_HEAD_SHA`/工具链/日志哈希已在 G4-FULL 登记；但最终 G4 未执行，且 G3/G4 未重绑 `e264f0a` | **部分通过**（登记字段齐，最终绑定未完成） |

---

## 8. 复核期间工作树漂移（`DRIFT-01`，阻断）

### 8.1 事实

- `e264f0a` 提交后，门禁在干净树完成（19:53–20:01）。
- 20:17:06 / 20:17:46 / 20:18:44 先后出现：
  - `internal/api/web/index.html` 修改（+29/−5）；
  - `internal/api/web/app.css` 修改（+11）；
  - `internal/api/endpoint_ui_edit_batch_test.go` 新增（未跟踪，2018 bytes）。
- 20:20 后 `internal/api/f5_endpoint_test.go` 也被修改（+14/−?）。
- 截至 20:41:49 终检：HEAD 仍 `e264f0a`，工作树仍是同样 4 项（3 修改 + 1 未跟踪）；`git diff --stat` = `3 files changed, 44 insertions(+), 11 deletions(-)`，未再变化（`logs/16-final-recheck.log`）。
- 新增测试注释自述：G5-UI 实机验收发现“编辑地址仍走已废弃 `PATCH /api/sources/{id}`”，本变更在修该问题；我独立运行该新测试，PASS（`logs/13-drift-ui-test.log`，仅诊断，不计候选证据）。

### 8.2 影响

1. **最终快照未冻结**：被测对象是“工作树”，当前工作树已不等于任何提交，也不同于门禁时的 `e264f0a`。
2. **门禁证据不能覆盖新改动**：`05/06` 全仓测试与 race 未包含这些未提交代码/测试。
3. **若这些改动进入 3.5.28**：`FINAL_CODE_SHA` 不再是 `22c2205`，G3/G4/台账全部需重验；若进入，则新 UI 行为必须有具名测试与独立复核。
4. **若这些改动不属于 3.5.28**：必须还原/隔离并重新确认干净 `e264f0a`，否则无法证明候选未被污染。
5. 违反 §26.6 “先提交代码再跑正式门禁，禁止脏树日志冒充 HEAD 证据”和“工作树状态/退出码/日志绑定”。

### 8.3 要求

二选一，完成后方可重签：
- **A**：把新改动提交为新的最终代码 SHA，更新 `FINAL_CODE_SHA`，重跑 01–09（及受影响的具名/变异），重新登记；
- **B**：`git restore` 3 个修改文件并移除未跟踪测试（由实施方执行，本 Reviewer 不做写操作），确认 `git status --short` 为空、HEAD 仍 `e264f0a`，再以本报告结论重签。

---

## 9. §26.6 条件②、G3、G4 的明确回答

### 9.1 条件②

**当前不满足。** 条件②要求“G1 事后补证及偏差补证已独立完成”。本报告判定为 `CHANGES_REQUIRED`：设计 P0/P1 内容已清零，但最终快照未冻结（`DRIFT-01`，存在 4 项未提交非 docs 变更）。待候选重新冻结并重签为 `ACCEPTED` 后，条件②才满足；`BIND-01`/`G3-SCOPE-01` 属于条件④（G3/G4），不影响条件②的定义。

### 9.2 G3

- **范围事实（我核过原文）**：`G3-REPORT-FINAL.md` 与 `G3-CLOSURE-PACKET.md:45-54` 的命令是 **9 个包**（store/api/gateway/v2auth/probe/safehttp/redirecttrust/discover/db-migrate）加 **4 包 race**，不是 `./...`。全仓 36 包中其余 27 个包没有独立 G3 覆盖；全仓跑只在实施方的 `G4-FULL-REPORT.md`。`G3-REPORT.md:91` 也自述“未把窄范围复核写成全量 PASS”。
- **技术结论**：其六项 P1、DOC-01/02、78+3 台账结论，作为**窄范围独立复核**可保留；代码 SHA `22c2205` 与我的 01–06 全仓门禁不矛盾。
- **形式问题**：报告绑定 HEAD `06336f2`，而当前 HEAD `e264f0a`；且 `e264f0a` 又改了矩阵/台账/G3 引用。未按 §26.7 登记重绑。
- 明确回答：**不能作为 §26.6 条件④“对应全范围 G3 独立 PASS”的证据**；即便完成 §26.7 重绑，也仍是窄范围。条件④需一份新的、独立、全仓（`./...`，含 test 与 race）G3，在冻结后的最终 SHA 上出具。

### 9.3 G4

- `G4-REPORT-FINAL.md` 是**pre-gate** 产物：出具时 G1 postreview 未完成；§26.6 要求此类运行标注 `PRE_GATE_DIAGNOSTIC / NOT_G4_ACCEPTANCE`，报告未标注却写 `G4_PASS`。
- 范围：独立报告只跑 9 包串行 + 4 包 race + 45 项具名；全仓 `./...` 与全仓 race 在 `G4-FULL-REPORT.md`，执行者为实施方，不是独立 Reviewer；且 G0 对照仅由实施方提供。
- 我本轮独立跑了全仓 test/race/gofmt/vet/build（01–06），可作为**独立全仓补充证据**，但仍在 G1 接受前执行，且未做 G0 基线对照，故不构成正式 G4。
- 明确回答：**G4 现有 PASS 报告不能接受为正式 G4。** 需在 G1 接受后，由未参与实施者按 §10.4 原命令 + G0 对照，在全仓最终 SHA 上重跑并出具正式 G4；旧报告只能登记为诊断证据。

---

## 10. 新发现缺陷与残留（按严重度）

| ID | 级别 | 事实 | 影响 | 建议 |
|---|---|---|---|---|
| `DRIFT-01` | **P1（阻断）** | 复核期间工作树出现 4 项非 docs 变更：`M f5_endpoint_test.go`、`M web/app.css`、`M web/index.html`、`?? endpoint_ui_edit_batch_test.go`；HEAD 未动 | 最终快照未冻结；门禁不能覆盖；`FINAL_CODE_SHA` 可能失效 | 提交或还原/隔离；重跑受影响门禁 |
| `BIND-01` | **P1（阻断条件④）** | G3/G4 报告与台账绑定 `06336f2`/`6ac835b`，未按 §26.7 登记 `e264f0a` 与 `22c2205` 等价、文档 delta | 旧 PASS 不能自动继承为最终快照证据 | G3 补重绑登记；G4 重跑 |
| `G3-SCOPE-01` | **P1（阻断条件④）** | 独立 G3 只跑 9/36 包 + 4 包 race（`G3-CLOSURE-PACKET.md:45-54`）；其余 27 包无独立覆盖 | 不满足“对应全范围 G3 独立 PASS” | 冻结后由独立者跑 `./...` test+race 并出具 |
| `G4-SCOPE-01` | **P1** | 独立 G4 仅 9 包 + 4 包 race；全仓 G4 由实施方执行；无独立 G0 对照 | 不满足 §26.6/§10.4 正式 G4 独立性 | G1 接受后重跑正式 G4 |
| `DOC-01` | P2 | `docs/evidence/3.5.28/endpoint/README.md` 引用 `../g2/realm-crud-audit.md`，实际文件在 `docs/evidence/3.5.28/realm-crud-audit.md` | 新增 §13.1 索引出现悬空相对路径（与 G3 DOC-01 同类，但为导航件） | 改为 `../realm-crud-audit.md` |
| `DOC-02` | P2 | `G2-FINDINGS-MATRIX.md:4` 仍写 `CLOSED=71`、其余 10 项（PARTIAL 1/COVERED 7/OPEN_G2 2），与后文及 81 行终态不一致 | 读者可能误读终态 | 改为终态计数或明确“历史快照” |
| `DOC-03` | P2 | A P2-3、B P2-1、B P2-2 文档措辞未改 | 非阻断文档债 | 后续统一；已在 §4 处置为 confirmed/P2 |
| `TEST-01` | P2 | `TestREALM_P0_RetiredEndpointRejected` 对 `#retired-` 守卫无判别力；真正捕获的是 `TestREALM_P1_02_NoFanoutToRetired` | 证据引用与测试名称不匹配，易造成“假具名” | 台账/报告引用 P1_02；或将 P0 测试改为直达守卫 |
| `TEST-02` | P3 | AddSource 的 `BEGIN IMMEDIATE` 事务模式无专门反向变异；M1 只验证 admission | 事务正确性依赖代码阅读 + race | 可补锁模式/并发测试 |
| `ENV-01` | P2（unverified） | `TMPDIR=/opt/data` 下 `TestMigrateModePreserved` 报 `700 != 640`；`/tmp` 通过 | 所有者口径未裁决，可能影响环境相关结论 | 请所有者裁定 TMPDIR 语义；暂不据此判产品缺陷 |
| `ENV-02` | P2（unverified） | G5 C 类真实 Registry 被 fake-IP DNS（`198.18.0.0/15`）阻断 | 未获真实公网 Registry 结果 | 保留 `BLOCKED_BY_ENVIRONMENT`；换网重验 |

> 未发现明文凭据：`docs/evidence/3.5.28/` 仅见掩码占位；本轮报告/日志不含任何 Token、Authorization、密码或私钥。

---

## 11. 放行条件（按顺序）

1. **冻结候选**（解决 `DRIFT-01`）：提交新改动并更新 `FINAL_CODE_SHA`，或还原/隔离并确认干净 `e264f0a`。
2. 若代码/测试变化：重跑 01–06 全仓门禁 + 受影响的 07–09 具名集；更新日志与哈希；重新核验六条修复。
3. 修复 `DOC-01`、`DOC-02`；对 `DOC-03` 给出“接受为 P2 文档债”的书面处置。
4. 重签本报告为 `G1_POSTREVIEW_ACCEPTED`；届时§26.6 条件②满足。
5. 由未参与实施者，在冻结 SHA 上跑 **全仓** `./...` test 与 `-race`，出具独立全范围 G3（解决 `G3-SCOPE-01`）；旧窄范围 G3 可按 §26.7 登记为重绑定补充证据。届时条件④满足。
6. 在 G1 接受后，由未参与实施者按 §10.4 全仓命令 + G0 对照执行**正式 G4**；不得复用本次 pre-gate 运行作为正式 G4。
7. 完成上述后，才可讨论 G3/G4 接受与 `RELEASE_READY`；本报告不授予任何发布/合并/Tag 权限。

---

## 12. 日志与哈希索引

完整元数据见 `logs/00-meta.txt`。关键日志：

| 日志 | 字节 | rc | SHA-256 |
|---|---|---|---|
| `01-gofmt.log` | 199 | 0 | `5cf1d7ef295ad3b4316a1abf657e95b48dd21cb34793c7107ff72f251b85b806` |
| `02-diffcheck.log` | 100 | 0 | `f5825a67be3e12c3c35eb40594719819bbd0af910ad95886956e236bc16169bd` |
| `03-build.log` | 98 | 0 | `e616518e3d4f4db2f3f63f0f9a02047cc38ffedda949e41bb7a5b6fce7b655e1` |
| `04-vet.log` | 96 | 0 | `4b92c6fd7dcf78d460cc1a2b0a3703e7d7ef2cfbd06466c2b57c6d2435a9e46e` |
| `05-test-full.log` | 2970 | 0 | `088f9b6a3a77d136c3f892ff95e492ac29210c9fc6ba63ff24882cd6b3fc5ffa` |
| `06-race-full.log` | 2982 | 0 | `ea1be8077c8056c1db469b0bf2ad9170d58e42fdc352ec41ed2dc3fa7e83c7c6` |
| `07-named-store.log` | 1693 | 0 | `8587e27583f662d70b2c0480bd39949491a9e1b1b6bfb1a40fd2e7d4e276644a` |
| `08-named-api.log` | 8210 | 0 | `241aa0069162d253ba822a931a602624502472c893499e84a850d12baf1f77c9` |
| `09-named-gateway.log` | 2432 | 0 | `723caef3446181bd67350bb1123026cbc723d97f12bb0a259ef23f791bf95060` |
| `10-identity.log` | 3777 | 0 | `8dc5da1828e86783e6431a276bdb672f2e36d9b0f905b5f7c95f2229f78fcbda` |
| `11-hashes.log` | 1655 | 0 | `5b06bcc675bdcb173c99cb25c1fd3da90b5b27bd4687720ed91a2494fe690352` |
| `12-deviation-commits.log` | 3662 | 0 | `f8b61bf9cd089a5b5cbcd4964cfd4679026b856f28f037526d3d04bdaa01cb80` |
| `13-drift-ui-test.log` | 752 | 0 | `905cd66e2c39d43d7346ad9684e72c1b1dde8e8383986439044348834663decc` |
| `14-final-state.log` | 628 | 0 | `4c03dddc68477190c5534e6ce1467ab61a125fc63f53db4fc967c10e964409ff` |
| `15-supplemental-checks.log` | 1524 | 0 | `3ce836b50e68da015b550d5eba12accc5ad00478802ad2a335ef02fc985abb81` |
| `16-final-recheck.log` | 536 | 0 | `368bc9cec1c82904f7fa53b3a6e27a46c223c60827585a160aae1a35df2f47fc` |
| `17-mut-integrity.log` | 317 | 0 | `d4305a257f549897382c913754b517b7b3da04d4705b94b71283c2642af9383b` |
| `mut-M1-admission.log` | 486 | 1 | `1babfcd4eb04c964df3e789c8fdbb9458b3d95416a9a470897a21ee1c74ceaab` |
| `mut-M2-preferred-idem.log` | 448 | 1 | `8cb6bde9dc3930d4d84ebb4e864afe718760b0199224d8f163e788c300fd5cb7` |
| `mut-M3-cdn-allowlist.log` | 803 | 1 | `736e652cadb8277d20abfa2305ad73f2ba9fa00e03f1b051b600dcc81a5362dc` |
| `mut-M4-realm-retired.log` | 476 | 1 | `6cc85e397f509bb70b483492908a499c67451582cfb9b796919447680f3141c7`（**无效：编译失败**） |
| `mut-M4b-realm-retired.log` | 289 | 0 | `43645d36eb949b730e329be7172540d04028ce49ce1738c9f763b7e904471359`（未捕获） |
| `mut-M4c-realm-retired-p102.log` | 399 | 1 | `e1be6947c0b3e51b711f6f014faaafacc41bc28ea1b45a853f3a58b60ba53d71`（**捕获**） |
| `mut-M5-p108-status.log` | 948 | 0 | `0ceb1ad7c3f5e0762ab6a83c949f974252c68b5122000ab45e77ce8071c6294a`（未捕获，非实际分支） |
| `mut-M5b-p108-status-0.log` | 962 | 0 | `a0361a739ab8d40146e5fabb879c21fc878d4a59f9f706514337b14993540193`（summary 未捕获） |
| `mut-M5b-p108-status-1.log` | 1110 | 1 | `71d43427c537a6b9f8c523175a1ae31acac40c927f70506fbe39a4af5db96f1f`（**legacy 捕获**） |
| `mut-M5c-p108-summary-status.log` | 1121 | 1 | `114cc9c05c05171dd4507b37acaf5ff43f6a502fbf02e5431e92b67518106ca9`（**summary 捕获**） |
| `mut-M5b-endpoints-mapping.log` | 4285 | 1 | `bb120f84e4da44b9ac74692a7f8df86dff1200f9815594f10bdcc63f520f40ff`（**映射捕获**） |
| `mut-M6-batch-skipped.log` | 534 | 1 | `f96194e16ddf7be0d575930eb1cca82542d3d2bf430e8cf4b093f9505b0ee1c` |

---

## 13. 审查边界与限制

- 本次仅对上述提交/工作树做只读复核；未做任何源码、测试、配置、证据原件的修改。
- 变异测试全部在 `/opt/data/cache/scratch/ml3528-g1-postreview-20261209/mut/` 副本进行；结束后 7 个关键文件与 `e264f0a` 树逐字节一致（曾验证 `SAME`），并已复核 `internal/api/endpoints.go`、`internal/store/endpoint_realm.go` 恢复。
- 未启动或停止任何服务；未使用宽泛 `pkill`；未 push/tag/release；未访问生产。
- 未采信实施方“已修复/已通过”自述；每条结论均有命令输出或 `file:line` 代码依据。
- 本轮未裁决 `TMPDIR=/opt/data` 的 700/640 权限语义、真实 Registry 公网验收、CI/branch protection；这些保持 `unverified`，不写成 PASS。
- 本报告不构成 `G1_POSTREVIEW_ACCEPTED`、`G3/G4 ACCEPTED`、`RELEASE_READY=true` 或任何发布授权。

---

**最终一句话**：G1 设计内容在 `e264f0a` 上已达到 P0/P1 清零，但候选在复核末段被并发改动（`DRIFT-01`），且不存在独立全范围 G3（`G3-SCOPE-01`）、证据未重绑（`BIND-01`），因此本轮只能给出 **`CHANGES_REQUIRED`**；冻结快照、补齐独立全仓 G3 并重绑后，方可进入 G1 ACCEPTED 与正式 G4。
