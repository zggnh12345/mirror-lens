# D7 — 缓存、代理、断点续传与协议行为（G1-2 / Agent C）

- 文档性质：**PROPOSED 层专项设计**。本文所有规则与 DEC 均为提案，须经 G1-3 联合评审、反例验证与项目所有者逐项批准后进入 APPROVED；本文不裁定 OPEN 决策。
- 冻结基线：任务书 commit `1f72046f…` / blob `317d566b…` / 代码 `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`；计划书 §2（12 章节模板）、§3（编号 `CA-xxx`）、§8（反例）、§9（PASS 标准）。
- 负责决策：**DEC-007（跨 Endpoint 缓存续传，OPEN → 本文 PROPOSED）**，覆盖 G0 C-F02、C-F03；依赖 DEC-001/002/003/004/006/010（A/B 数据模型、`sources.id`、9 表归属、代次、认证边界、健康），依赖结论一律条件式。
- 上游证据：`docs/evidence/3.5.27/g0/`（VERIFY-MATRIX.md、c.md、OPEN-ITEMS.md）、`review/architecture-review.md`、`G1-EXECUTION-PLAN.md`。
- 不可推翻的既定事实：跨 Endpoint 的 `.part` 与缓存键隔离；X-ML-Source 流式换源观测（C-F02）；合成 digest 有意兼容（C-F03）；**不自动跨 Endpoint 拼接下载分片、不自动跨 Endpoint 续传**（任务书 §0 "本版本不应顺带实施"）。
- 交叉引用：D6（SC-xxx 凭据隔离）、D8（API-xxx 观测契约）、D1/D2/D4/D5。

---

## 1. 设计目标

### 1.1 解决什么

1. 冻结跨 Endpoint 缓存身份规则：Manifest/Blob 缓存键继续由 RegistryIdentity 与协议资源身份决定，**不得**混入 Node ID / Endpoint ID；Endpoint 切换不改变内容身份（任务书 §10.1，G0 S-02）。
2. 冻结 `.part` 与续传隔离：Endpoint A 切换到 B 时，A 的未完成 `.part` 不得被 B 复用；Range/ETag/验证器跨 Endpoint 不错误复用（G0 S-03）。
3. 冻结 X-ML-Source 流式换源观测语义（C-F02）：在不擅自改动既有响应头行为的前提下，给出"最初选中 vs 最终成功"的可判定观测方案，并明确不破坏既有客户端/监控依赖。
4. 冻结合成 digest 有意兼容（C-F03）：`X-ML-Digest: request` 的语义保持"按请求声明补齐"而非"验证"，外部消费边界明确。
5. 给出 A/B 两方案下缓存/续传/协议行为如何落地，不预选。

### 1.2 不解决什么

- 不实现缓存代码、不新增/修改生产 Schema、不迁移数据库（D2 范畴）。
- 不裁定 A/B；不定义代次/提交权（D4）、健康聚合（D5）、凭据判定（D6）、API 资源契约（D8）。
- 不改变既有 `X-ML-Source` 响应头的现状行为，除非项目所有者明确批准观测扩展（任务书 §2.5 R2.3-17）。
- 不把"有意兼容"改写为生产 Bug；不把设计缺口写成已发生缺陷。

---

## 2. G0 现状事实（引用 G0 证据编号与代码锚点）

| 事实编号 | G0 证据 / 锚点 | 现状结论 |
| --- | --- | --- |
| G0-S-02 | c.md §5 S-02；`internal/store/epoch.go:111-134` `RegistryCacheKey`/`ManifestCacheKey`；`:124-126` 注释明示只取规划期 Registry Endpoint（Scheme+CanonicalHost+EffectivePort），不含 Source/Endpoint/Node ID；Blob 键 `docker:b:<epoch>:sha256:…`；`gateway.go:1872-1873` ETag 内容 SHA256 跨源稳定 | 正向：缓存身份与回源 Endpoint 已隔离 |
| G0-S-03 | c.md §5 S-03；`stream.go:1014-1024 pickPartial`（仅接受 `p.URL==u.String()`，否则 `DropPartial`）；换源 `crossSource=true` + `:1005-1008` unverified→DropPartial；`watch.go:338-375 switchAcceptable`（只接受 206，`Content-Range` 严格 `start==sent && end==total-1 && tot==total`，verifier 强 ETag 一致/64 hex 兜底）；`midparallel.go:156-161`/`parallel.go:239`；`TestStreamSwitch*` 全 PASS | 正向：现有跨源拼接/续传/ETag 防线严格；多 Endpoint 下 URL/ETag 隔离属 G1 待冻结细化 |
| G0-C-F02 | VERIFY-MATRIX C-F02；c.md §2；`stream.go:551-557` 写 `X-ML-Source` 后 `WriteHeader(200)`；`:322-324` 初始源；`:561/562` 面板任务 `oneSource(tgt)`（`:1430-1435` 固定初始源）；`:694/722-727` 换源仅改内存 `plan.Source`；`gateway.go:421-425`/`registry.go:498` 缓冲路径在写头前设头正确；`registry_multi_origin_test.go:693-694` 缓冲路径 PASS；无流式头断言测试 | 部分成立（P2，设计+测试缺口）；流式换源后头停留最初源；任务书 §2.5/§11 列为 G1 待冻结观测项 |
| G0-C-F03 | VERIFY-MATRIX C-F03；c.md §3；`stream.go:1165-1181` 合成 digest；`:1290-1302 blobDigestFromPath`（前缀/长度/非法字符格式校验，不验响应体）；`registry_test.go:216-229 TestRegistryBlobRangeSynthesizesDigest` PASS；全仓 `X-ML-Digest` 仅 `:1179` 写入、无内部消费 | 成立（P2，有意兼容）；语义"按请求声明补齐"，非验证 |
| G0-S-06 | c.md §5 S-06；`X-ML-Source` 现状语义（镜像源名、回官方空、并行逗号拼接），不含 Node/Endpoint 维度；缓冲路径 PASS | 观测性设计项，G1 待冻结 |
| 任务书锚点 | §10.1/10.2/10.3 缓存身份/切换/失败关闭；§7.4 请求级切换与探测级切换分离；§2.5:651-652 `X-ML-Source` G1 待冻结；§11:2081 观测语义对齐 | 缓存身份与 Endpoint 隔离；不得反向写回；日志反映最终完成响应 Endpoint |

现状关键限定（c.md §0）：基线为单实体 `sources`，无 `endpoints`/`logical_nodes` 表；多 Endpoint 的 `.part`/缓存隔离是设计细化，不是已发生生产 Bug；既有流式换源行为在 G1 冻结前不得擅改。

---

## 3. 目标模型

### 3.1 身份四分离（缓存域）

| 身份 | 作用 | 是否进入缓存键 |
| --- | --- | --- |
| Blob 内容身份 | `sha256:…` digest，内容寻址 | 是（内容 digest） |
| Manifest 逻辑身份 | `RegistryIdentity` + repo + ref + accept | 是（规划期 Registry Endpoint 的 Origin） |
| Endpoint 网络身份 | Scheme + CanonicalHost + EffectivePort（实际拨号） | **否**（不进 Manifest/Blob 键；只用于 `.part` 绑定和观测） |
| Node/Source 逻辑身份 | 管理/共识单位 | **否**（不进缓存键） |
| 验证器 | ETag / Last-Modified / Content-Range / ExpectSHA | 适用范围限同一内容身份；跨 Endpoint 仅在严格校验通过后复用 |

### 3.2 缓存与续传的 A/B 双轨落地（条件式，不预选）

| 领域 | 方案 A 条件式落地（`sources`=Node + `source_endpoints` 子表） | 方案 B 条件式落地（`logical_nodes` + `sources`=Endpoint） |
| --- | --- | --- |
| Manifest 缓存键 | 若 DEC-001/002 冻结 `sources.id`=Node ID：键继续用规划期 Registry Endpoint 的 `ManifestCacheKey(epoch, scheme, host, port, repo, ref, accept)`；Endpoint id 不下沉到键 | 若 `sources.id`=Endpoint ID：键仍用规划期 Registry Endpoint Origin（与具体 Endpoint id 解耦）；不得因 `node_id` 加入键 |
| Blob 缓存键 | 内容 digest 不变（`docker:b:<epoch>:sha256:…`）；A 下改地址不产生新 digest | B 下 Endpoint 替换不改 digest；同内容跨 Endpoint 命中同一 Blob 条目 |
| `.part` 绑定 | 若 Endpoint 表为 `source_endpoints`：`.part` 绑定"当前实际拨号 URL + Endpoint id"双要素；换 Endpoint id 或 URL 变 → `DropPartial` | 若 Endpoint 为 `sources` 行：`.part` 绑定该 Endpoint 行的 Origin/URL；换 Endpoint（含同 Node）→ `DropPartial` |
| 跨 Endpoint 续传 | 两方案一致：不自动跨 Endpoint 续传；若显式启用请求级故障切换，只允许在 `switchAcceptable` 严格校验（206/Range/ETag/expectSHA）通过后续传，且以新 Endpoint 建立新 `.part` | 同左；`node_id` 不提供续传豁免 |
| X-ML-Source 观测 | 观测字段取值可按 DEC-001 决定暴露 Node 名还是 Endpoint 名；不破坏现状语义 | 观测字段可按 `node_id`/Endpoint id 区分；须先确认是否破坏既有客户端 |
| 合成 digest | 两方案一致：`X-ML-Digest: request` 保持有意兼容；不因 Endpoint 切换把"声明 digest"升级为"验证 digest" | 同左 |

> 条件式说明：以上均为 PROPOSED，落地取决于 DEC-001/002/003/004/006/010；本文不预选 A/B。

### 3.3 请求级切换与观测（C-F02 的处理方向）

- 方向 P1（本文 PROPOSED，待批准）：**冻结语义但不擅自改现状响应头**——明确 `X-ML-Source` 现状表示"最初选中的源"，流式换源后 HTTP 头因 `WriteHeader` 不可变而保留最初源；对"最终成功响应 Endpoint"另设**可判定观测渠道**（结构化日志 + 可选新响应头/Trailer，是否新增属 D8 契约，须项目所有者批准后方可变更）。
- 新增字段若获批，字段名/取值/兼容性由 D8 冻结；本文只要求"实际回源 Endpoint 必须在某处可观测为最终值，不得只记录初始 Endpoint"（任务书 §11:2081）。
- 面板任务 `oneSource(tgt)` 停留初始源属现状；目标为任务源列表记录最终 Endpoint（若观测扩展获批），否则以日志为准。

---

## 4. 规则定义（每条唯一编号 `CA-xxx`）

| 编号 | 规则 | 允许/禁止 | 依赖 |
| --- | --- | --- | --- |
| CA-001 | **缓存身份隔离**：Manifest/Blob 键只由 RegistryIdentity + 协议资源身份 + epoch 决定，禁止混入 Node ID、Endpoint ID、Endpoint URL | 禁止"同 Node 视为同内容"或"换 Endpoint 视为不同内容" | G0 S-02；任务书 §10.1 |
| CA-002 | **`.part` 绑定当前 Endpoint**：`.part` 只在 `URL == 当前上游 URL` 且 Endpoint 身份未变时可复用；换 Endpoint（含同 Node A→B）一律 `DropPartial` | 禁止跨 Endpoint 复用 `.part`、禁止自动拼接分片 | G0 S-03；任务书 §0 |
| CA-003 | **验证器严格复用**：跨 Endpoint 的 Range/ETag/Last-Modified 续传只在 `switchAcceptable` 通过（206、Content-Range 严格匹配、强 ETag 一致或 64 hex 全量兜底）后成立；否则丢弃并重取 | 禁止 200 中途接管、禁止区间/验证器不匹配仍续传 | G0 S-03；`watch.go:338-375` |
| CA-004 | **失败关闭写缓存**：Endpoint 切换后内容不一致、digest/Range 不匹配、响应体失败、认证目标错误、旧 Endpoint 迟到结果、代次失效时，不得把不完整/未验证数据写入正式缓存 | 禁止 `.part`/Blob/Cache Entry 被污染 | 任务书 §10.3；D4 代次 |
| CA-005 | **请求级切换与探测级切换分离**：请求级切换只更新任务票据 Endpoint 维度，不产生第二次 `roundRegister`、不改 Node 成员；切换结果不能证明长期健康 | 禁止混用两种"切换成功" | 任务书 §7.4；D4 |
| CA-006 | **X-ML-Source 现状保持**：缓冲路径在写头前设源名/空值；流式路径换源后头保持最初源属现状，冻结前不改；最终 Endpoint 通过可判定观测渠道记录 | 禁止擅自改既有响应头语义、禁止只记录初始 Endpoint（若观测扩展获批） | C-F02/S-06；任务书 §2.5 |
| CA-007 | **合成 digest 有意兼容**：`Docker-Content-Digest` 缺失且请求路径含合法 digest 时按请求声明补齐，并带 `X-ML-Digest: request`；语义为声明非验证，不对响应体做哈希 | 禁止把该头当已验证 digest 的内部消费 | C-F03；`stream.go:1165-1181` |
| CA-008 | **origin 与 URL 规范化**：`blobDigestFromPath` 保持前缀/长度/非法字符格式校验（`/?#` 拒绝）；Endpoint Origin 用 Scheme+CanonicalHost+EffectivePort 比较 | 禁止路径穿越式 digest 提取 | c.md §3 |
| CA-009 | **缓存隔离与认证联动**：带凭据回源的缓存条目不得因凭据/授权位变化而错误复用（授权位归 D6 SC-006）；凭证变更后的缓存有效性由 D6/D8 联动裁定 | 禁止把带凭据响应缓存为匿名可用或反之 | D6 SC-001/006 |
| CA-010 | **不自动跨 Endpoint 续传/拼接**：默认行为是丢弃并从头取；只有请求级故障切换且 CA-003 通过才继续，且不复用旧 `.part` | 禁止自动拼接多 Endpoint 分片 | 任务书 §0；G0 S-03 |

---

## 5. 状态转换

### 5.1 请求级 Endpoint 切换（流式）

- 前态：请求经 Endpoint A 开始，`plan.Source=A`，`X-ML-Source` 已在 `WriteHeader(200)` 时设为 A；`.part` 绑定 A 的 URL/身份。
- 事件：监控判慢 → `trySwitchWithSpeed` 选 Endpoint B。
- 后态：`plan.Upstream/Source` 更新为 B（内存）；旧 `.part` `DropPartial`；以 B 建立新 `.part`；若 `switchAcceptable` 通过则从 B 续传，否则从头。
- 数据变化：正式缓存条目不变（内容身份不变）；任务票据 Endpoint 维度更新（不二次 `roundRegister`）。
- 代次变化：无（请求级切换不改 Endpoint generation；D4 定）。
- 任务失效：A 的在途结果若迟到且代次/票据不匹配 → 拒绝写入（CA-004）。
- 通知：日志/Metrics 记录最终完成响应 Endpoint（CA-006 的可判定渠道）；若观测扩展获批，D8 定义新头/字段。

### 5.2 合成 digest 路径

- 前态：上游 307→CDN 落地响应无 `Docker-Content-Digest`。
- 事件：`copyHeader` 后检测空 digest 且请求路径含合法 digest。
- 后态：写 `Docker-Content-Digest=<请求 digest>` + `X-ML-Digest: request`。
- 数据变化：无缓存身份变化（内容身份仍按请求 digest 声明，非验证）。
- 代次/任务失效/通知：无。

### 5.3 合并/改址后的缓存

- 前态：Endpoint 地址变更或 Node 合并（D1/D3）。
- 事件：新 Endpoint 生效。
- 后态：旧 URL 的 `.part` 失效（`DropPartial`）；缓存键因用 RegistryIdentity 而不变；健康/验证器按新 Endpoint 重新建立。
- 代次变化：随 D4 的 Endpoint generation bump。
- 任务失效：旧 generation 的在途结果拒绝（CA-004）。
- 通知：无缓存清理（内容身份不变）；若 Node 合并改变 RegistryIdentity 归属，按 D1/D2 处理。

---

## 6. 事务边界

1. 本文不涉及数据库迁移事务（D2 负责）；**不新增需要事务的库内操作**。
2. 缓存写入与 `.part` 提升为正式条目的操作必须在同一逻辑操作内完成校验（CA-004）：校验未通过前不得提升。
3. 请求级切换的票据更新与 `.part` 丢弃必须在切换决策点原子完成（内存状态），不得出现"B 已开始但 A 的 `.part` 仍在"的中间态。
4. 禁止在缓存键计算中读取可变的 Node/Endpoint 身份（CA-001）；缓存键生成是纯函数，不依赖事务外状态。
5. 合成 digest 的头写入是响应出口的纯动作，不参与缓存事务；但不得把 `X-ML-Digest: request` 当作已验证签名来提升缓存信任级别（CA-007）。

---

## 7. 并发语义

- 两个请求同时命中同一 Manifest 缓存键但来自不同 Endpoint：因键不含 Endpoint，允许命中同一内容（CA-001）；但各自 `.part` 与验证器按各自 Endpoint 隔离（CA-002/003）。
- 换源与旧请求迟到：旧 Endpoint 的响应带旧 generation/票据，若代次失效或票据不匹配 → 拒绝写入（CA-004，与 D4 CC-xxx 一致）。
- 并发切换到 B 与切换到 C：以请求级切换决策点串行化；每次切换都 DropPartial 并重建，不得出现两个 `.part` 同时提升。
- 带凭据与匿名请求并发命中同一键：按 CA-009 与 D6 裁定；若授权不同，须防止跨信任级别的错误复用（具体隔离策略依赖 DEC-006，条件式）。
- 合成 digest 与验证器：同一响应若既有 `X-ML-Digest: request` 又有 ETag，按各自语义消费，不相互覆盖（CA-007）。

---

## 8. 失败处理（含 §8 反例场景）

### 8.1 超时 / 崩溃 / 回滚 / 重试

- 切换目标 B 超时/连接失败：丢弃 B 的 `.part`；不回滚到 A 的 `.part`（已 DropPartial），从可用 Endpoint 重新建立请求；缓存不写不完整数据（CA-004）。
- `.part` 校验失败（ETag/Range 不匹配）：`DropPartial` 并重取，返回失败关闭（CA-003）。
- 进程崩溃：`.part` 为临时文件，重启后按 CA-002 规则（URL/Endpoint 不匹配即丢弃）；不得把残留 `.part` 当有效续传点。
- 重试：重试请求重新执行 Endpoint 选择，不复用跨 Endpoint 的 `.part`；重试后的观测记录反映最终成功 Endpoint（CA-006）。

### 8.2 必覆盖反例（计划书 §8，逐项六要素）

#### 反例 C-A：Endpoint 切换到 B 不复用 A 的 `.part`（计划书 §8 "Endpoint A 切换到 B 不错误复用 A 的凭据或 `.part`"；本文必覆盖）

- **初始数据**：同一 Node 下 Endpoint A（`https://a:443/blobs/sha256:X`）与 B（`https://b:443/...`）；A 已下载 60% 的 `.part`（绑定 A 的 URL）；无验证器或验证器不匹配。
- **操作顺序**：① A 下载中断；② 请求级切换到 B；③ 尝试续传。
- **预期结果**：A 的 `.part` 被 `DropPartial`；B 从 0 开始或以 B 的验证器重新校验后才续传；绝不把 A 的 60% 与 B 的响应拼接。
- **不变量**：CA-002/003/004/010；跨 Endpoint `.part` 与验证器隔离；缓存身份不变。
- **测试方法**：单元测试断言 `pickPartial` 对 B 的 URL 返回丢弃；集成测试 A→B 切换后抓 `.part` 文件大小/校验和；`TestStreamSwitch*` 风格用例加跨 Endpoint 断言。
- **验收条件**：B 响应完成后内容 digest 正确；无 A 的字节出现在 B 的完成文件中；缓存条目未被污染。

#### 反例 C-B：跨 Endpoint 缓存隔离（本文必覆盖）

- **初始数据**：RegistryIdentity `r` 下 Manifest `repo:tag`；Endpoint A、B 均可回源；A 回源得到内容 X（digest X），B 回源得到内容 Y（digest Y，内容不同）。
- **操作顺序**：① A 回源写入 Manifest 缓存；② B 回源同一 `repo:tag`。
- **预期结果**：因缓存键只含 RegistryIdentity+repo+ref+accept，B 命中与 A 相同的键但内容身份（digest）不同 → 正确判定为内容不一致/失效，不得把 Y 当 X 交付；也不得因不同 Endpoint 而把相同内容当不同缓存条目。
- **不变量**：CA-001/004；缓存身份与 Endpoint 身份隔离；不同内容不得因同 Node 视为相同。
- **测试方法**：缓存键纯函数单测（不含 Endpoint id）；注入两 Endpoint 不同 digest，断言不命中错误条目；切换后 digest 校验。
- **验收条件**：无跨 Endpoint 内容污染；相同内容跨 Endpoint 命中同一条目；失败关闭而非交付错误内容。

#### 反例 C-C：X-ML-Source 流式换源观测（C-F02）

- **初始数据**：流式透传请求，初始 Endpoint A；客户端/监控依赖现有 `X-ML-Source` 语义（镜像源名/回官方空）。
- **操作顺序**：① `WriteHeader(200)` 设头为 A；② 流式体中切换到 B 并完成响应。
- **预期结果**：既有响应头保持 A（现状不可变，不擅改）；最终 Endpoint B 通过可判定观测渠道可见（若观测扩展获批，D8 定义新字段）；不得只在内存改 `plan.Source` 而无任何最终值记录。
- **不变量**：CA-006；未冻结前不改既有响应头；观测与任务书 §11:2081 对齐。
- **测试方法**：流式集成测试断言头保持 A；日志/新字段断言最终为 B；`TestStreamSwitch*` 补流式头与最终 Endpoint 断言（补测试缺口）。
- **验收条件**：既有客户端不受影响；最终 Endpoint 可独立判定；无"只记录初始 Endpoint"的残留。

#### 反例 C-D：合成 digest 有意兼容（C-F03）

- **初始数据**：上游 307 到 CDN，落地响应无 `Docker-Content-Digest`；请求路径含合法 `sha256:` digest。
- **操作顺序**：① 响应出口检测空 digest；② 按请求路径补齐并写 `X-ML-Digest: request`。
- **预期结果**：响应头含请求 digest + `X-ML-Digest: request`；内部无任何代码把该头当已验证结果（全仓 grep 仅一处写入）。
- **不变量**：CA-007/008；声明非验证；格式校验严格。
- **测试方法**：`TestRegistryBlobRangeSynthesizesDigest`（已 PASS）保留；补路径穿越/非法长度拒绝断言；grep 内部消费点。
- **验收条件**：兼容行为未被当作验证结果；不安全路径被拒。

#### 反例 C-E：Node 全部 Endpoint 失效（关联 D5）

- **初始数据**：Node 下 A、B 均失败；缓存中有该 Node 的历史条目。
- **操作顺序**：请求到达，尝试 A、B 均失败。
- **预期结果**：不写任何新缓存条目、不提升 `.part`；Node 聚合状态按 D5/DEC-010 冻结规则给出；无旧 Endpoint 迟到结果污染。
- **不变量**：CA-004/010；与 D5 口径一致，不由缓存成功与否反向推导健康。
- **测试方法**：注入双 Endpoint 失败 + 迟到旧结果，断言无缓存写入。
- **验收条件**：失败关闭；缓存与 `.part` 干净。

> 计划书 §8 其余反例归口：投票/提交/分母归 D4，凭据复用归 D6，迁移/WAL/R-09 归 D2，联合评审交叉核对。

---

## 9. 兼容策略

1. **旧缓存条目**：epoch=0 旧格式（`docker:manifest:…` / `docker:blob:…`）继续可读（G0 S-02）；不改键生成逻辑。
2. **既有流式头**：`X-ML-Source` 现状语义保持不变；新增观测字段须经项目所有者批准，由 D8 定义字段名与兼容性评估（先确认不破坏客户端/监控，任务书 §2.5:652）。
3. **合成 digest**：`X-ML-Digest: request` 为有意兼容，不废弃、不升级语义；外部客户端若忽略该标记属其风险，本文明确契约。
4. **`.part` 残留**：升级后残留 `.part` 因 URL/Endpoint 不匹配按 CA-002 丢弃；不提供跨 Endpoint 迁移工具。
5. **A/B 迁移**：缓存键不含 Node/Endpoint id，因此 A/B 模型切换本身不要求清缓存；Endpoint 身份变化只影响 `.part` 与观测。

---

## 10. 测试规格（引用验收矩阵编号；矩阵详情待 G1-4 填充）

| 测试 ID | 覆盖规则 | 方法 | 引用验收矩阵（待 G1-4 落实） |
| --- | --- | --- | --- |
| T-CA-01 | CA-001 | 缓存键纯函数单测：不含 Node/Endpoint id；相同内容跨 Endpoint 同键 | `acceptance/compatibility-matrix.md`（待建） |
| T-CA-02 | CA-002/003/010 | A→B 切换丢弃 `.part` + `switchAcceptable` 206/ETag/Range 矩阵 | `acceptance/compatibility-matrix.md`（待建） |
| T-CA-03 | CA-004 | 注入失败/迟到结果/代次失效，断言无缓存污染 | `acceptance/migration-failure-matrix.md` / 兼容性矩阵（待建） |
| T-CA-04 | CA-006 | 流式换源头断言 + 日志最终 Endpoint 断言（补 C-F02 测试缺口） | `acceptance/compatibility-matrix.md`（待建） |
| T-CA-05 | CA-007/008 | 合成 digest 兼容 + 路径穿越/非法格式拒绝 | `acceptance/security-test-matrix.md`（待建） |
| T-CA-06 | CA-005/009 | 请求级切换不二次注册 + 带凭据缓存隔离联动 D6 | `acceptance/concurrency-counterexamples.md`（待建） |

每条测试独立可判定；G1-4 主控汇总矩阵，本文不创建验收文件。

---

## 11. 决策记录

### 11.1 DEC-007（跨 Endpoint 缓存续传）——本文提 PROPOSED

- **问题描述**：C-F02（流式换源观测停留最初源）与 C-F03（合成 digest 有意兼容）如何在 Node/Endpoint 模型下冻结，且保证跨 Endpoint `.part`/缓存隔离。
- **可选方案**：
  - P1（本文 PROPOSED）：缓存键保持 RegistryIdentity 决定、`.part` 严格绑定当前 Endpoint、验证器严格复用、X-ML-Source 现状保持 + 最终 Endpoint 可判定观测、合成 digest 有意兼容。
  - P2（拒绝）：把 Endpoint id 加入 Manifest 缓存键——拒绝理由：违反 §10.1"Node/Endpoint ID 不得取代 RegistryIdentity/Manifest Key"，会把相同内容误判为不同。
  - P3（拒绝）：自动跨 Endpoint 拼接/续传——拒绝理由：任务书明确禁止自动跨 Endpoint 续传/拼接，且现有 `switchAcceptable` 只保证同 URL 换源。
  - P4（拒绝）：流式换源后直接改写 `X-ML-Source` 响应头——拒绝理由：HTTP 头在 `WriteHeader` 后不可变，且任务书列为 G1 待冻结项，未批准前不得擅改。
- **影响**：缓存键函数、`.part` 生命周期、流式观测渠道、合成 digest 头；依赖 D1/D2/D4/D6/D8。
- **相关 G0 证据**：C-F02/C-F03、S-02/S-03/S-06。
- **依赖**：DEC-001/002/003/004/006/010（条件式，不预选）。
- **最终批准状态**：**PROPOSED**（未 REVIEWED/APPROVED）。

### 11.2 不在本文裁定的决策

DEC-001/002/003/004/006/010 保持 OPEN/待联合评审；X-ML-Source 是否新增对外字段由 D8 + 项目所有者裁定，本文不批准。

---

## 12. 交叉约束（显式交叉引用）

- **D1（DM-xxx）**：Endpoint 实体与地址身份（DEC-001/009）决定 CA-002 的 `.part` 绑定要素；缓存键不含该身份（CA-001）。
- **D2（DB-xxx）**：A/B 表结构不进入缓存键，故缓存无需随迁移清空；若 D2 改变 epoch 语义须同步 CA-001。
- **D4（CC-xxx）**：请求级切换的票据更新、代次失效与旧结果拒绝（CA-004/005）依赖 D4 的 CC-xxx；本文不定义提交权。
- **D5（CO-xxx）**：CA-004/反例 C-E 与 D5 健康口径一致；不因缓存成功/失败反向写回健康（任务书 §11）。
- **D6（SC-xxx）**：CA-009 与 D6 SC-001/006 联动；合成 digest 的 `X-ML-Digest: request` 不被 D6 当验证结果消费。
- **D8（API-xxx）**：X-ML-Source 的新字段/观测渠道、日志/Metrics 中"最终 Endpoint"契约由 D8 冻结；本文 CA-006 要求"可判定观测"但不预选字段名。
- **联合评审分歧点**（需主控组织 A/B/C 与项目所有者拍板）：
  1. X-ML-Source 是否新增对外字段（新响应头/Trailer）及其兼容性评估——依赖 DEC-007 与 D8 联合裁定；本文只冻结"现状保持 + 最终 Endpoint 可判定观测"。
  2. 合成 digest 的 `X-ML-Digest: request` 是否作为正式对外契约写入文档——影响外部客户端期望。
  3. 带凭据响应与匿名响应的缓存隔离粒度（CA-009）依赖 DEC-006 的授权位载体与 D2 迁移，需联合评审。

### 文档末尾状态声明

- 本文为 **PROPOSED 层产物**：CA-001~CA-010 与 DEC-007 均为提案。
- 相关 DEC（DEC-001/002/003/004/006/007/010）保持 **OPEN 或 PROPOSED**，未经联合评审与项目所有者逐项批准不得进入 REVIEWED/APPROVED。
- **未裁定批准**：本文不含任何已批准设计结论；不得作为 G2 实施依据。
