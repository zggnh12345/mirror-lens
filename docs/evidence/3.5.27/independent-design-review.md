# 3.5.27 独立设计复核报告（§24.6.6，G1-4 补做）

- 产出者：主控 / 汇总者。
- 性质：冻结任务书 §24.6.6 规定的 G1 PASS 必要交付物；计划书 §10.1 因 G0 未生成而将其作为 G1-4 产物补做。
- 复核方法：主控回到冻结代码 SHA `7a3985ca…` 的代码、Schema、调用链和相关测试独立核验，**不依赖三线报告文字汇总**。
- 核验对象：三线审查报告（A/B/C 于冻结阶段产出）+ G0 四份取证 + 冻结代码。
- 独立性限制：三线与主控使用同一基础模型，只能称**流程独立复核**，不宣称模型独立、不同模型交叉验证或独立人员保证。独立性来自流程与三线结论形成过程隔离。
- 冻结三 SHA：任务书 commit `1f72046f` / blob `317d566b` / 代码基线 `7a3985ca`。

## 1. 复核范围逐项检查（原样落实 §24.6.6 五项）

### 检查 1：A/B 是否存在架构预绑定或证据不足的裁定

- 代码侧核验：`canonical.sql:59 UNIQUE(base_url)` 属实（独立读取确认），A-F01 缺口成立；9 张 `ON DELETE CASCADE` 实际计数=9，A-F02 成立；`host.go:201 ChangeEndpoint` 及 L239/L251 的 `DELETE FROM source_realm_policy`/`DELETE FROM checks` 属实，A-F03 成立。
- 报告侧核验：G1-1 architecture-review 经四轮修订，A/B 比较条件化（"若 DEC-002…"）；G1-2 的 D1/D2 两方案并列、D6/D7/D8 双轨条件落地；G1-3 cross-module-contracts §3 三 P0 联合方案对 A/B 分别给出落点、不预选。
- 越权裁定扫描：D6 原把"合并凭据文件联动"列为需所有者确认（属把已冻结硬边界误降为待决），已在 G1-3 纠正为任务书 T109 既定硬边界；未发现把 OPEN 决策写成 APPROVED 的裁定。
- 结论：无架构预绑定；已消除 1 处证据不足的越权降级。

### 检查 2：三线职责边界是否被突破

- 三线分工（任务书 §24.6.1~24.6.4）：A=Schema/存量迁移审计，B=Runner/Round/并发安全，C=身份/安全/API/Web。
- 核验：D1/D2 聚焦 A 域（数据模型/迁移）；D3/D4/D5 聚焦 B 域（并发/共识/健康）；D6/D7/D8 聚焦 C 域（安全/缓存/API）。交叉处（如 D2 的 gen 列对 D3/D4、D6 的授权位对 D2 迁移）均以 §12 显式交叉引用登记，未越界替他线裁定。
- 结论：职责边界未突破；跨线依赖均有引用，无"替他线下结论"。

### 检查 3：是否遗漏关键调用路径、数据关系和竞态场景

- 调用路径代码级核验（独立读取冻结代码）：
  - `tryStartTicket` 在 `internal/runner/coord.go:67`；`commitIfRoundValid` 在 `coord.go:247`；`roundRegister` 在 `round_lifecycle.go:45`；`consensus` 在 `runner.go:610`。G0 B 线报告的锚点全部可在冻结代码定位。
  - `roundRegister` L59 `rd.members[id]=roundMember{...}` 以 sourceID 为键、无 endpoint 维度，同 Node 双 Endpoint 后者覆盖前者——B-01 成立。
  - `commitIfRoundValid` 校验链 L253（gen/attempt）、L272（baseURL/gen 与票据一致）、L276（gen 相等）后直接 L280 `fn()`，无 committed 一次性状态——double-commit 风险成立。
  - `consensus` L623-631 明确分母 `len(items)`、调用方 `epochSnapshot` 预筛改变 items——B-03 分母口径与调用方责任边界成立。
- 数据关系核验：14 张 source_id 表、9 张 CASCADE、5 张无 FK、checks 无 endpoint 维度均见 D2 逐表动作矩阵，与 D1 字段归属、G0 a-p0 对应。
- 竞态场景：计划书 §8 的 11 个反例全部进入 G1-4 验收规格（concurrency-counterexamples.md 覆盖 10 个核心反例 + migration/security/compatibility 矩阵补齐其余）。
- 结论：无遗漏关键路径/数据关系/竞态；函数定义位置经代码核对非仅报告转述。

### 检查 4：三份报告是否存在相互矛盾或共同模型盲区

- G1-3 已发现并裁决 5 处跨文件不一致（XC-01~05）：别名表名二分、D6 越权降级、D1 引用笔误、acceptance 命名、D1 缺失败处理章，均已定向修订。
- 共同模型盲区排查：三线与主控均依赖"sources.id 是单一身份"这一现状事实，已由 D1 §3.2 四角色归属与 G0 A-F01/F02/F03 显式打破；A/B 未预选避免把任一归属当既定。
- DEC-010 健康三分支、DEC-005 注册去重等 OPEN 项在 G1-3 §5 保留为参数化分歧，未出现"三线都默认同一分支"的盲区。
- 结论：报告间矛盾已在 G1-3 消除；未发现共同模型盲区被当既定结论。

### 检查 5：所有冲突项是否有证据支持的处理结论，未解决项是否明确阻断 G1

- 有证据支持的已处理项：XC-01~05（任务书 L1765 / L1490/L2377 / D2 §5 结构 / 计划书五份 / 模板 §8），三 P0 联合方案（G0 a-p0 + 代码锚点），R-09 精确等式（计划书 §5.3 NC-001 CLOSED）。
- 未解决项（OPEN 决策分歧，G1-3 §5 六项）：DEC-005/B-02、B-07、DEC-010/B-05、B-01、DEC-001/002/003、DEC-002 301/410。这些是设计待裁定项，已明确进入 G1-4 参数化验收，**不因未决而阻断 G1-3/G1-4**；但 DEC 未 APPROVED 按计划书 §7/§9 阻断 G1-5。
- 阻断判定：G1-5 进入条件"所有决策 APPROVED"与授权 B"DEC 仅可推进至 REVIEWED、APPROVED 仅项目所有者逐项批准"结构性冲突；该冲突按任务书 §21.6 置 BLOCKED（见 G1-5 门禁记录），不伪造通过。
- 结论：已处理冲突均有证据；未解决项已明确分类——设计分歧参数化（不阻断 G1-4），DEC 未批准阻断 G1-5。

## 2. 复核结论

| 检查项 | 结果 |
| --- | --- |
| 1 A/B 预绑定/证据不足裁定 | PASS（无预绑定；1 处越权降级已纠正） |
| 2 三线职责边界 | PASS（未突破；跨线依赖有引用） |
| 3 遗漏路径/数据/竞态 | PASS（代码级核验无遗漏） |
| 4 报告矛盾/共同盲区 | PASS（5 处不一致已裁决；无盲区） |
| 5 冲突证据/未解决项阻断 | PASS（已处理有证据；未决项分类明确、G1-5 阻断已声明） |

五项全部完成且证据充分。本报告存在、范围完整、关键冲突均有处理结论，满足 §24.6.6 交付要求。**但本报告通过不等于 G1 PASS**：DEC-001~011 全部 OPEN，G1-5 门禁仍阻断。

## 3. 来源与证据

- 冻结代码：`7a3985ca` 的 `internal/store/schema/canonical.sql`、`internal/store/host.go`、`internal/runner/coord.go`、`internal/runner/round_lifecycle.go`、`internal/runner/runner.go`、`cmd/db-migrate/main.go`（主控直接读取核验）。
- 冻结任务书：`317d566b`（§24.6.6、L1489-1493、L1765、L2377、§9.3.1）。
- G0 证据：`docs/evidence/3.5.27/g0/`（G0-REPORT、VERIFY-MATRIX、a-p0/b/c/a-rest）。
- G1 产物：architecture-review、D1~D8、target-design、cross-module-contracts、cross-module-review、acceptance 五份。
