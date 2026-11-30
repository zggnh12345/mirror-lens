# 3.5.27 目标设计（G1-2 初稿，未冻结）

- 性质：G1-2 初稿。汇总 D1~D8 专项设计为统一导航视图；**所有 DEC 保持 OPEN**，未经 G1-3 联合评审、G1-4 反例验证与项目所有者逐项批准，不构成 G2 实施依据。
- 冻结三 SHA：任务书 commit `1f72046f` / blob `317d566b` / 代码基线 `7a3985ca`。
- 方案 A/B 并行保留，本文不预选。所有"若 DEC-xxx 则…"均为条件性表述。

## 1. 设计目标

- 建立 Node（逻辑源）/ Endpoint（网络入口）/ Registry Host / 代次 四层身份模型，取代当前把 `sources.id` 同时当投票键、并发槽、信任归属、健康归属的单一身份。
- 统一迁移为单轨、单库、单事务、原地重建，消除 staging/ATTACH/多事务/可观察中间态。
- 保持一 Node 一票的共识分母不随 Endpoint 数漂移；双层代次（Node gen / Endpoint gen）不可互替；双层健康（Endpoint 健康 + Node 聚合）在 DEC-010 冻结前保持中性。

## 2. 专项索引与当前状态

| 专项 | 文件 | 规则前缀 | 覆盖的 DEC | 状态 |
| --- | --- | --- | --- | --- |
| D1 Node/Endpoint 模型 | `D1-node-endpoint-model.md` | DM | 001/002/003/009 | PROPOSED |
| D2 Schema/单事务迁移 | `D2-database-schema-migration.md` | DB | 001/002/003/008 | PROPOSED |
| D3 生命周期/状态机 | `D3-lifecycle-state-machine.md` | SM | 004/009 | PROPOSED |
| D4 并发/Round/提交权 | `D4-concurrency-round-commit.md` | CC | 004/005 | PROPOSED |
| D5 共识/双层健康聚合 | `D5-consensus-health-aggregation.md` | CO | 005/010 | PROPOSED |
| D6 安全/认证/Realm | `D6-security-auth-realm.md` | SC | 006 | PROPOSED |
| D7 缓存/代理/协议 | `D7-cache-proxy-protocol.md` | CA | 007 | PROPOSED |
| D8 API/Web/观测 | `D8-api-web-observability.md` | API | 006/007 | PROPOSED |

## 3. 身份模型要点（D1/D2）

- `sources.id` 的四种角色必须逐项归属：投票键、并发槽位、信任映射归属、健康历史归属。两方案并列：
  - 方案 A：保留 `sources` 为 Node，新增 `source_endpoints` 子表；投票键可能用 `sources.id`（依赖 DEC-002）。
  - 方案 B：`sources` 转为 Endpoint，新增 `logical_nodes` 父表；投票键用 `node_id`（依赖 DEC-002）。
- 同 Node 两 Endpoint 对同一 Host 的能力/Realm/信任映射是共用一行还是各一行，为第一裁定项（D1 §3.3），两方案均给提案但不预选。
- `sources` 26 列逐字段归类为 Node 级 / Endpoint 级 / 投影（D1 §3.4）。
- `base_url UNIQUE` 与多 Endpoint 冲突，须替代；不同 Node 能否共享同一 Origin 为待裁定项（D1 §3.5）。

## 4. 迁移不变量（D2，归一化后正式规范）

- 单轨、单库、单事务、原地重建（DB-013，任务书 §9.3.1）。禁止 staging/ATTACH/分阶段/多事务回填/兼容期/可观察中间态。
- R-09 精确等式：`seq_new = max(seq_old, max(id)_new)`（DB-016）。`max(id)_new`：非空表取迁移后最大值、空表取 0；`seq_old`：有 sqlite_sequence 记录取 seq、无记录取 0；禁止 SQL NULL 参与；覆盖全部 AUTOINCREMENT 表含空表。G0 历史证据的旧 `>=` 保留原样，不追溯改写。
- 14 张 `source_id` 表逐表给迁移动作；9 张 CASCADE 表先改挂后删旧行；5 张无 FK 表保留原始主体只增不改。

## 5. 生命周期/并发/共识要点（D3/D4/D5）

- 双层代次独立；票据含 `(node_id, endpoint_id, node_gen, endpoint_gen, round_id)`，旧代次票据失效。
- `CommitCount(Round,Node)<=1` 一次性提交位；分母取 `roundBegin` 冻结的按 Node 去重集合；一 Node 一票。
- 双层健康：Endpoint 健康与 Node 聚合分离；默认禁止 Node 聚合反向写回 Endpoint；A 失败 B 成功不得简单判 Node 失败。DEC-010 冻结前保持中性三分支。

## 6. 安全/缓存/API 要点（D6/D7/D8）

- 四项安全判定互不推导：凭据合并≠权限合并；逐 Host 独立审查、冲突拒绝；不因同 Node 共享凭据；外部凭据文件不入 SQLite 事务，不承诺"原子合并事务"。
- 不自动把 HTTPS 降级为 HTTP；HTTP 逐 Endpoint 显式授权。
- 跨 Endpoint 缓存键不含 Node/Endpoint ID、切换丢弃 `.part`、合成 digest 有意兼容、X-ML-Source 流式换源可观测。
- API 双身份资源契约 + 旧 ID 兼容 + 管理操作（先冻结产品行为与数据不变量，再定 Web 界面）。

## 7. 反例覆盖（详见各专项 §8 / 附录 A，完整验收矩阵由 G1-4 填充）

删旧行级联、迁移中途 SQL 失败、迁移进程被杀、WAL 迁移、最大 ID 删除后迁移（R-09）、Endpoint A→B 切换不复用凭据/.part、Node 全部 Endpoint 失效、两 Endpoint 同时提交、同一票据重复提交、Node 参与集合中途变化、Endpoint 修改期间旧任务返回。每项均含初始数据/操作顺序/预期结果/不变量/测试方法/验收条件。

## 8. 未闭环项（G1-3 联合评审输入）

1. DEC-005/B-02：`roundRegister` 去重"先到先得" vs "票据加 endpoint 维度"。
2. DEC-005/B-07：`withRound=false` 等价覆盖 Round 屏障的证明。
3. DEC-010/B-05：Node 健康三分支与反向写回的收敛条件。
4. DEC-005/B-01：缺席/失败/超时票分类语义。
5. DEC-002/003：同 Node 多 Endpoint 的信任/能力/Realm 共用行 vs 独立行，及 A/B 下投票键归属。

## 9. 状态声明

本文为 G1-2 初稿，全部 DEC 保持 OPEN。G1-3 联合评审、G1-4 反例验收规格、G1-5 冻结门禁尚未完成。G1 PASS 不构成 G2 授权。
