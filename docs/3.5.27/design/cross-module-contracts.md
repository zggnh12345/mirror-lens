# 3.5.27 跨模块统一契约（G1-3，PROPOSED，未冻结）

- 性质：G1-3 跨专项联合审查产出。统一 D1~D8 的共享名词、共享键、共享不变量，消除"同一规则在不同文件口径不同"。**不推进任何 DEC 状态**，全部 DEC 保持 OPEN。
- 冻结三 SHA：任务书 commit `1f72046f` / blob `317d566b` / 代码基线 `7a3985ca`。
- 依据：D1~D8 §12 交叉约束、G1-1 architecture-review、G0 VERIFY-MATRIX、冻结任务书原文。

## 1. 全局命名契约（本轮统一，A/B 通用）

| 契约项 | 统一取值 | 依据 | 修正来源 |
| --- | --- | --- | --- |
| 旧 ID 别名表 | `source_id_aliases(old_id, new_node_id, new_endpoint_id, created_at, reason)` | 任务书 L1765 候选 | D1/D2 原用 `identity_alias`（Agent A 自造名），本轮统一为任务书命名 |
| 身份键 | Node 键 = `node_id`（方案 A 可为 `sources.id`，方案 B 为 `logical_nodes.node_id`）；Endpoint 键 = `endpoint_id` | D1 §3.2；DEC-002 OPEN | 保持条件性，不预选 A/B |
| 共享 Host 映射键 | `(node_id, host)`，`source_realm_policy` / `source_host_caps` / `trusted_source_mappings` 同键 | D1 §3.3；D6 §3.2；DEC-003 OPEN | 保持条件性 |
| 代次 | `node_gen` / `endpoint_gen` / `policy_gen` / `host_gen` 四类独立单调，不可互替 | D3 SM-003、D4 CC-006/007、D2 §5.2 | 一致 |
| 共识分母 | `roundBegin` 冻结的按 Node 去重参与集合；一 Node 一票 | D4 CC-003、D5 CO-001/003 | 一致 |
| 一次性提交权 | `CommitCount(Round,Node)<=1` | D4 CC-004、D5 CO-011 | 一致 |
| R-09 序列不变量 | `seq_new = max(seq_old, max(id)_new)`，覆盖全部 AUTOINCREMENT 表含空表，禁止 NULL 参与 | 计划书 §5.3（NC-001 CLOSED）；D2 DB-016 | 一致；G0 历史 `>=` 不改写 |

## 2. 共享硬不变量（跨模块不得违反）

1. 凭据边界：合并不修改凭据文件，凭据保持 Host 级；Trust/Realm/Caps 冲突拒绝、不取并集；Node 不持有统一凭据。任务书 §1489-1493 / T109(L2377) 已冻结，**不是待批准项**。（D6 原列为"需项目所有者确认"，本轮纠正为既定硬边界。）
2. 不自动把 HTTPS 降级为 HTTP；HTTP 逐 Endpoint 显式授权（任务书 L152；C-F04）。
3. 迁移单轨单库单事务、原地重建；禁止 staging/ATTACH/分阶段/多事务回填/可观察中间态（任务书 §9.3.1；D2 DB-013）。
4. 投影列（`status/status_at/status_reason/probe_at/trusted`）禁止作为权威写入或回填源，由聚合重算（D1 DM-015）。
5. Endpoint 删除/切换不复用旧 Endpoint 的凭据、`.part`、缓存身份（D3 SM-006、D6 SC-002、D7 CA-002）。
6. Node 聚合健康默认禁止反向写回 Endpoint 健康；A 失败 B 成功不得简单判 Node 失败（D5 CO-007/009，DEC-010 OPEN 中性三分支）。
7. 迟到结果（旧 generation/attempt）不得写入（任务书 L1493；D3 SM-010、D4 CC-009）。

## 3. 三个 P0 的联合方案（A-F01/F02/F03 必须统一，不得拆开处理）

### A-F01：`base_url UNIQUE` 与一 Node 多 Endpoint 互斥

- 共识根因：`canonical.sql:59` 的 `UNIQUE(base_url)` 把"网络地址"当身份，`store.AddSource` 的 `INSERT OR IGNORE`+`RowsAffected==0` 与 `ByURL` 反查都依赖该唯一性。
- 联合方案（D1 §3.5 + D2 DB-xxx + D8 API）：
  - 方案 A：保留 `sources` 为 Node，`base_url` 唯一约束移到 `source_endpoints`；同一 Origin 的多 variant Endpoint 各占一行，唯一键改为 `(node_id, variant)`（具体列待 DEC-001）。
  - 方案 B：`sources` 转 Endpoint，`base_url` 仍可在 Endpoint 表唯一；Node 用 `logical_nodes`，`ByURL` 改从 Endpoint 反查 Node。
  - 冲突中止：迁移前若发现同一 `base_url` 多行，不允许自动取并集/丢弃，整笔中止并报错（任务书迁移冲突中止条款）。
- 不变量：一 Node 多 Endpoint 可共存；旧 API `ByURL` 经 `source_id_aliases` 与 Endpoint→Node 映射仍可解析。
- 负责专项：D1（模型）、D2（约束迁移）、D8（API 兼容）；依赖 DEC-001/002。

### A-F02：9 张 CASCADE 表在方案 B 删旧行时的级联误删

- 共识根因：9 张表带 `ON DELETE CASCADE`（canonical.sql），`sourceDeleteSQL`（store.go:1245-1253）显式删 8 张；方案 B 若以"删旧 Source 行保存活 Endpoint"建父表，CASCADE 立即删策略/健康/历史；M1 退役行复用 `status='archived'` 时最终被 Cleanup 清理。
- 联合方案（D1 §3.3/§3.4 + D2 逐表动作 + D3 SM-007）：
  - 禁止"先删旧行再建父表"。必须**先改挂**：9 张表的 `source_id` 改挂到 `node_id`/`endpoint_id`，逐表核对行数，再处理旧行。
  - 5 张无 FK 表（含 `checks`/`trusted_mapping_audit`）保留原始主体，只增不改，原始 `source_id` 存为 `legacy_source_id`。
  - M1 退役行不得复用 `status='archived'` 走 Cleanup 路径；改用显式 tombstone 或别名表。
  - 若存在无法映射的历史行，整笔中止迁移，不猜测归属。
- 不变量：9 张表行数不无故减少；5 张无 FK 表原始主体不丢失；历史原始身份可解析。
- 负责专项：D1（归属）、D2（逐表事务）、D3（删除不变量）；依赖 DEC-002/003。

### A-F03：`ChangeEndpoint` 破坏性身份替换

- 共识根因：`Store.ChangeEndpoint`（host.go:201）把改地址实现为 `UPDATE base_url, probe_at=0, status` + `DELETE source_realm_policy` + `DELETE checks` + 重置 caps，提交后回 `coordinateSource` 做 invalidate/Round guard。
- 联合方案（D1 §3.5/§3.6 + D3 CX-D3-03 + D4 CC-009 + D6 §3.3 + D7 CA-002）：
  - 地址变更建模为"旧 Endpoint 退役（tombstone）+ 新 Endpoint 建立"，不是原地 UPDATE；新 Endpoint 获得新 `endpoint_id` 与新 `endpoint_gen`。
  -  Roles/Realm/Caps/凭据/缓存 不随地址变更自动继承：逐 Host 重新审查，冲突拒绝；不复用旧 Endpoint 的凭据与 `.part`。
  - 提交后触发 Node/Endpoint 代次递增与在途任务失效；迟到旧票据被 `endpoint_gen` 校验拒绝。
  - 旧地址经 `source_id_aliases` + Endpoint→Node 映射仍可解析（API 兼容，301/410 口径属 DEC-002，OPEN）。
- 不变量：改地址不清除应保留的历史/策略；不错误复用旧身份的凭据与缓存；旧任务不污染新状态。
- 负责专项：D1/D3/D4/D6/D7；依赖 DEC-002/009。

## 4. 一致性与依赖闭环检查

- 跨模块规则引用有效性：D1 引 `D2 §5.2`（序列算法实际位置）已修正；此前 `D2 §5.6` 笔误本轮消除。
- 别名表名：`source_id_aliases` 在 D1/D2/D6/D8 统一（任务书 L1765）。
- acceptance 文件命名：计划书五份为 `acceptance-matrix.md`/`compatibility-matrix.md`/`concurrency-counterexamples.md`/`migration-failure-matrix.md`/`security-test-matrix.md`；D1~D8 各自引用的文件均在其中，G1-4 分配编号时按此归一。
- 未闭环分歧（移交 G1-4 验收规格参数化，不自行裁定）：DEC-005/B-02 注册去重、B-07 `withRound=false` 证明、DEC-010 健康三分支、B-01 缺席票语义、DEC-001/002/003 三表归属与投票键。

## 5. 状态声明

本文件为 PROPOSED 层产物；三个 P0 形成统一方案但未获批准；所有 DEC 保持 OPEN。G1-3 联合审查通过不等于 G1-4/G1-5 通过；G1 PASS 不构成 G2 授权。
