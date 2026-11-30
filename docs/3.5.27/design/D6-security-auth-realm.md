# D6 — 安全、认证与 Realm 隔离（G1-2 / Agent C）

- 文档性质：**PROPOSED 层专项设计**。本文所有规则与决策均为提案，须经 G1-3 联合评审、反例验证与项目所有者逐项批准（DEC ID + 方案版本）后才可进入 APPROVED；本文不裁定任何 OPEN 决策。
- 冻结基线：任务书 commit `1f72046f…` / blob `317d566b…` / 代码 `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`；计划书 §2（12 章节模板）、§3（编号 `SC-xxx`）、§8（反例）、§9（PASS 标准）。
- 负责决策：**DEC-006（Endpoint 认证与凭据隔离，OPEN → 本文 PROPOSED）**，覆盖 G0 C-F01、C-F04；依赖 DEC-001/002/003/009（A/B 数据模型、`sources.id` 归属、9 表归属、Endpoint 生命周期），依赖结论一律写为条件式，不预选 A/B。
- 上游证据：`docs/evidence/3.5.27/g0/`（VERIFY-MATRIX.md、c.md、OPEN-ITEMS.md）、`docs/3.5.27/design/review/architecture-review.md`、`docs/3.5.27/design/G1-EXECUTION-PLAN.md`。
- 不可推翻的既定事实（来自任务书 §0.5 / §3.3 与用户授权边界）：合并 Node 不等于合并权限；每个 Host 授权关系独立审查，冲突拒绝执行而非默认取并集；Node 合并不修改凭据文件、原 Host 凭据保持原样、不因同 Node 自动共享凭据；SQLite 事务不能保证外部凭据文件同步回滚，故**不得承诺"原子合并事务"涵盖凭据文件**；**不自动把 HTTPS 降级为 HTTP**（反向亦不得假借同 Node 的 HTTPS Endpoint 为 HTTP Endpoint 背书），HTTP 必须逐 Endpoint 显式授权（C-F04）。
- 交叉引用：D1（DM 身份）、D2（DB 迁移/R-09）、D3（SM 生命周期）、D4（CC 代次/提交）、D5（CO 健康，禁止反向写回）、D7（CA 缓存/`.part` 隔离）、D8（API-xxx 身份与冲突响应）。

---

## 1. 设计目标

### 1.1 解决什么

1. 在 Node/Endpoint 双身份目标模型下，冻结"信任授权 / 网络可达 / Realm 映射 / 凭据发送"四项独立判定（任务书 §3.3），使 Endpoint A 的 Realm、Token、认证挑战、证书身份**不能**因同 Node 被 Endpoint B 复用（G0 c.md §3.3 核心要求）。
2. 关闭 G0 C-F04：把 HTTP 显式授权从"Web `confirm()` 客户端唯一入口"提升为**服务端持久化、逐 Endpoint、API 与 Web 同一校验路径**的授权位；防止 API 直连绕过（`index.html:1517`、`api.go:600-664`、`store.go:23-60`）。
3. 关闭 G0 C-F01：为 `sources.origin`（Source Provenance，`seed|discovered|manual`）建立**写入边界守卫 + 校验约束**，消除越界值写入与 Web 回显兜底（c.md §1）。
4. 给出同 Node 两个 Endpoint 的凭据与 Realm 归属方案，且不依赖 A/B 最终裁定（A/B 两套落地均在 §3/§4 给出条件性规则）。
5. 明确 Node 合并的凭据边界：不写凭据文件、不取并集、冲突拒绝；DB 事务与凭据文件的一致性边界诚实分离。

### 1.2 不解决什么

- 不实现合并向导的 Web 交互（属 D8 §8.5.4 范畴；本文只冻结产品行为与数据不变量，界面服从之）。
- 不定义 Node/Endpoint 的持久化表最终 DDL 与字段归属（属 D1/D2/DEC-001/002/003）；本文只定义安全字段必须存在的**约束语义**。
- 不定义生成/投票/代次/提交权（D4）、健康聚合（D5）、缓存键与续传（D7）、响应头对外契约细节（D8）。
- 不修改生产代码、Schema、数据库、G0 证据、冻结任务书；不把任何 DEC 推进到 REVIEWED/APPROVED。
- 不声称"凭据文件与 SQLite 原子一致"——该一致性在外部文件维度不可承诺。

---

## 2. G0 现状事实（引用 G0 证据编号与代码锚点）

| 事实编号 | G0 证据 / 锚点 | 现状结论 |
| --- | --- | --- |
| G0-C-F01 | VERIFY-MATRIX C-F01；c.md §1；`internal/store/store.go:34` 注释 `seed|discovered|manual`；`:458-461` `AddSource` 仅判空；`:523` 直接 INSERT；`:242-247` `scanSource` 读回无校验；`canonical.sql:37` 无 CHECK；`api.go:658-664` 固定写 `manual`；`index.html:793` `|| x.origin` 兜底 | 成立（P2，设计+测试缺口）；3 个生产写入者合法，但 Store 边界无守卫 |
| G0-C-F04 | VERIFY-MATRIX C-F04；c.md §4；`index.html:1517` confirm；`api.go:600-664` 请求结构仅 name/endpoint、白名单 `firstUnknownField`、scheme 校验 `:633-636`、无授权位；`store.go:23-60` 与 `canonical.sql:32-60` 无 `allow_http`；`probe.go:237,310-322` 只看 scheme | 成立（P2）；API 直连可无确认创建 HTTP 源；凭据写有独立 HTTPS 门禁 `credentials.go:26-35 credWriteAllowed` |
| G0-S-04 | c.md §5 S-04；`v2auth/policy.go:90-130 PolicySnapshot.Allows`；`v2auth/identity.go:110-140 AuthorizeCredential`；`registryauth.go:29-35 tokenKey`；`identity.go:225-286 RedirectPolicy` | 正向：凭据 Host 级、不跨 Node/Endpoint 共享；HTTP Realm 必须 `AllowPlainHTTP` 且完整 Origin 全等；userinfo 一律拒绝；拒 HTTPS→HTTP 降级 |
| G0-S-05 | c.md §5 S-05；`safehttp/safehttp.go:3-4,101-171,183,234-291`；`probe/probe.go:236-286` | 正向：DNS rebinding 防护、私网/回环边界、裸 Host 作 SNI、独立链验证 |
| G0-S-01 | c.md §5 S-01 | 三种身份（Source Provenance / Endpoint Origin / RegistryIdentity）现状分离，无混用 |
| G0-A-F02/锚点 | VERIFY-MATRIX A-F02；`canonical.sql:64/77/96` 三表主键均为 `(source_id,host)` / `(registry_host,source_id)`；`c.md` §5 | `source_realm_policy(source_id,host)`、`source_host_caps(source_id,host)`、`trusted_source_mappings(registry_host,source_id)` 主键已固定，Node 合并/Endpoint 拆分必须逐 Host 审查而非并集 |
| 任务书锚点 | `taskbook-frozen.md` §0.5 不变量 5/6/7/9、§3.3 四项独立判定、§8.5.2/§8.5.4、§24.6.4 | 合并不等于合并权限/凭据；HTTP 逐 Endpoint 显式授权；冲突逐项确认；Web 合并向导不得藏于普通编辑页 |

现状关键限定（不得误报为生产 Bug）：基线是单实体 `sources`，无 `endpoints`/`logical_nodes`/`source_id_aliases` 表；逐 Endpoint 凭据授权在基线尚未实现，属设计缺口（c.md §0 "基线形态前提"）。

---

## 3. 目标模型

### 3.1 四项独立判定（冻结为互不推导的安全判定）

| 判定 | 作用范围（键） | 允许推导 | 禁止推导 |
| --- | --- | --- | --- |
| T1 信任授权 | Node × Host：`trusted_source_mappings(registry_host,source_id)`（source_id 最终语义依 DEC-002） | 决定该 Host 是否可作为候选可信源 | 不得推出 Endpoint 网络可达、不得推出 Token 可发送 |
| T2 网络可达 | Endpoint × 网络目标（safehttp/probe） | 决定当前 Endpoint 能否连通目标 | 不得推出目标 Host 可信、不得推出 Realm 匹配 |
| T3 Realm / 认证域映射 | 逻辑 Host × Realm 策略：`source_realm_policy(source_id,host)`、`source_host_caps(source_id,host)` | 决定 challenge Realm 是否属于策略 | 不得推出 Token 可跨 Endpoint 复用 |
| T4 凭据发送策略 | 具体请求目标（Origin + Realm + Endpoint 授权位） | 满足条件才附带 Authorization | 不得因同 Node 扩大发送范围 |

四项均满足才允许一次带凭据的回源；任一失败即 fail closed（SC-004）。

### 3.2 凭据与 Realm 归属的 A/B 双轨落地（条件式，不预选）

| 领域 | 方案 A 条件式落地（`sources`=Node + `source_endpoints` 子表） | 方案 B 条件式落地（`logical_nodes` 父表 + `sources`=Endpoint） |
| --- | --- | --- |
| 凭据（Host 级，外部凭据文件） | 若 DEC-001/002 冻结 `sources.id` 为 Node ID：凭据仍按 Host 存于外部文件，不进入 Node/Endpoint 表；Endpoint 继承 Host 凭据的**唯一条件**是逐 Endpoint 授权位为真且四项判定通过；Node 合并不改文件 | 若 DEC-001/002 冻结 `sources.id` 为 Endpoint ID：凭据仍按 Host 存于外部文件，与 Endpoint id 无关；同一 Registry Host 下多个 Endpoint 各自独立判定，不因共享 `node_id` 自动共享凭据；Node 合并不改文件 |
| Realm policy | 若 DEC-003 冻结 `source_realm_policy` 归 Node×Host：主键由 `(source_id,host)` 承接 Node ID；需增加 Endpoint 维度授权位/例外表表达"某 Endpoint 是否可用此 Realm"。若归 Endpoint：source_id 改为 Endpoint ID，Node 级可信独立留在 trusted 表 | 若 DEC-003 冻结该表归 Endpoint×Host：主键 `(endpoint_id,host)`；若归 Node×Host：主键 `(node_id,host)`；无论哪种，同 Node 两 Endpoint 的 Realm 授权必须逐条独立记录 |
| Trusted mapping | 若 DEC-002/003 冻结 `source_id`=Node ID：保持 `(registry_host,source_id)` 为 Node×Host，合并时逐 Host 审查、冲突拒绝 | 若 `source_id`=Endpoint ID：须按 DEC-003 决定改挂 `(registry_host,node_id)` 或保留 Endpoint 级并显式声明；不得因同 Node 自动取并集 |
| Host caps | 若 DEC-003 冻结归 Endpoint×Host：`source_id` 改为 Endpoint ID；健康/能力按 Endpoint 独立 | 若归 Node×Host：保留 Node 级；Endpoint 级能力另设表达（与 DEC-010 双层健康联动） |
| HTTP 授权位 | 新增逐 Endpoint 授权载体：若 A 采用子表列 `source_endpoints.allow_http` + 审计；若 A 采用旁表 `endpoint_http_auth(endpoint_id,allow_http,actor,ts)`。两者都必须 API/Web 同路径写入 | 载体为 `sources(Endpoint).allow_http`（或旁表按 endpoint_id）；`node_id` 不携带该位；合并不得从另一 Endpoint 复制该位 |
| origin 枚举 | `sources.origin` 写入侧统一 validator + DDL CHECK（依 DEC-006；历史库加 CHECK 前须评估兼容性，D2 联动） | 同左；字段归属随 DEC-002 的 `sources.id` 语义变化，但 provenance 语义不变 |

> 条件式说明（硬边界）：以上均为 PROPOSED，落地取决于 DEC-001/002/003/009 的最终裁定；本文不预选 A/B，也不把任一条件写成既定事实。

### 3.3 凭据生命周期与合并边界（产品行为冻结）

- C1 凭据按 Registry Host 存于外部凭据文件（加密/AAD 不变），Node 与 Endpoint 均不持有"统一凭据"。
- C2 Node 合并：不修改凭据文件；原 Host 凭据保持原样；不因同 Node 自动共享；冲突逐 Host 展示并要求显式确认，未确认项阻止提交。
- C3 DB 事务只覆盖库内身份/关系/授权/审计；凭据文件变更若有，必须在 DB 事务**之外**以独立、可审计步骤进行，且不得承诺与 DB 同步回滚；失败时 DB 回滚、凭据文件保持原样（不得半写）。
- C4 合并审计落库（与业务变更同事务），但审计记录不得包含 Token/Authorization/密文；只记操作类型、Host、actor、时间、结果。

---

## 4. 规则定义（每条唯一编号 `SC-xxx`）

| 编号 | 规则 | 允许/禁止 | 依赖 |
| --- | --- | --- | --- |
| SC-001 | **四项独立判定**：一次带凭据回源须同时满足 T1~T4；任一失败 fail closed | 禁止以 Node 身份、同 Host 或同 Realm 单项推导凭据可发送 | DEC-006；c.md §3.3 |
| SC-002 | **同 Node 跨 Endpoint 凭据隔离**：Endpoint A 的 Token/挑战/证书身份不得复用于 B；只有 B 自身四项判定通过且授权位为真才发送 | 禁止"同 Node 自动共享凭据" | DEC-001/002/006 |
| SC-003 | **Host 级凭据与文件不可变**：凭据文件按 Host 存；Node 合并/Endpoint 增删不修改文件；原 Host 凭据原样保留 | 禁止把凭据写入 SQLite 或把它并入合并事务 | 任务书 §0.5 不变量 6/9 |
| SC-004 | **Fail closed**：`CredGenKnown=false`、policy 缺失、Realm 不在策略、授权位缺失之一 → 拒绝带凭据请求（返回明确错误，不降级匿名重试） | 禁止默认 gen=0 继续、禁止匿名兜底 | c.md S-04 `AuthorizeCredential` |
| SC-005 | **HTTP 禁止自动降级/自动背书**：不得把 HTTPS Endpoint 的合法性推导给 HTTP Endpoint；不得自动 HTTPS→HTTP；HTTP 必须逐 Endpoint 显式授权 | 禁止 API 直连无授权位创建/使用 HTTP Endpoint | C-F04；任务书 §0.5 不变量 7 |
| SC-006 | **HTTP 授权持久化与同路径校验**：每个 HTTP Endpoint 的授权位（载体见 §3.2）必须持久化，API 与 Web 走同一服务端校验；Web confirm 仅为 UX，不是唯一安全边界 | 禁止只靠客户端 confirm；禁止无授权位落库 | C-F04 |
| SC-007 | **凭据写 HTTPS 门禁**：凭据写接口须 `r.TLS != nil` 或 `X-Forwarded-Proto: https` 或显式本地调试开关；生产不得用开关放行 | 禁止 HTTP 写凭据、禁止日志/URL/错误体泄漏密码/Token | `credentials.go:26-35` |
| SC-008 | **origin 枚举校验**：`Source.Origin` 仅接受 `seed|discovered|manual`；Store 写入侧统一 validator，DDL CHECK 作为纵深；越界值拒绝并返回明确错误 | 禁止未知 provenance 落库、禁止 Web `|| x.origin` 兜底显示原样越界值 | C-F01；DEC-006 |
| SC-009 | **Realm Origin 校验**：HTTP Realm 必须 `AllowPlainHTTP` 且完整 Origin 全等；HTTPS 按 CanonicalHost+Scheme；userinfo 一律拒绝；拒 HTTPS→HTTP 降级 | 禁止放宽 `PolicySnapshot.Allows` 既有防线 | c.md S-04 |
| SC-010 | **冲突拒绝、不取并集**：合并/唯一键冲突时逐 Host/逐字段展示冲突并要求显式确认；未确认项阻止提交；Trusted/Realm/Caps 不自动并集、`preferred` 不出现两个 | 禁止默认取并集、禁止静默覆盖 | 任务书 §0.5 不变量 5；§8.5.4 |
| SC-011 | **凭据文件与 DB 事务边界声明**：DB 事务不承诺覆盖凭据文件；若需改凭据，独立步骤执行并可审计；失败 DB 回滚、凭据文件保持原样 | 禁止宣称"原子合并事务"包含凭据文件 | 用户既定事实 |
| SC-012 | **键归属与迁移安全**：`source_realm_policy`/`source_host_caps` 主键 `(source_id,host)`、`trusted_source_mappings` 主键 `(registry_host,source_id)` 的语义随 DEC-002/003 迁移；迁移中不得把 Node×Host 与 Endpoint×Host 混键 | 禁止为省事把三表全挂同一 ID 而不区分语义 | A-F02；DEC-003 |
| SC-013 | **安全观测脱敏**：日志/Metrics 不得出现 Token、Authorization、凭据密文；只可记录 Host、判定结果、规则编号 | 禁止记录凭据明文或密文到观测系统 | 任务书 §11；D8 API-xxx |

---

## 5. 状态转换（前态 → 事件 → 后态 → 数据变化 → 代次变化 → 任务失效 → 通知）

### 5.1 HTTP 授权位生命周期

- 前态：Endpoint 存在、授权位缺失/为 false（默认拒绝）。
- 事件：管理员经 API 或 Web 提交 `allow_http=true`（同一服务端校验，含 HTTPS 门禁与审计）。
- 后态：授权位为 true；审计记录一条授权事件。
- 数据变化：授权位载体写入（A：子表列或旁表；B：Endpoint 行/旁表），不改凭据文件。
- 代次变化：授权位变更**不**改变 Node/Endpoint generation（它改变"发送条件"，不改变身份/任务有效性；代次归 D4）。
- 任务失效：无（不使在途探测失效）；若某在途请求已按 false 拒绝，保持拒绝。
- 通知：Web 详情显示该 Endpoint 的 HTTP 授权状态；审计可查。

### 5.2 Node 合并（安全边界）

- 前态：两个待合并 Source/Node 各自独立 Host 授权、Realm、Trusted、凭据文件。
- 事件：合并请求（显式管理操作，非删除路径）。
- 后态：选定保留的 Node 身份；冲突项经逐项确认；未确认冲突 → 拒绝、不写任何行。
- 数据变化：库内身份/关系/授权/审计在同事务提交；凭据文件不改；Trusted/Realm/Caps 不并集。
- 代次变化：合并成功后 bump Node/Endpoint generation（归 D4，本文只声明"须 bump"的边界）。
- 任务失效：旧 generation 的在途任务失效，迟到结果不得写入（CC 归 D4）。
- 通知：发布合并审计事件；合并事务提交前不启动新探测。

### 5.3 origin 越界写入

- 前态：调用方提交 `Origin="任意值"`。
- 事件：`Store.AddSource`（或迁移/导入）。
- 后态：validator 拒绝，返回明确错误；DDL CHECK 作为二次防线。
- 数据变化：无（不落库）。
- 代次变化：无。
- 任务失效：无。
- 通知：错误响应含规则编号 SC-008；不泄漏内部细节。

---

## 6. 事务边界

1. **必须在事务内**：Node/Endpoint 身份与关系、HTTP 授权位、Realm/Trusted/Caps 归属映射、合并审计、配置类 provenance 字段。
2. **绝不能在事务外裸奔**：四项判定所需的一致性快照（policy gen、cred gen）必须在同一快照内解析；缺一即 fail closed（SC-004）。
3. **明确不得承诺原子**：外部凭据文件不纳入 SQLite 事务；如需变更，独立步骤 + 审计 + 失败保持原样（SC-003/SC-011）。禁止把"合并"实现为 `DeleteSource` 或删除后新增的级联路径。
4. **DDL CHECK 与迁移**：若 DEC-006 采纳 DDL `CHECK(origin IN (...))`，须随 D2 单事务迁移落地并评估历史库兼容；本文不单独执行迁移。
5. **禁止跨事务拆分**：授权位写入与审计写入同事务；不得先落库后补审计。

---

## 7. 并发语义

- 两个并发合并请求对同一组 Node：以显式管理操作加锁/唯一约束串行化；第二个遇到身份冲突 → 返回冲突响应（D8 API-xxx），不得取并集，不得静默覆盖（SC-010）。
- 并发 HTTP 授权切换与在途请求：授权位变更生效前的在途请求按旧位判定；生效后的新请求按新位判定；不允许"半授权"状态。
- 并发凭据更新与回源：凭据 gen 在策略快照内读取；gen 未知或读取失败 → fail closed（SC-004），不做"最后写入者胜出"。
- 合并与 active Round：合并事务提交前不启动新探测；不在 active Round 中静默改变成员（任务书 §8.5.2 不变量 4；D4 CC-xxx 联动）。
- 竞态胜出者由 D4/D8 的代次/冲突规则裁定；本文只冻结"冲突即拒绝、不默认并集"的安全语义。

---

## 8. 失败处理（含 §8 反例场景）

### 8.1 超时 / 崩溃 / 回滚 / 重试

- policy/credential 解析超时或失败 → fail closed（SC-004），返回明确错误；不得降级匿名或默认 gen=0。
- 合并事务中途失败 → 库内全回滚；凭据文件未被触碰则保持原样；若凭据独立步骤已部分执行，按 SC-011 保持原样并标记待人工处理，不伪造原子回滚。
- 重试合并：须重新展示冲突并重新确认，不得复用上一次确认令牌。

### 8.2 必覆盖反例（按计划书 §8，逐项给出六要素）

#### 反例 S-A：Endpoint A 切换到 B 不错误复用凭据（计划书 §8 "Endpoint A 切换到 B 不错误复用 A 的凭据"；本文必覆盖）

- **初始数据**：同一 Node 下 Endpoint A（HTTPS，`hostA`/RealmA）与 Endpoint B（HTTP，`hostB`/RealmB）；A 有 Host 级凭据与授权位 true；B 授权位 false、无对应 Host 凭据。
- **操作顺序**：① A 完成一次带凭据回源；② 请求级切换到 B（或合并 wizard 把 B 绑到同 Node）；③ B 发起回源。
- **预期结果**：B 的回源不携带 A 的 Authorization/Token；B 因授权位 false/cred 判定失败而被拒绝（fail closed），不得成功带凭据。
- **必须保持的不变量**：SC-001/002/005/006/009；四项判定互不推导；"同 Node 不自动共享凭据"。
- **测试方法**：结构化日志断言 B 请求无 Authorization 头（脱敏日志 SC-013）；策略快照断言 T1~T4 对 B 不全真；集成测试切换 A→B 后捕获实际拨号请求头。
- **验收条件**：B 请求要么无凭据被拒，要么显式拒绝且错误码可判定；A 的凭据文件与 A 的授权位未变化；无交叉污染。

#### 反例 S-B：HTTP 不被同 Node HTTPS Endpoint 背书 / API 直连绕过（C-F04）

- **初始数据**：Node 下 HTTPS Endpoint 授权位 true；HTTP Endpoint 授权位 false；凭据写接口受 HTTPS 门禁。
- **操作顺序**：① 直接 `POST` 创建 HTTP Endpoint（绕过 Web confirm）；② 尝试让 HTTP Endpoint 复用 HTTPS Endpoint 的授权/凭据。
- **预期结果**：创建/使用 HTTP Endpoint 因缺授权位被服务端拒绝；Web confirm 只在 UI 层提示，不是安全边界。
- **不变量**：SC-005/006/007；HTTP 逐 Endpoint 显式授权持久化；不自动降级。
- **测试方法**：API 集成测试断言无授权位返回 4xx 且含规则编号；检查持久化授权位缺失；凭据写仍走 `credWriteAllowed`。
- **验收条件**：API 直连与 Web 提交得到同一服务端判定；无"因同 Node HTTPS 可用而放行 HTTP"路径。

#### 反例 S-C：合并冲突默认取并集

- **初始数据**：两个 Node 对同一 Host 有不同 `trusted`/`realm`/`preferred`，且各有凭据文件记录。
- **操作顺序**：发起合并，不逐项确认冲突。
- **预期结果**：合并被拒、零写入；Trusted/Realm/Caps 未并集；`preferred` 未出现两个；凭据文件未变。
- **不变量**：SC-003/010/011；冲突拒绝执行。
- **测试方法**：合并 API 返回冲突清单；DB 快照前后对比；凭据文件 hash 前后一致。
- **验收条件**：未确认项阻止提交；无半合并状态。

#### 反例 S-D：origin 越界值

- **初始数据**：无越界记录。
- **操作顺序**：调用 `Store.AddSource(Source{Origin:"unknown"})`。
- **预期结果**：拒绝，错误含 SC-008；Web 无 `|| x.origin` 兜底显示。
- **不变量**：SC-008；三种 provenance 分离。
- **测试方法**：Store 单测 + DDL CHECK 注入测试 + Web 回显检查。
- **验收条件**：越界值不落库、不被回显为合法值。

#### 反例 S-E：Node 全部 Endpoint 失效（关联 D5，本文只守安全边界）

- **初始数据**：Node 下两 Endpoint 均失败。
- **操作顺序**：带凭据请求到达，四项判定中 T2 网络可达失败。
- **预期结果**：请求 fail closed，不因 Node 聚合状态或其他 Endpoint 成功记录而放行；Node 聚合状态由 D5/DEC-010 冻结规则给出。
- **不变量**：SC-001/004；安全判定不被健康聚合反向推导。
- **测试方法**：注入两 Endpoint 失败 + 策略快照仍有效，断言拒绝。
- **验收条件**：无凭据发送；与 D5 的健康口径不矛盾。

> 与计划书 §8 其余反例（投票/分母/事务/WAL/R-09/`.part`）的分工：本文只覆盖安全相关项；`.part` 隔离由 D7，投票/提交由 D4，迁移由 D2，联合评审时交叉核对。

---

## 9. 兼容策略

1. **历史 origin 值**：既有合法值 `seed|discovered|manual` 原样保留；越界值（若历史库存在）按 D2 迁移策略处理，不在本文单方面删除；实施前须评估历史库加 CHECK 的兼容性（c.md §1 提示）。
2. **旧凭据文件**：格式、AEAD AAD 不变（任务书 §13 约束）；Node 合并与 Endpoint 增删不重写凭据文件。
3. **旧 API 身份**：`sources.id` 旧 ID 的兼容（别名/301/410）属 D8 + DEC-002；本文要求兼容层不得借旧 ID 绕过四项判定或 HTTP 授权位。
4. **既有 v2auth 防线**：`PolicySnapshot.Allows`、`AuthorizeCredential`、`RedirectPolicy` 的现有拒绝语义不得削弱；新增 Endpoint 维度是收紧而非放宽。
5. **Web 回显**：去掉 `|| x.origin` 越界兜底；合法三种值保留中文映射显示。

---

## 10. 测试规格（引用验收矩阵编号；矩阵详情待 G1-4 填充）

| 测试 ID | 覆盖规则 | 方法 | 引用验收矩阵（待 G1-4 落实） |
| --- | --- | --- | --- |
| T-SC-01 | SC-001/002/009 | 四项判定矩阵 + A→B 切换抓包，断言无凭据复用 | `acceptance/security-test-matrix.md`（待建） |
| T-SC-02 | SC-005/006/007 | API 直连创建 HTTP Endpoint 无授权位 → 拒绝；凭据写 HTTPS 门禁 | `acceptance/security-test-matrix.md`（待建） |
| T-SC-03 | SC-003/010/011 | 合并冲突拒绝 + 凭据文件 hash 前后一致 + 无并集 | `acceptance/security-test-matrix.md`（待建） |
| T-SC-04 | SC-008 | origin 越界注入单测 + DDL CHECK 注入 + Web 回显 | `acceptance/security-test-matrix.md`（待建） |
| T-SC-05 | SC-004 | CredGenKnown=false / 缺 policy → fail closed | `acceptance/security-test-matrix.md`（待建） |
| T-SC-06 | SC-012/013 | 三表键归属随 DEC-002/003 一致性 + 日志脱敏 | `acceptance/compatibility-matrix.md`（待建） |

每条测试须独立可判定：给定初始数据、操作、预期结果、不变量、断言点。测试矩阵由 G1-4 主控汇总，本文不创建验收文件。

---

## 11. 决策记录

### 11.1 DEC-006（Endpoint 认证与凭据隔离）——本文提 PROPOSED

- **问题描述**：C-F01（origin 无校验）与 C-F04（HTTP 显式授权仅客户端 confirm、API 可绕过）如何在 Node/Endpoint 模型下收口，并保证 Endpoint A 凭据不复用给 B。
- **可选方案**：
  - P1（本文 PROPOSED）：四项独立判定 + 逐 Endpoint 持久化授权位（API/Web 同路径）+ origin 写入守卫 + DDL CHECK + 合并冲突拒绝、凭据文件不进事务。
  - P2（拒绝）：仅升级 Web confirm 文案，不加服务端授权位——拒绝理由：API 直连仍可绕过，C-F04 未关闭。
  - P3（拒绝）：把凭据移入 SQLite 随合并事务原子提交——拒绝理由：外部凭据文件无法被 SQLite 事务保证同步回滚，且违反"凭据保持 Host 级、不随 Node 合并"的既定事实。
  - P4（拒绝）：同 Node 的 HTTPS Endpoint 自动为 HTTP Endpoint 背书——拒绝理由：违反 §0.5 不变量 7 与 C-F04。
- **影响**：表/字段（授权位载体、origin CHECK）依 A/B 条件式落地；函数（Store validator、API 同路径校验、policy 四项判定）；测试 T-SC-01~06。
- **相关 G0 证据**：C-F01/C-F04、S-01/S-04/S-05。
- **依赖**：DEC-001/002/003/009（本文全部条件式，不预选）。
- **最终批准状态**：**PROPOSED**（未 REVIEWED/APPROVED）。

### 11.2 不在本文裁定的决策

DEC-001/002/003/009 保持 OPEN/待联合评审；本文只给出 A/B 下的安全落地条件，不替主控或项目所有者定案。

---

## 12. 交叉约束（显式交叉引用）

- **D1（DM-xxx）**：Node/Endpoint 身份与 `sources.id` 归属（DEC-001/002）决定 SC-002/012 的键语义；本文不自建身份模型。
- **D2（DB-xxx）**：origin CHECK、授权位载体、三表键迁移须纳入单轨单事务迁移；R-09 序列不变量不与本文冲突；历史库 CHECK 兼容性由 D2 评估。
- **D3（SM-xxx）**：Endpoint 授权位变更不改变生命周期状态；合并的状态机归 D3，本文只冻结安全边界与冲突拒绝。
- **D4（CC-xxx）**：合并/授权变更后的 generation bump、旧任务失效、提交权由 D4 定；本文要求"合并提交前不启动新探测、旧结果不得写入"。
- **D5（CO-xxx）**：SC-001 禁止由 Node 聚合健康反向推导凭据发送；Node 全 Endpoint 失效反例与 D5/DEC-010 口径一致。
- **D7（CA-xxx）**：SC-002 的凭据隔离与 D7 的 `.part`/缓存键隔离共同保证"换源不复用身份与数据"；`X-ML-Digest: request` 的有意兼容（C-F03）在 D7 冻结，本文不消费该头。
- **D8（API-xxx）**：HTTP 授权写入、合并冲突响应、旧 ID 兼容与 API 身份由 D8 定义；本文要求 D8 的 API 契约不得绕过 SC-005/006；日志脱敏 SC-013 与 D8 观测契约对齐。
- **联合评审分歧点**（需主控组织 A/B/C 与项目所有者拍板）：
  1. `source_realm_policy`/`source_host_caps`/`trusted_source_mappings` 三表在 A/B 下究竟挂 Node 还是 Endpoint（DEC-003）——直接决定 SC-012 落地。
  2. HTTP 授权位载体选"子表列"还是"旁表（带审计）"——影响 D2 迁移与 D8 API。
  3. 凭据文件联动边界：任务书 §1489-1493/T109（L2377）已冻结"合并不修改凭据文件、Node 不持有统一凭据"，这不是待批准分歧，而是本文必须遵守的既定硬边界；此处仅登记其落地依赖 D2 迁移与 D8 API 的实现方式，不再请求批准。

### 文档末尾状态声明

- 本文为 **PROPOSED 层产物**：SC-001~SC-013 与 DEC-006 均为提案。
- 相关 DEC（DEC-001/002/003/006/009）保持 **OPEN 或 PROPOSED**，未经联合评审与项目所有者逐项批准不得进入 REVIEWED/APPROVED。
- **未裁定批准**：本文不含任何已批准设计结论；不得作为 G2 实施依据。
