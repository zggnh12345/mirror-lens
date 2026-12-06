# 3.5.28 G0 Endpoint 生命周期审计（endpoint-lifecycle-audit）

| 项 | 值 |
|---|---|
| 代码基线 | `a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8` |
| 取证 HEAD | `d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`（detached worktree，分支来源 `3.5.28`） |
| 工作树 | `/opt/data/cache/scratch/g0-baseline` |
| 活动任务书 | `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`；Git Blob `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`；文件 SHA-256 `c166a5493b60f22ac4d0fcc4835f8aaa92c4189ad8797491a139c49f6950ce04` |
| 身份清单 | `docs/drafts/3.5.28-r26/3.5.28-R0.26-身份清单.txt`；Blob `adf187055bbf8c127c64e2865a1cf26135cb2b26`；SHA-256 `c608807358b1f0ffc392d1987fa7cbb6b203c32ba4a787902980724b1e44d6c4` |
| UI 修订稿 | Blob `e591090f2ded6bdb2c9e51752bfec74a8e1748c0`；SHA-256 `fd5e6accbe39aa3b30a5e5fb1daaf2177d730d3f5cbcd956ea6664a303094878` |
| 审查范围 | Endpoint 状态模型：创建、启用/停用、preferred、退役、tombstone、gen、ID 复用、Realm 继承、`base_url` 镜像、MergeNodes 生命周期；文件见文内引用 |
| 方法 | 只读 `git rev-parse/status`、逐函数 `read_file`、`search_files` 全仓检索；以 HEAD 代码为唯一事实来源 |
| 限制 | 静态取证；未运行构建/测试/DB/网络；未验证历史数据中 tombstone 形态；任务书只作契约，不作为实现事实 |
| 生成日期 | 2026-12-06 |
| 作者 | Hermes G0 subagent |

判定口径：`CONFIRMED` 为代码事实与契约一致；`CONTRADICTION` 为违反；`UNVERIFIED` 为静态代码不足以判定。

## 1. 生命周期总表

| 阶段 | 入口/函数 | 代码位置 | 关键写入 | 判定 |
|---|---|---|---|---|
| 建源首建 | `AddSource()` 初始块 | `store.go:583-601` | INSERT `enabled=1,preferred=1,gen=1`；`origin=NormalizeEndpoint(base_url)` | `CONFIRMED`（生命周期起点） |
| 建源附加 | `AddSource()` 附加块 | `store.go:602-636` | INSERT `enabled=1,preferred=0,gen=1`；最多 2 个（API） | `CONFIRMED` |
| 单加 | `AddEndpoint()` | `endpoints.go:164-225` | INSERT `enabled=1,preferred=(n==0),gen=1`；复制旧 Realm | `CONTRADICTION`：配额含退役、继承源未过滤、不同步 `base_url`（EP-P1-02、EP-P1-09、EP-P1-06） |
| 停用 | `SetEndpointEnabled(false)` | `endpoints.go:413-419` | `enabled=0,preferred=0,gen+1`，单条 autocommit | `CONFIRMED`（状态转换）；副作用缺口见下 |
| 启用 | `SetEndpointEnabled(true)` | `endpoints.go:415-416` | `enabled=1,gen+1`，**不校验退役** | `CONTRADICTION`：可复活 tombstone（EP-P1-10） |
| 设首选 | `SetEndpointPreferred(true)` | `endpoints.go:393-401` | 先清同 Node 其他 `preferred=1`，再设目标；目标须 `enabled=1`；两条都 `gen+1` | `CONFIRMED`（互斥）；重复保存也 bump gen，待 EP-007 幂等裁决 |
| 退役 | `RetireEndpoint()` | `endpoints.go:228-249` | `enabled=0,preferred=0,gen+1,origin=origin||'#retired-'||gen` | `CONFIRMED`（tombstone 机制）；不检查末尾、不幂等、不重算镜像（EP-P2-02、EP-P1-06） |
| 改址（旧 PATCH） | `ReplaceEndpoint()` | `host.go:205-298` | INSERT 新行 `preferred=1`，再退役全部 enabled 旧行；更新 `base_url` | `CONTRADICTION`：压缩集合、先插后退役（EP-P0-02、EP-P1-03） |
| 合并 | `MergeNodes()` | `merge.go:178-268`、`:391-420` | 新 ID 复制 enabled 源行，`preferred` 未复制（取默认 0 见 `:404-411`），来源 Node 退役 | `CONTRADICTION`：配额含退役、不同步镜像（EP-P1-02、EP-P1-06） |
| 迁移回填 | `backfillEndpointsTx()` | `migrate_inplace.go:771-854` | 直接 INSERT，`enabled=1,preferred=1,gen=1`（`：836-839`） | `CONTRADICTION`：绕过规范化/门禁（EP-P2-03） |
| 源恢复 | `RestoreSource()` → `SetStatusWhy()` | `manage.go:143-153`；`store.go:969-1021` | 只把 `archived→pending`；不改 `source_endpoints`/`base_url`；对全部 Endpoint（含退役）`policy_gen+1`，清 caps/health/recovery | `CONFIRMED`（不重建/不复活 Endpoint）；`CONTRADICTION`（普通 `Begin()`，且 Realm 写入含退役行，交叉 EP-P1-05/EP-P1-09） |

## 2. 身份与状态不变式

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 身份五元组 | `endpoints.go:55-110` | `origin` 由 scheme、canonical host、effective port 确定；userinfo/path/query/fragment 被拒；默认端口显式化 | `CONFIRMED` | 无 |
| 地址变化必须换 ID | `endpoints.go:14-16`（注释）、`:198-201`、`host.go:255-258` | 生产写入均为 INSERT 新行；唯一 `UPDATE origin` 是退役后缀 `endpoints.go:236`、`host.go:274` | `CONFIRMED`（无原地改址）；但正式集合入口缺失（EP-P1-08） |
| 旧 ID 不复用 | `canonical.sql:67` | `id INTEGER PRIMARY KEY AUTOINCREMENT` | `CONFIRMED` | 无 |
| 新行 gen=1 | `store.go:596`、`:631`；`endpoints.go:200`；`host.go:257`；`merge.go:404-411`；`migrate_inplace.go:836-839` | 所有 INSERT 显式或默认 `gen=1` | `CONFIRMED` | 无 |
| 退役 `gen+1` | `endpoints.go:236-237`；`host.go:273-275` | `gen=gen+1` 与 tombstone 后缀同一 UPDATE | `CONFIRMED` | 在途票据按 gen 拒绝 |
| preferred 唯一性 | `store.go:596`、`:631`；`endpoints.go:201`、`:393-401`；`host.go:257`；`canonical.sql` 无唯一约束 | 代码路径维护“至多 1 个 preferred=1”，但数据库无约束；`MergeNodes()` 新行 `preferred` 取默认 0 | `CONFIRMED`（应用层） | 并发/异常路径无 DB 兜底；无自动补首选 |
| enabled 与 preferred 联动 | `endpoints.go:418` | 停用清 preferred；启用不清、不恢复 preferred | `CONFIRMED` | 启用后该行永不成为 preferred，除非显式设置 |
| 零 Endpoint 合法 | `store.go:584-589` | `CreateInitialEndpoint=false` 且 BaseURL 非法时跳过初始行并成功建源 | `CONFIRMED`（行为） | 与 `store.go:580-582` 注释“至少 1 个”矛盾；零 Endpoint 派生状态缺失（EP-P0-01、EP-P1-09） |
| 零 enabled 合法 | `endpoints.go:228-249` | 允许退到 0 个 enabled | `CONFIRMED`（EP-009 拟定允许） | 但未实现“不可路由”（EP-P0-01） |
| 退役行是否可列 | `endpoints.go:113-143` | `ListEndpoints()` 无 `enabled`/tombstone 过滤，`WHERE node_id=? ORDER BY id` 返回全部 | `CONTRADICTION` | UI/API 将退役行当普通行（EP-P2-02） |
| 退役行是否可再启 | `endpoints.go:415-416` | `WHERE id=?` 无 `enabled`/origin 后缀条件 | `CONTRADICTION` | 旧 ID 以 `#retired-` Origin 复活（EP-P1-10） |
| 退役是否幂等 | `endpoints.go:236-243` | 重复退役再次追加 `#retired-`，`gen` 连续增长 | `CONTRADICTION` | tombstone 失真（EP-P2-02） |
| `tls_server_name` 生命周期 | `endpoints.go:198-201`；`host.go:255-258`；全仓无 `UPDATE ... SET tls_server_name` | 仅创建时写入；无同 ID 更新入口、无规范化、无 gen 变更 | `CONTRADICTION` | SNI 无法随证书轮换修正（EP-P2-04） |
| 选择 helper 排序 | `endpoints.go:315-338`、`:373-382` | `NodeEndpoints()` 按 `Preferred` 升序，`SelectEndpoint()` 取第一条，非 preferred 先返回；生产无调用点 | `CONTRADICTION`（潜在） | 与“首选优先”语义相反（EP-P2-05） |
| `allow_plain_http` 生命周期 | `endpoints.go:209-210` 注释；`:198-201` 默认 0 | 明说“不继承”，由迁移/后续显式授权；但无 Endpoint 级授权 API | `CONFIRMED`（不继承）；`UNVERIFIED`（“后续显式授权”入口） | 无 API 可将新 Endpoint 改为 1，仅 Replace/AddSource 可 |

## 3. 创建路径细查

### 3.1 AddSource 初始创建与附加

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 初始行 Origin 来源 | `store.go:584-597` | `NormalizeEndpoint(x.BaseURL)` 的结果；不是原始字节 | `CONFIRMED` | 与 `sources.base_url` 原字节可能不一致（EP-P2-01） |
| 初始行 `allow_plain_http` | `store.go:590-597` | HTTP=1、HTTPS=0 | `CONFIRMED` | 无 |
| 附加行上限 | `store.go:611-617`；`api.go:651-652` | Store 检查 16；API 入参最多 2，实际最多 1 个附加 | `CONFIRMED` | 无 |
| 附加行 preferred | `store.go:631` | 固定 0 | `CONFIRMED` | 初始行保持 preferred=1 |
| `AdditionalEndpoints` 无初始行 | `store.go:602-605` | 若 `CreateInitialEndpoint=false` 且有附加地址，直接报错 | `CONFIRMED` | 无 |
| 初始 Realm 与零 Endpoint | `store.go:645-655`；`policy.go:326-328` | `setRealmPolicyTx` 0 行直接 `return nil`；调用方只写一条 `policy_change`，无“跳过”事件/状态 | `CONTRADICTION` | “策略初始化成功”假象（EP-P1-09） |

### 3.2 AddEndpoint

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 首个 Endpoint 的 preferred | `endpoints.go:201` | `bint(n==0)`；若 Node 有 0 行则新行 preferred=1 | `CONFIRMED` | 但 `base_url` 不同步（EP-P1-06） |
| 非首个 Endpoint 的 preferred | `endpoints.go:201` | 固定 0 | `CONFIRMED` | 无 |
| 退役/禁用行是否计入 `n` | `endpoints.go:184-189` | `count(*)` 全部历史行 | `CONTRADICTION` | 历史行使首个新行也不设 preferred（EP-P1-02） |
| Realm 继承来源 | `endpoints.go:211-216` | `ORDER BY preferred DESC,id LIMIT 1`，未过滤 `enabled=1` 或 tombstone | `CONTRADICTION` | 可能继承退役/禁用行（EP-P1-09） |
| 零 Endpoint 后首个创建 | `endpoints.go:209-219` | 复制源子查询无旧行时 `INSERT...SELECT` 写 0 行，也不调用 `policySeedForSource()`；新 Endpoint 无 Realm | `CONTRADICTION` | 首个 Endpoint 不能直接路由；EP-009 方案 A 未实现（EP-P1-09） |
| 明文授权继承 | `endpoints.go:209-210` | 注释明确不继承；INSERT 不含该列，取默认 0 | `CONFIRMED` | 无 |
| 是否同步集合镜像 | `endpoints.go:164-225` | 无 `sources.base_url` 写入 | `CONTRADICTION` | 1→2 或 0→1 后旧镜像仍被候选 SQL 使用（EP-P1-06） |

### 3.3 ReplaceEndpoint（旧 PATCH 改址）

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 触发条件 | `api.go:990-991` | `normalizeURL`（去尾斜杠、地址校验）后 `newBase != cur.BaseURL` 即改址；未归一大小写，也不比较未退役 Endpoint 集合 | `CONTRADICTION` | 大小写差异仍可能误触发；尾斜杠由 `normalizeURL` 去除（EP-P1-07） |
| 新行位置 | `host.go:255-258` | 先 INSERT 新 Origin，`preferred=1` | `CONTRADICTION` | 与旧行 UNIQUE 冲突（EP-P1-03） |
| 旧行范围 | `host.go:233` | 只取 `enabled=1`；已停用行不退役 | `CONFIRMED`（代码事实） | 停用行可在改址后保留旧 Origin，形成“非 enabled 但不带 tombstone”的行 |
| 多 Endpoint 压缩 | `host.go:233-277` | 所有 enabled 旧行逐个退役，只插 1 个新行 | `CONTRADICTION` | 2..16 Endpoint 被压成 1 个（EP-P0-02） |
| Realm 复制冲突 | `host.go:266-272` | 每个旧 ID 的同一 Host 行复制到同一 `newID`；`source_realm_policy` 主键 `(endpoint_id,host)`（`canonical.sql:96`） | `CONTRADICTION` | 第二个旧行同 Host 即主键冲突（EP-P1-04） |
| 零 Endpoint 改址 Realm | `host.go:232-272` | `oldIDs` 为空时 Realm 复制循环 0 次，也不调用 `policySeedForSource()` | `CONTRADICTION` | 新 Endpoint 无 Realm，首个创建仍不可路由（EP-P1-09） |
| 不同 Host 的 Realm | `host.go:266-272` | 不同 Host 可并存，不会冲突 | `CONFIRMED` | 多 Host 场景可完成复制 |
| `base_url` 更新 | `host.go:279-288` | 改址后写 `sources.base_url=newBase`、`probe_at=0`、状态按旧状态映射 | `CONFIRMED`（镜像同步） | 仅此遗留路径同步（EP-P2-01） |
| 无多 Endpoint 拒绝 | `host.go:205-298` | 无 `enabled>1` 检查、无 `400 endpoint_change_requires_endpoints_api` | `CONTRADICTION` | 任务书 §3.6 方案 A 未实现（EP-P1-07） |

### 3.4 MergeNodes 生命周期

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 来源 Endpoint 选择 | `merge.go:347-378` | 只读 `enabled=1`，携带 `allow_plain_http`；不携带 `preferred` | `CONFIRMED` | 禁用/退役行不迁移 |
| 新行状态 | `merge.go:404-411` | INSERT `enabled=1,preferred=0,gen=1`；`allow_plain_http` 原值 | `CONFIRMED` | 若保留方零 Endpoint，合并后仍无 preferred |
| 同 Origin 跳过 | `merge.go:392-400` | 已存在则跳过，不插新行、不迁移该 Endpoint 的 Realm | `CONFIRMED`（现有冲突策略） | 来源行随后整体退役，策略随行保留但不可达 |
| 来源退役 | `merge.go:261-268` | `retired=1, merged_into=?, generation+1` | `CONFIRMED` | 无 |
| 16 配额 | `merge.go:384-403` | `COUNT(*)` 含 tombstone | `CONTRADICTION` | 误拒绝合并（EP-P1-02） |
| FakeIP 准入 | `merge.go:391-407` | 无 literal 检查 | `CONTRADICTION` | 迁移 FakeIP 行（EP-P1-01） |
| `base_url` 镜像 | `merge.go:178-345` | 无 `UPDATE sources SET base_url` | `CONTRADICTION` | 保留方仍拨旧镜像（EP-P1-06） |
| 零 Endpoint 保留方 | `merge.go:384-411` | 若来源零 enabled，`keepCount` 不变，不创建任何行，也不补 preferred/Realm | `UNVERIFIED`（契约未明确零来源合并语义） | 合并可能产生/保留零 Endpoint Node |

## 4. Realm 生命周期与继承

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 读取摘要选择 | `policy.go:63-69` | `ORDER BY e.preferred DESC,e.id LIMIT 1`，无 `enabled=1`/退役过滤 | `CONTRADICTION` | 退役/禁用行仍可作为摘要来源（EP-P1-09） |
| 读取单条 | `policy.go:214-218` | 同上，无过滤 | `CONTRADICTION` | 同上 |
| 目标鉴权 | `policy.go:128-133` | `e.origin=? AND e.enabled=1`；找不到即 fail closed | `CONFIRMED` | 实际拨号目标不会命中退役 Origin |
| 写入 fan-out | `policy.go:307-350` | `SELECT id FROM source_endpoints WHERE node_id=?` 无过滤；对退役/禁用行也 INSERT/UPDATE | `CONTRADICTION` | 策略写入历史行（EP-P1-09） |
| Host 归属切换写入 | `host.go:79-189` | `withSourceLive()` 普通 `s.db.Begin()`（`:375-397`）；按 host 更新/删除所有 Endpoint 策略，并在 `:153` 独立调用 `policySeedForSource()` | `CONTRADICTION` | 普通事务 + 无 `enabled=1` 过滤（EP-P1-05、EP-P1-09） |
| 源恢复 policy_gen | `store.go:989-1019` | `SetStatusWhy()` 普通 `Begin()`；archived 边界对 `node_id` 全部 Endpoint（含退役）执行 `policy_gen+1` | `CONTRADICTION` | 恢复副作用写入历史行（EP-P1-05、EP-P1-09） |
| 写入零行 | `policy.go:326-328` | 返回 nil，不设置错误/跳过标记 | `CONTRADICTION` | 调用方误判成功（EP-P1-09） |
| 新 Endpoint 继承 | `endpoints.go:211-216` | 从任意旧行复制，不校验旧行状态 | `CONTRADICTION` | 继承链可来自退役行（EP-P1-09） |
| Realm 写入对 caps 的副作用 | `policy.go:275-278` | `UPDATE source_host_caps SET enabled=1...` | `UNVERIFIED`（属 Realm/能力专项） | 可能把人为停用的 Host 重新启用 |
| `base_url` HTTP 窄例外 | `policy.go:247`、`:253-256` | 读 `sources.base_url` 判断是否允许明文 Realm | `CONTRADICTION` | 镜像过期时允许/拒绝判断失真（EP-P1-06） |

## 5. `sources.base_url` 镜像生命周期

| 类别 | 位置 | 事实 | 判定 |
|---|---|---|---|
| 写入 | `store.go:544` | AddSource 直接写原始 `x.BaseURL`，未规范化 | `CONTRADICTION`（EP-P2-01） |
| 写入 | `host.go:286` | ReplaceEndpoint 写规范化后的 `curBase` 并清 `probe_at` | `CONFIRMED`（仅遗留路径） |
| 写入 | `host.go:339` | ChangeEndpoint 写 `base_url` 并清状态 | `CONFIRMED`（生产不可达） |
| 未写入 | `endpoints.go:164-249`、`:386-429`、`merge.go:178-345` | AddEndpoint/Retire/Preferred/Enabled/Merge 均不重算 | `CONTRADICTION`（EP-P1-06） |
| 读取 | `sources.go:232`、`:288`、`:336-339`、`:409-412` | 0/1 enabled 或非多 Endpoint 模式下作为拨号地址 | `CONTRADICTION`（EP-P0-01、EP-P1-06） |
| 读取 | `policy.go:247` | Realm 写入的明文例外判断 | `CONTRADICTION`（EP-P1-06） |
| 读取 | `trusted.go:115` | 首次 pin 时取 Host；镜像过期会钉错 Host（交叉 trust 专项，不归入 EP-P2-04） | `CONTRADICTION`（交叉） |
| 读取 | `host.go:220`、`:317` | 改址比较与 no-op 判断 | `CONTRADICTION`（EP-P1-07） |
| 读取 | `host.go:86`、`:153` | `SetRepoHost()` 读 `base_url` 作为 `policySeedForSource()` 输入 | `CONTRADICTION`（EP-P1-05） |
| 读取 | `hostcaps.go:431` | `SetHostCaps` 同事务读 status/base_url 校验 Realm 上下文 | `CONTRADICTION`（EP-P1-06） |
| 读取 | `store.go:468` | `ByURL()` 以 `base_url` 原字节查重 | `CONTRADICTION`（EP-P2-01） |
| 读取 | `runner/runner.go:206` | 探测身份 `EndpointIdentity(id, base_url)` | `CONTRADICTION`（EP-P1-06） |
| 读取 | `probe/probe.go:234-242`、`:308-311` | TLS 探测用传入 base | `CONTRADICTION`（EP-P1-06） |

## 6. 发现清单（本文件主责）

| ID | 级别 | 发现 | 关键证据 |
|---|---|---|---|
| EP-P1-06 | P1 | `sources.base_url` 未在 Endpoint 集合变化事务内重算：AddEndpoint、Retire、SetPreferred、SetEnabled、Merge 均不写；单 Endpoint/零 enabled 候选直接读它；零 Endpoint 首建后仍指向旧值 | `endpoints.go:164-225`、`:228-249`、`:386-429`；`merge.go:178-345`；`sources.go:232`、`:284-287`；`store.go:544` |
| EP-P1-09 | P1 | Realm 生命周期未按 `enabled=1` 过滤：AddEndpoint 继承来源、`setRealmPolicyTx` 写入、`Resolve()`/`GetRealmPolicy()` 读取均可命中退役/禁用行；零 Endpoint 时写入返回 nil，AddSource 仍记 `policy_change`，形成初始化成功假象；零 Endpoint 后首个 `AddEndpoint()` 复制 0 行且不 seed，新 Endpoint 无任何 Realm 策略 | `endpoints.go:209-219`；`policy.go:63-69`、`:214-218`、`:307-350`、`:326-328`；`store.go:645-656` |

### 关联发现（主责在其他文件，生命周期影响）

| ID | 级别 | 关系 |
|---|---|---|
| EP-P0-01 | P0 | 零 Endpoint/零 enabled 未被判定为不可路由，仍回退 `base_url`；生命周期终态与路由态脱节 |
| EP-P0-02 | P0 | 旧 PATCH 仍可改址，`ReplaceEndpoint()` 把多 Endpoint 压缩为 1 个并退役其余 |
| EP-P1-02 | P1 | 16 配额按全部历史行计数，tombstone 占名额；AddEndpoint 首个新行也可能不设 preferred |
| EP-P1-03 | P1 | 改址先插新后退役旧，地址互换/改到现存 Origin 触发 UNIQUE 冲突 |
| EP-P1-04 | P1 | 多旧 Endpoint 同 Host Realm 复制到同一新 ID，触发 `(endpoint_id,host)` 主键冲突 |
| EP-P1-10 | P1 | 退役行可被 `SetEndpointEnabled(true)` 复活，旧 ID 与 `#retired-` Origin 继续使用 |
| EP-P2-01 | P2 | `base_url` 原字节与初始 Endpoint 规范化 Origin 可能不一致，生命周期起点即分叉 |
| EP-P2-02 | P2 | 无统一 tombstone 识别；重复退役叠加后缀；列表返回退役行 |
| EP-P2-04 | P2 | `tls_server_name` 仅创建时写入，无生命周期更新 |
| EP-P2-05 | P2 | Store 内 `SelectEndpoint()` 受 `NodeEndpoints()` 升序排序影响，优先返回非 preferred 行；当前无生产调用点 |

## 7. 结论

- “新地址=新 ID、旧行 tombstone、gen 递增”在单个写入函数内成立，但唯一生产改址路径仍是旧 PATCH，且会压缩多 Endpoint 集合（P0）。
- 零 Endpoint/零 enabled 的终态没有被转化为不可路由状态，`base_url` 镜像继续被候选 SQL 信任（P0）。
- Realm 的读、写、继承三条链路都未统一过滤 `enabled=1`，零 Endpoint 初始化还会产生成功假象（P1）。
- 生命周期状态（退役/启用/preferred）不存在集中状态机或 tombstone helper，正确性依赖各调用点自行遵守。
- 本文件为 HEAD 静态审查，未运行任何构建、测试、数据库或网络验证。
