# G-A 独立只读审查 — Endpoint×Host 关系的生命周期语义与状态转换

> 性质：只读审查。依据冻结代码 `7a3985ca`（隔离工作区 `consolidated-audit`，工作树相对 HEAD 只有历史审计用未跟踪文件，代码树等于基线）、任务书 `1f72046` / blob `317d566b`、A 票据契约 `A-DESIGN-RECORD.md`。**不改任何仓库文件、不推进 DEC/G1、不预选定实现载体、不替决策者裁决。**
> 唯一写入：`/opt/data/cache/scratch/3.5.27-review/decision0-reviews/G-DESIGN-A.md`。
> 证据标签：【代码事实】= 冻结代码可复核行；【任务书要求】= 任务书行号；【已批准 DEC】= decision-register 已登记；【技术建议】= 本审查的分析意见，无约束力；【待裁决】= 必须留给 G/决策者，不在本文件闭合。

---

## 0. 核心问题的直接回答

**问题**：同一 Endpoint×Host 关系删除后重建，如何保证旧任务永远无法获得新关系写入权（关系语义视角）？

- 【代码事实】冻结代码中关系身份就是 `(source_id, host)` 复合键：`source_host_caps` PK `(source_id,host)`（`canonical.sql:77-88`）、`source_realm_policy` PK `(source_id,host)`（`canonical.sql:64-72`）、`registry_host_recovery` PK `(source_id,family,scope)`（`canonical.sql:289-303`）。`RemoveSourceHost` 物理删除 caps / policy / health_scope / recovery 四行（`hostcaps.go:522-545`），`AddSourceHost` 以同一 `(source_id,host)` 重新 UPSERT（`hostcaps.go:429-443`）。**旧关系与新关系的持久化身份完全相同。**
- 【代码事实】重建后各代次字段的实测行为：policy 行被删后重新 INSERT，`policy_gen` 从 **1** 重新起算（`hostcaps.go:435-443`，VALUES 中写死 `1`；仅 ON CONFLICT 分支才 `+1`）；`registry_host_recovery.gen` 取 Host 级 `registry_host_gen.gen`（`hostcaps.go:469-476`），凭据没轮换则该值不变；`registry_host_gen` 本身没有 `source_id` 且未被 `RemoveSourceHost` 删除（`canonical.sql:305-310`）。`source_host_caps` 没有任何关系级代次列。
- 【代码事实 / 任务书要求】A 已冻结 `relation_gen` 为**必需守卫字段**，但明确「载体/初值/递增/删除重建语义属 G」（`A-DESIGN-RECORD.md:48,83,115`）；任务书 §5.3 L1139 要求「Recovery/generation 必须与它保护的证据表同粒度，不能一张 Host 级代次保护 Endpoint 级证据」。
- 【技术建议】因此结论是：**冻结代码本身不具备该保证**。要确保「旧任务永远无法获得新关系写入权」，必须存在一个与关系生命周期绑定、且在删除—重建之间**单调递增、绝不复位、绝不随关系行物理删除而丢失**的关系代次，并作为提交守卫参与线性化校验（`A-DESIGN-RECORD.md:53-66`）。该代次的载体、初值、递增点、删除/重建语义**本审查不裁定**（见 §5、§6）。

---

## 1. 关系生命周期状态转换表

说明：「新关系生命周期」指关系身份是否改变（旧任务应因身份不符被拒），不等同于「同一生命周期内的证据失效/重探」。表中「关系代次预期影响」只写语义约束，不指定字段载体。

| # | 场景 | 锚点 | 是否开启新关系生命周期 | 对关系代次的预期影响 | 层级 |
|---|---|---|---|---|---|
| 1 | 首次创建关系 | `hostcaps.go:395-485`（AddSourceHost：同事务写 caps/policy/health/recovery + 事件）；`canonical.sql:77-88,64-72,289-303` | 是：从「无关系」到「有关系」，身份 `(source_id,host)` 首次存在 | 关系代次必须取一个确定的初值并与该次创建绑定；初值语义属 G | 【代码事实】+【待裁决】 |
| 2 | 删除 Host 关系 | `hostcaps.go:488-554`：DELETE caps(522-524)、source_health(527-536)、policy(537-539)、health_scope(540-542)、recovery(543-545)；事件 546-548 | 是：旧关系身份终止 | 关系代次**不得因关系行删除而丢失或复位**；必须保留「已终止」事实，使旧代次永不被新关系重用。当前代码全部物理删除，无 tombstone，无代次留存 | 【代码事实】+【待裁决】 |
| 3 | 同 Endpoint 同 Host 重建 | `hostcaps.go:429-443`（UPSERT caps 仅 `enabled=1`；policy 重建写 `policy_gen=1`）；`hostcaps.go:451-476`（清 health_scope、recovery 置 initial、新行 gen=`registry_host_gen.gen`） | 是，但**当前代码把它当成同一个身份**——这是 ABA-1 的根因 | 必须相对于同 `(source_id,host)` 的**上一次生命周期**单调递增；不得复用旧代次。当前代码无此机制：policy_gen 回到 1、recovery.gen 不变 | 【代码事实】+【待裁决】 |
| 4 | Endpoint 禁用后启用（per-host enable） | `hostcaps.go:311-392`：仅改 `enabled`(349-352)；`enabled=true` 时 `policy_gen+1`(353-358)、非 docker/ghcr 清 health_scope 并把 recovery 置 initial(359-369)、docker/ghcr 删 source_health(370-378) | 语义分歧：代码把它当**同一关系的状态切换 + 证据 epoch 推进**，不是新身份 | 至少应使旧探测结果失效（代码已 bump policy_gen）；是否同时递增关系代次属 G 裁定。禁止把「启用」默认解释成新关系身份，否则 enable/disable 会无界增代 | 【代码事实】+【待裁决】 |
| 5 | Node 禁用后启用 | `host.go:618`（ListDueHostProbes 过滤 `s.enabled=1`）；任务书 L1308、L1191；A-DESIGN-RECORD.md:46,81（node_gen 正交层） | 否：Node 级状态变化，不改变 Endpoint×Host 关系身份 | 由 node_gen 负责使该 Node 全部 Endpoint 旧任务失效；relation_gen **不得**承担 Node 级失效，三层正交（A-DESIGN-RECORD.md:78-85） | 【代码事实】+【任务书要求】+【待裁决（G 只需确认边界，不重定义 node_gen）】 |
| 6 | Endpoint 改址（DEC-009） | 【代码事实】冻结实现 `host.go:201-259`：原地 `UPDATE sources SET base_url,probe_at=0,status`(234-237)、DELETE 全部 realm policy(238-241)、非 Mismatch 的 caps 重置(242-247)、DELETE checks(251-253)；**明确不重置 registry_host_recovery（F6，L200）**。【已批准 DEC】DEC-009 要求 tombstone + 新 Endpoint 身份，旧地址不继承健康/探测/.part，退役不触发 CASCADE 误删（`decision-register.md:114-123`） | 按 DEC-009：是——旧 Endpoint 退役、新地址新建 Endpoint ID，关系归属随新 Endpoint 身份改变。**冻结代码尚未实现该 DEC（仍是原地 UPDATE）** | 新 Endpoint 下的关系属于新生命周期；旧任务应因 `endpoint_id`/`endpoint_gen` 不符被拒，relation_gen 不应替代 Endpoint 身份判定。两者正交 | 【代码事实】+【已批准 DEC】+【技术建议】 |
| 7 | Endpoint 物理删除 | `canonical.sql:65,78,279,290`（四表 `REFERENCES sources(id) ON DELETE CASCADE`）；DEC-009 边界：退役≠物理删除，退役不得触发旧 `source_id` 的 CASCADE 删除（`decision-register.md:118-119`）；任务书 L1307、L1312、L1821 | 是：Endpoint 身份消失；重新添加相同 Origin 按 DEC-009/任务书应产生**新 Endpoint ID**，不是复活旧 ID | 旧关系随 Endpoint 身份终止；新 Endpoint 的关系是新生命周期。待裁决：关系身份是否允许在同一 `(node,host)` 上被物理删除后复用 | 【代码事实】+【已批准 DEC】+【任务书要求】+【待裁决】 |
| 8 | 凭据轮换 | `host.go:450-505`（ApplyCredChanges / bump：递增 `registry_host_gen.gen`、写摘要、清能力结论）；`canonical.sql:305-310`（PK=host，Host 级）；A-DESIGN-RECORD.md:49,84（Host 级 gen 只作新鲜度输入，不单独保护 Endpoint×Host Recovery） | 否：不改变关系身份 | credential_gen 独立递增并使旧凭据快照失效；relation_gen 应在credential维度上保持正交，不应因纯凭据轮换而递增。凭据变化后的 Recovery 重置集合归 B（A-DESIGN-RECORD.md:110） | 【代码事实】+【技术建议】+【待裁决（B 的范围）】 |
| 9 | Realm policy 修改 | `hostcaps.go:435-443`（Add 写/递增 policy_gen）、`353-358`（enable +1）、`596-600`（ResetSourceHostVerdict +1，注释明确「policy_gen 同时充当探测 epoch」）、`host.go:140-154`（SetRepoHost +1，缺行则 seed）、`238-241`（ChangeEndpoint 直接 DELETE 全部 policy）；A-DESIGN-RECORD.md:50,95-96（PolicyState/Gen/Digest，含 Absent 显式比较） | 否：策略变更是同一关系内的证据 epoch 推进，不是新关系身份 | policy_gen/digest 负责 Realm 新鲜度；**不得把 policy_gen 当 relation_gen 用**——重建场景下它会复位（见 §2、§4 反例 2） | 【代码事实】+【技术建议】 |

补充代码事实：`ListDueHostProbes`（`host.go:598-644`）的待探测集合以 `source_host_caps` 为主表 JOIN policy，过滤 `s.status<>'archived'`(615)、排除 docker/ghcr(616-617)、`s.enabled=1`(618)、`c.enabled=1`(619)、`c.effective_status<>'Mismatch'`(620)、非 hard-excluded(621-623)，并把 `COALESCE(g.gen,0)` 与 `COALESCE(p.policy_gen,0)` 带入任务(610,638)。即缺 policy 行时 gen 以 0 参与；A 已要求废止 `HasPolicyGen=false` 旁路、用显式 Absent 状态比较（`A-DESIGN-RECORD.md:95-96`）。ChangeEndpoint 不重置 recovery（F6，`host.go:200`），因此「地址变了但 recovery 仍在」是合法冻结事实，不能据此推断旧任务仍可写。

---

## 2. 两种 ABA 必须严格区分（不得混为一谈）

### ABA-1：同 Endpoint ID 下删除重建相同 Host 关系
- 身份链：`RemoveSourceHost(source_id, host)` → 删四张表 → `AddSourceHost(同一 source_id, 同一 host)` → 同 `(source_id,host)` 重新出现（`hostcaps.go:488-554` 与 `395-485`）。
- Endpoint 身份、node_gen、endpoint_gen、credential_gen（Host 级）**全部不变**；policy_gen 复位为 1；recovery.gen 沿用 Host 级凭据代次。
- 风险：任何「以 `(endpoint_id, host)` 为唯一关系身份 + 只校验上述 gen」的守卫，都无法区分旧关系任务与重建后的新关系任务。这是本审查的核心缺口，正是 `relation_gen` 要解决的维度（`A-DESIGN-RECORD.md:48,59`）。
- 归属：关系身份/代次语义属 **G**；A 只冻结「relation_gen 为必需守卫」（同文件 :83）。

### ABA-2：旧 Endpoint 退役后，相同 Origin 的新 Endpoint ID
- 身份链：旧 Endpoint tombstone（`decision-register.md:116,119`）→ 新地址新建 Endpoint ID；重新添加相同 Origin 也应使用新 Endpoint ID 或新 generation（任务书 L1312、L1821、L1938）。
- Endpoint **身份本身改变**，因此 `endpoint_id` + `endpoint_gen` 守卫天然可区分；`A-DESIGN-RECORD.md:53-62,90` 要求提交时同时验证 Endpoint 身份、启用状态、endpoint_gen、当前 BaseURL/Origin。
- 关键差异：ABA-2 由 Endpoint 身份层解决；**ABA-1 无法靠 Endpoint 身份层解决**（Endpoint 身份未变），必须靠关系生命周期维度。
- 【技术建议】任何把两类 ABA 合并为一个「代次」的方案都应判为不合格：它要么让 Endpoint 变更无法精确拒绝旧任务（违反任务书 L1316-1321 双层不可互替），要么让关系重建无法拒绝旧任务（ABA-1 未闭合）。

---

## 3. 关系代次与四类 gen 的语义边界（禁止混同）

依据 A-DESIGN-RECORD.md:78-85「四种代次的正交关系」、§2 表（:38-51）、任务书 §5.4（L1143-1172）、§6.4（L1292-1323）、§5.3 L1132/1136-1139。

| 代次 | 失效维度 | 粒度（冻结代码事实） | 与 relation_gen 的关系 |
|---|---|---|---|
| `node_gen` | Node 生命周期/配置变化（改名、改 Host 集合、禁用、删除） | 冻结代码 0 命中；A 定义为新字段（`A-DESIGN-RECORD.md:46,81`；DEC-004 OPEN） | 正交。Node 禁用不得用 relation_gen 顶替；relation_gen 不得承担 Node 级失效 |
| `endpoint_gen` | Endpoint 生命周期/配置变化（改 Origin、删除、禁用） | 冻结代码 0 命中（同文件 :47,82；DEC-004 OPEN） | 正交。ABA-2 由它 + endpoint_id 解决；ABA-1 中它不变，不能顶替 relation_gen |
| `credential_gen` / digest | 凭据状态变化 | `registry_host_gen` PK=host，Host 级全局（`canonical.sql:305-310`；`host.go:450-505`） | 正交且粒度不同：Host 级 gen 不能单独保护 Endpoint×Host Recovery（A-DESIGN-RECORD.md:49,84；任务书 L1139） |
| `policy_gen` / digest / state | 本次 Endpoint 实际使用的有效 Realm policy（含 Absent） | `(source_id,host)` 行 `policy_gen`（`canonical.sql:69`）；多处 +1 或 DELETE 重建 | 正交。policy_gen 是 Realm 新鲜度 epoch，代码实测会在 delete-recreate 时复位（§4 反例 2），不能当关系代次 |
| **`relation_gen`** | **Endpoint×Host 关系生命周期（删除/重建/身份替换）** | 冻结代码**不存在**此列；A 仅冻结为必需守卫字段，载体/初值/递增/删除重建语义属 G（`A-DESIGN-RECORD.md:48,83,115`） | 本审查主题。不得与上述任何一维互替 |

【技术建议】提交守卫应同时覆盖 A-DESIGN-RECORD.md:53-66 列出的全部字段（Node 身份+node_gen、Endpoint 身份+启用+endpoint_gen、BaseURL/Origin 双快照、relation_gen、policy state/gen/digest、credential gen/digest、attempt），且失败时 Recovery 全字段不变（:64）。关系代次只是其中一维，不能收缩其他守卫。

---

## 4. 候选关系语义方案的反例与失败条件（至少两个；本审查不选定）

以下方案均为【待裁决】候选，列出**真实反例**与**失败条件**，用于 G 裁定时排除，不构成推荐落地。

### 方案 1：复用 `(endpoint_id, host)` 行加一列 `relation_gen`，随 Add/Remove 递增
- 反例：`RemoveSourceHost` 物理 DELETE caps/policy/recovery（`hostcaps.go:522-545`），该列随行消失；随后 `AddSourceHost` 重新 INSERT，列取初值（例如 1）。旧任务携带关系代次 1，新关系也是 1 → 旧任务通过守卫。
- 失败条件：**任何在关系终止时删除代次载体的路径**（当前 `RemoveSourceHost`、以及 Endpoint 物理删除触发的 `ON DELETE CASCADE`，`canonical.sql:65,78,279,290`）。只要代次随关系行消失，ABA-1 必然复现。

### 方案 2：直接把 `policy_gen` 当关系代次
- 反例：`RemoveSourceHost` 删除 policy 行（`hostcaps.go:537-539`）；`AddSourceHost` 重新 INSERT 时 VALUES 写死 `policy_gen=1`（`hostcaps.go:435-443`）。旧关系任务在重建前持有 policy_gen=1，重建后新关系也是 1；若守卫只比较 policy_gen，旧任务获得写入权。
- 失败条件：**policy 行被删除后重建**（ABA-1 的必经路径），或 `ChangeEndpoint` DELETE 全部 policy（`host.go:238-241`）后重新 seed。另：policy_gen 会被 enable/reset/SetRepoHost 频繁 +1（`hostcaps.go:353-358,596-600`；`host.go:140-154`），把它当关系代次会让普通策略编辑无端"换代"，且不能表达「同一关系内策略变更」。

### 方案 3：把 `registry_host_recovery.gen` 当关系代次
- 反例：recovery.gen 来自 Host 级 `registry_host_gen.gen`（`hostcaps.go:469-476`；`host.go:168-184`），PK=`host`（`canonical.sql:305-310`）。同一 Host 下不同 Endpoint/不同关系共享同一个 gen。删除重建关系但不轮换凭据时，gen 不变 → 旧任务通过。
- 失败条件：**关系删除重建而凭据未轮换**。此外该方案直接违反任务书 L1139「不能一张 Host 级代次保护 Endpoint 级证据」与 A-DESIGN-RECORD.md:49「Host 级 generation 不得单独保护 Endpoint×Host Recovery」。

### 方案 4：把 `endpoint_gen` 当关系代次
- 反例：ABA-1 中同一 Endpoint ID 删除再添加同一 Host，Endpoint 生命周期没有任何变化，endpoint_gen 不变；旧任务携带的 endpoint_gen 仍匹配。
- 失败条件：**关系级变化未伴随 Endpoint 身份/配置变化**。且违反 A-DESIGN-RECORD.md:78-85 的「不可互替」以及任务书 L1316-1321 的双层守卫要求。

### 方案 5：关系身份改为「每次创建分配永不复用的新关系 ID / tombstone 关系」（语义类比 DEC-009）
- 反例：若实现只在现有 `(source_id,host)` 键上"逻辑标记"旧关系为 tombstone，但新关系仍写回同一键、且守卫只比较该键存在性而不比较 tombstone 代数，则旧任务仍可写；更糟的是若 tombstone 行被后续清理或 CASCADE 删除，代数丢失。
- 失败条件：**新关系复用旧关系身份的任何路径**，或 tombstone/代次记录被 CASCADE/清理删除。该方案还牵动任务书 §5.3 L1129-1130（PK 是 `(node_id,host)` 还是 `(endpoint_id,host)`）、DEC-003 CASCADE 边界（OPEN）与迁移（任务书 L1838-1861），属 Schema/迁移级爆炸半径，**本审查不预选**。

【技术建议（不裁决）】从反例可见，一个可行关系语义至少必须满足：①代次与关系生命周期绑定但不随关系行物理删除而丢失；②在同一关系身份上的每次重建单调递增；③在 Endpoint/Node/凭据/策略维度上保持正交。满足方式（专用列 / 独立表 / 关系 ID / tombstone 行等）及其初值、递增点、锁序、迁移与 CASCADE 边界，均属 G 与 DEC-004/003 的裁定范围。

---

## 5. 证据分层清单

- 【代码事实】`hostcaps.go:311-392 / 395-485 / 488-554 / 557-629`；`host.go:78-186 / 201-259 / 450-505 / 598-644`；`canonical.sql:64-72 / 77-88 / 278-287 / 289-303 / 305-310`。冻结代码树已核对等于 `7a3985ca`（`git diff --stat 7a3985ca..HEAD -- internal cmd go.mod` 为空）。
- 【任务书要求】§5.3 L1123-1141（尤其 L1132、L1136-1139）；§5.4 L1143-1172；§6.4 L1292-1323（L1312、L1316-1321）；§6.5 L1325-1355；§3.1 L683/700；§9.5 L1938。
- 【已批准 DEC】DEC-009 tombstone + 新 Endpoint 身份（`decision-register.md:114-123`）；DEC-001=A、DEC-002 四角色拆分（同文件 :93-112）；批准权边界（同文件 :51-56）。
- 【A 已冻结契约】`A-DESIGN-RECORD.md:5,11-15,38-51,53-66,78-85,94-96,105-116,123-135`；尤其 relation_gen「A 只冻结为必需守卫字段；载体/初值/递增/删除重建语义属 G」(:48,:83,:115)。
- 【技术建议】§0 结论、§1「关系代次预期影响」列、§4 方案排除理由、§3 正交边界说明——均为分析意见，不授权实现。
- 【待裁决】relation_gen 的载体/初值/递增/删除重建语义；enable/disable 是否算新关系生命周期；物理删除后关系身份能否复用；tombstone 与 CASCADE 的边界（DEC-003 OPEN）；与 DEC-004（node_gen/endpoint_gen 持久化字段）的对齐。以上均不在本文件闭合。

---

## 6. 边界声明

- 本审查未修改生产代码、测试、Schema、DB、任务书、decision-register 或任何状态文件；未提交、未推送。
- 未推进 DEC/G1 状态；未选定实现载体；未替决策者裁决任何 OPEN 项。
- 除本文件外未写入任何文件。
