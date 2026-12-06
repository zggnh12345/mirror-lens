# 3.5.28 G0 Endpoint 配额审计（endpoint-quota-audit）

| 项 | 值 |
|---|---|
| 代码基线 | `a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8` |
| 取证 HEAD | `d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`（detached worktree，分支来源 `3.5.28`） |
| 工作树 | `/opt/data/cache/scratch/g0-baseline` |
| 活动任务书 | `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`；Git Blob `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`；文件 SHA-256 `c166a5493b60f22ac4d0fcc4835f8aaa92c4189ad8797491a139c49f6950ce04` |
| 身份清单 | `docs/drafts/3.5.28-r26/3.5.28-R0.26-身份清单.txt`；Blob `adf187055bbf8c127c64e2865a1cf26135cb2b26`；SHA-256 `c608807358b1f0ffc392d1987fa7cbb6b203c32ba4a787902980724b1e44d6c4` |
| UI 修订稿 | Blob `e591090f2ded6bdb2c9e51752bfec74a8e1748c0`；SHA-256 `fd5e6accbe39aa3b30a5e5fb1daaf2177d730d3f5cbcd956ea6664a303094878` |
| 审查范围 | `MaxEndpointsPerNode` 的全部计数点、tombstone 判定、地址互换/Replace 与配额交互、MergeNodes 配额、零 Endpoint/零 enabled 与 16 上限的关系 |
| 方法 | 只读 `git rev-parse/status`、逐函数 `read_file`、`search_files`；对照任务书 §3.2/§3.3/§3.4 |
| 限制 | 静态审查；未运行测试/数据库；未构造 16+ 行夹具；行号对应 HEAD |
| 生成日期 | 2026-12-06 |
| 作者 | Hermes G0 subagent |

判定口径：`CONFIRMED` 为代码事实符合契约；`CONTRADICTION` 为违反；`UNVERIFIED` 为静态代码无法证明。

## 1. 契约摘要

- 任务书 `R0.26:521`：最多 16 个**未退役** Endpoint；禁用但未退役仍计入。
- 任务书 `R0.26:520`、`:603`：允许 0 enabled，但必须返回不可路由派生状态，不得回退 `base_url`。
- 任务书 `R0.26:522-524`：未退役集合至多 1 个 `preferred=1`，preferred 必须 enabled；gen 只对实际状态变化递增。
- 任务书 `R0.26:326-341`：`UNIQUE(node_id, origin)` 下必须先退役旧行、再插入新行；地址互换必须全部 tombstone 后再插入。

## 2. 计数点总表

| 计数点 | 代码位置 | SQL/条件 | 是否排除 tombstone | 判定 | 影响 |
|---|---|---|---|---|---|
| 常量 | `endpoints.go:43` | `const MaxEndpointsPerNode = 16` | — | `CONFIRMED` | 无 |
| `AddEndpoint()` 配额 | `endpoints.go:183-189` | `SELECT count(*) FROM source_endpoints WHERE node_id=?` | 否 | `CONTRADICTION` | 退役行占名额（EP-P1-02） |
| `AddEndpoint()` 重复 | `endpoints.go:190-196` | `count(*) WHERE node_id=? AND origin=?` | 否（但 tombstone 已改 origin） | `CONFIRMED`（普通重复）；`CONTRADICTION`（与退役判定耦合） | 无 |
| `AddSource()` 附加配额 | `store.go:611-617` | 同 `count(*)` | 否 | `CONTRADICTION`（口径）；新 Node 实际不触发 | 与统一 helper 不一致 |
| `AddSource()` 初始行 | `store.go:594-597` | 不计数，直接 INSERT | — | `CONFIRMED`（新 Node 0→1） | 无 |
| `MergeNodes()` 配额 | `merge.go:384-403` | `keepCount=count(*)`，每复制一行 `keepCount++` | 否 | `CONTRADICTION` | 保留方有退役行时误拒合并（EP-P1-02） |
| `ReplaceEndpoint()` 配额 | `host.go:205-298` | 无任何 16 上限检查 | — | `CONTRADICTION` | 可绕过配额（见 §3.2） |
| `RetireEndpoint()` | `endpoints.go:228-249` | 不计数 | — | `CONFIRMED`（减少 active） | 无 |
| `SetEndpointEnabled()` | `endpoints.go:413-429` | 不计数 | — | `CONFIRMED`（0/1 切换不改变行数） | 无 |
| 批量入口 | 不存在 | 无 | — | `CONTRADICTION` | 无正式配额校验（EP-P1-08） |
| 集中 active 计数 helper | 全仓检索 `activeEndpointCount` | 无命中 | — | `UNVERIFIED` | 无统一口径可复用 |

## 3. 逐项核验

### 3.1 退役行是否参与配额

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| tombstone 表示 | `endpoints.go:236-237`；`host.go:273-275` | `origin=origin||'#retired-'||gen`，`enabled=0,preferred=0,gen+1`；无独立列 | `CONFIRMED` | 退役行物理保留 |
| 是否有 `is_retired` 列 | `canonical.sql:66-82` | 表列无 `retired`/`tombstone` 字段 | `CONFIRMED` | 只能靠 origin 后缀或 `enabled` + 历史判断 |
| 是否有统一识别谓词 | 全仓 `#retired-` 检索 | 仅 6 处，均为写入/测试/注释；无 `WHERE origin NOT LIKE '%#retired-%'` 或 helper | `CONTRADICTION` | 任何计数都无法可靠排除退役行（EP-P2-02） |
| AddEndpoint 计数 | `endpoints.go:184` | `count(*)` 全部行 | `CONTRADICTION` | 退役行参与 16 上限（EP-P1-02） |
| AddEndpoint 首个 preferred 判定 | `endpoints.go:201` | `bint(n == 0)`；`n` 为全部历史行 | `CONTRADICTION` | 仅剩退役行时，新建首个 active 行 preferred=0，集合无首选（EP-P1-02） |
| Merge 计数 | `merge.go:386`、`:401` | 初始 `count(*)` 全部行；循环内用 `keepCount` 递增 | `CONTRADICTION` | 退役行参与上限（EP-P1-02） |
| 禁用未退役行 | `endpoints.go:184` | 同样被 `count(*)` 计入 | `CONFIRMED`（符合 `R0.26:521`） | 无 |
| 历史上限是否会被永久占满 | `endpoints.go:236-237` | 退役行永不删除 | `CONTRADICTION` | 16 次地址变更后 AddEndpoint 永久 `ErrEndpointQuota`，即使只有 1 个 active（EP-P1-02） |

### 3.2 配额绕过路径

| 路径 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| `ReplaceEndpoint()` 无配额检查 | `host.go:205-298` | 只读源、插新、退役 `enabled=1` 旧行；不检查 `count(*)` | `CONTRADICTION` | 可产生第 17 个未退役行（EP-P1-02） |
| 触发条件 | `host.go:233` | 只退役 `enabled=1`；`enabled=0` 未退役行保留 | `CONTRADICTION` | 若 Node 有 16 个 disabled 未退役行、0 个 enabled，旧 PATCH 插入新行后为 17 个未退役 |
| 旧 PATCH 调用链 | `api.go:980-991`；`manage.go:95` | 生产可达 | `CONTRADICTION` | 该绕过不是纯理论路径（EP-P0-02） |
| `Store.ChangeEndpoint()` | `host.go:305-365` | 不插入 Endpoint，只写 `base_url` | `CONFIRMED`（不改变行数）；生产不可达 | 无配额影响 |
| 迁移回填 | `migrate_inplace.go:836-839` | 每个源最多回填 1 行（历史 base_url） | `UNVERIFIED` | 未见批量多行回填；若未来扩展需补配额 |
| Merge 上限 | `merge.go:401-403` | 每次插入前检查 `keepCount >= 16` | `CONFIRMED`（有检查）；`CONTRADICTION`（口径含退役） | 正向上限有效，负向误拒 |
| AddSource 附加上限 | `store.go:615-617` | 每个附加地址检查 16；API 最多 2 个 | `CONFIRMED`（新 Node 不可能达到） | 无实际风险 |

### 3.3 地址互换与 UNIQUE 冲突

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 约束 | `canonical.sql:81` | `UNIQUE(node_id, origin)` | `CONFIRMED` | 不能同时存在两个相同 Origin |
| 单条 POST 交换 | `endpoints.go:190-201` | 第二条 INSERT 命中第一条的 Origin → `ErrEndpointDuplicate` | `CONTRADICTION` | 无批量事务无法完成原子交换（EP-P1-08） |
| 旧 PATCH 交换 | `host.go:255-277` | 先 INSERT 新 Origin，后退役旧行；新 Origin 仍被旧行占用 | `CONTRADICTION` | 直接 UNIQUE 冲突，整笔回滚（EP-P1-03） |
| 先退役后插入要求 | 任务书 `R0.26:328-341` | 两行地址交换必须两条旧行先全部 tombstone，再插入两条新行 | `CONTRADICTION` | 当前实现无“计划+先退役”阶段 |
| 退役改 Origin 规避约束 | `endpoints.go:236-237` | tombstone 后缀改变 Origin，释放原 Origin | `CONFIRMED`（机制） | 只有先退役才能插入同 Origin |
| 批量空数组退役全部 | 无入口 | 任务书 `R0.26:532` 要求 `confirm_retire_all=true` | `CONTRADICTION` | 无批量确认语义（EP-P1-08） |

### 3.4 ReplaceEndpoint 主键冲突与配额

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| Realm 表主键 | `canonical.sql:96` | `PRIMARY KEY(endpoint_id, host)` | `CONFIRMED` | 同一新 ID + 同一 Host 只能一行 |
| 多旧行复制 | `host.go:266-272` | 对每个旧 ID 执行 `INSERT ... SELECT ... WHERE endpoint_id=?` 到同一 `newID` | `CONTRADICTION` | 第二个旧行同 Host 即主键冲突（EP-P1-04） |
| 冲突处理 | `host.go:266-272` | 无 `ON CONFLICT`、无按 Host 去重、无 preselected 单一来源 | `CONTRADICTION` | 整笔事务回滚（EP-P1-04） |
| 触发条件 | `host.go:233` | 多 Endpoint Node 中至少 2 个旧行拥有同一 Registry Host 策略 | `CONFIRMED`（代码可推导） | 常见 Docker/GHCR 多 Endpoint 场景易触发 |
| 新行配额 | `host.go:255-258` | 不检查 16 | `CONTRADICTION` | 见 §3.2（EP-P1-02） |
| 新行 ID | `host.go:255-262` | `AUTOINCREMENT`，不复用旧 ID | `CONFIRMED` | 无 |
| 旧行退役范围 | `host.go:233` | 只 `enabled=1`；disabled 未退役行保留 | `CONTRADICTION` | 集合压缩不彻底，且可绕过配额 |

### 3.5 零 Endpoint / 零 enabled 与配额

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 零 Endpoint 是否合法 | `store.go:584-591` | 非法 BaseURL + `CreateInitialEndpoint=false` 允许建源 | `CONFIRMED`（EP-009 待批准） | 不占配额 |
| 零 Endpoint 首个创建 | `endpoints.go:164-225` | 无 Endpoint 时 `n=0`，新行 preferred=1；配额 0<16 | `CONFIRMED`（创建） | 但 `base_url` 不更新（EP-P1-06） |
| 零 Endpoint 首建 Realm | `endpoints.go:209-219` | 无旧行可复制时 Realm 0 行，不调用 `policySeedForSource()` | `CONTRADICTION` | 首个 Endpoint 无可路由策略（EP-P1-09） |
| 零 enabled 是否合法 | `endpoints.go:228-249`、`:413-429` | 不阻止退到 0 enabled | `CONFIRMED` | 无配额变化 |
| 零 enabled 是否不可路由 | `sources.go:232`、`:284-287` | 0 enabled 时回退 `s.base_url` | `CONTRADICTION` | 可路由，EP-P0-01 |
| 零 Endpoint 的 Realm 初始化 | `store.go:650-654`；`policy.go:326-328` | 0 行返回 nil，仍写 `policy_change` | `CONTRADICTION` | 初始化成功假象（EP-P1-09） |
| 16 上限是否区分 enabled | 任务书 `R0.26:521` | 禁用未退役计入，故 16 是“未退役”上限，不是“enabled”上限 | `CONFIRMED`（契约） | 当前 `count(*)` 把退役也算入，口径更严 |

## 4. 影响面

| 场景 | 当前结果 | 契约期望 | 判定 |
|---|---|---|---|
| Node 有 1 active + 15 tombstone | `AddEndpoint()` 返回 `ErrEndpointQuota` | 可继续创建，直到 16 个未退役 | `CONTRADICTION` |
| Node 有 15 active + 1 tombstone | 第 16 个 active 被拒（15+1=16 触发上限） | 可创建（15 active，未到 16） | `CONTRADICTION`（提前一格拒绝） |
| Node 有 16 disabled 未退役 + 0 enabled | 旧 PATCH Replace 插入第 17 个未退役行 | 应拒绝或先按计划退役 | `CONTRADICTION` |
| 多 Endpoint 地址互换 | 旧 PATCH/单 POST 均 UNIQUE 冲突 | 同一事务先全部退役再插入 | `CONTRADICTION` |
| 多旧 Endpoint 同 Host Realm | Replace 复制到同一新 ID 主键冲突 | 单一 preferred/enabled 来源快照，且不重复写 | `CONTRADICTION` |
| Merge 保留方 15 active + 1 tombstone | `keepCount=16`，合并被拒 | 可复制 1 个至 16 active | `CONTRADICTION` |
| 零 Endpoint 首建 | 创建成功，preferred=1，`base_url` 仍旧值 | 创建成功，同事务重算镜像/派生状态 | `CONTRADICTION`（镜像） |

## 5. 发现清单（本文件主责）

| ID | 级别 | 发现 | 关键证据 |
|---|---|---|---|
| EP-P1-02 | P1 | 16 配额按 `count(*)` 统计全部历史行，未排除 `#retired-` tombstone；AddEndpoint 与 MergeNodes 均受影响，退役行永久占名额；ReplaceEndpoint 又完全不检查配额，形成绕过（16 disabled + 0 enabled 时插入第 17 个未退役行） | `endpoints.go:43`、`:184-189`、`:201`；`merge.go:384-403`；`host.go:205-298`、`:233`；`canonical.sql:66-82`；任务书 `R0.26:521` |

### 关联发现（主责在其他文件）

| ID | 级别 | 关系 |
|---|---|---|
| EP-P0-02 | P0 | 旧 PATCH→ReplaceEndpoint 是配额绕过与集合压缩的生产入口 |
| EP-P1-01 | P1 | AddEndpoint/Replace/Merge/迁移均无 FakeIP literal 门禁，配额内可写入 FakeIP 行 |
| EP-P1-03 | P1 | 地址互换/改到现有 Origin 因先插后退役触发 UNIQUE |
| EP-P1-04 | P1 | 多旧行同 Host Realm 复制到同一新 ID 触发主键冲突 |
| EP-P1-06 | P1 | 配额变化（AddEndpoint/Retire/Enabled）不重算 `sources.base_url` |
| EP-P1-08 | P1 | 批量保存入口缺失，无法原子处理地址互换、空数组退役和配额重算 |
| EP-P1-09 | P1 | 零 Endpoint 首建 Realm 初始化返回成功假象 |
| EP-P2-02 | P2 | 无统一 tombstone 识别 helper；重复退役叠加后缀，进一步污染计数 |

## 6. 结论

- 16 配额的核心缺陷不是“没有检查”，而是“检查了全部历史行”：`count(*)` 把 tombstone 和禁用未退役混为一谈，导致退役行永久占名额（P1）。
- `ReplaceEndpoint()` 没有任何配额校验，且只退役 enabled 行；在 16 个 disabled 未退役行的 Node 上可插入第 17 个未退役行（P1，且经生产旧 PATCH 可达）。
- MergeNodes 的配额计数同样包含 tombstone，会在保留方有历史退役行时误拒合并（P1）。
- 地址互换、Replace 主键冲突与配额相互独立，但都在同一批集合写入路径上叠加失败（关联 P1）。
- 本文件为 HEAD 静态审查，未构造 16+ 行数据库夹具，未运行构建/测试/运行时验证。
