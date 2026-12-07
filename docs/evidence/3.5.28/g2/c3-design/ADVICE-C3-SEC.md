# Mirror Lens 3.5.28 G2-C3（R-06）安全与契约设计建议

- 报告性质：独立【安全与契约】设计建议；只读取证，不实施、不 commit、不关闭 Finding。
- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- 取证 HEAD：`7116a4799bb1392989bd9da5fe45f527f64a4fea`
- 生产代码等价基线：`e2789f6`（其后仅 docs）
- `git status --porcelain`：空（2026-12-07 只读核对）
- 日期：2026-12-07（CST）
- 结论：**可实施（附边界）**。边界内可先落地“空表、exact、ASCII-only、仅官方 B 类”的 fail-closed 机制；任何非空生产条目、suffix、candidate allowlist、C/External、IDNA、运行时开关都必须另立所有者裁决。
- 关闭声明：本报告不关闭 R-06。R-06 只能由独立 Reviewer 对“实现提交 + 具名测试 + 证据 + 最终代码 SHA”复核后关闭。R-09 只可关闭 ASCII-only/443/IP/exact 子项；按 D2=1，IDNA 子项继续保持未完成，不得写成 R-09 全部关闭。

---

## 0. 结论摘要

### 0.1 可实施的核心（不需要新 Schema、配置键或依赖）

1. 新增独立 `internal/redirecttrust` 包，作为运行时 allowlist 的唯一权威代码数据源。
2. C3 生产表默认 **0 条**；空表、缺失键、加载失败、未知 `scope`/`kind`、未命中，全部拒绝。
3. 只做 **官方 scope、`source_id=0`、`kind=cdn`、`match_type=exact`** 的 B 类查询；候选跨 Origin 在查表前继续按 GW-02 拒绝；C/External 不产生、不放行。
4. 新增一个严格 ASCII-only 的目标 Host 规范化函数，覆盖 allowlist 输入、比较、实际出站目标三个边界；不引入 IDNA，不做隐式 IDNA 转换。
5. 只在 `classifyOfficialRedirect` 的非 O 分支接入 allowlist；O/A/disabled/retired/Unknown 的 C2 语义不变；候选分支不改。
6. 新增 `RedirectBasisAllowlist`，生产不再产生 `legacy_cdn` 依据；`bindRedirectTarget` 对 CDN 只接受 allowlist 依据。
7. 拒绝日志复用 D3 字段口径，只记录原因、源 Registry、当前/候选 Origin、命中规则；不记录 Token、凭据、Cookie、Authorization、签名 Query。

### 0.2 必须所有者裁决后才能启用的项（不是空表机制的阻塞项）

| 项 | 为什么需要裁决 | C3 默认处理 |
|---|---|---|
| 任何非空生产 allowlist 条目 | D1：真实 CDN Host 必须逐项取证、逐项批准、按 Registry 灰度；现有文档 Host 只是线索 | 表保持 0 条；未获批准前接受跨 Origin 失败 |
| `match_type=suffix` / `*.` | D1：不得通过通配符或宽泛 HTTPS 规则绕过；suffix 会授权未逐项取证的 Host | C3 加载器拒绝 suffix 条目；只实现 exact |
| candidate scope allowlist | D3=4：维持 GW-02，候选跨 Origin 一律拒绝，不因同 Node/同 Registry/生命周期自动放行 | 候选分支不查表；候选项即使存在也不生效 |
| `kind=external` / C 类 | 任务边界：C/External 仍按 GW-02 拒绝；外部 Host 无逐项证据 | 数据模型保留 `external` 枚举，但运行时永不产生 C 类 |
| IDNA / Unicode Host | D2=1：ASCII-only、fail-closed、不新增 IDNA 依赖 | 非 ASCII 一律拒绝；`xn--` 仅作普通 ASCII，不转换 |
| 运行时启用/关闭开关或新配置键 | 会新增配置键，属于自动停止条件；空表本身已是安全 kill switch | 不新增；用“删条目/保持空表”实现回滚 |
| 大小写/尾点是否按字面严格拒绝 | R0.26 文本要求“去一个尾点、转小写”；本任务要求“明确拒绝尾点/大小写”存在表面冲突 | 本建议：尾点拒绝、大小写归一；见 §3.4，若所有者要求兼容需记录偏差 |

---

## 1. 裁决输入、范围与不作为项

### 1.1 所有者正式裁决（必须逐字遵守的边界）

- **D1=1**：空表、未命中均拒绝；真实 CDN Host 必须逐项取证、逐项批准，按 Registry 灰度；现有取证文档中的 Host 只是线索，不得直接作为批准条目；未获批准前接受对应跨 Origin 请求失败；不得通过通配符或宽泛 HTTPS 规则绕过。
- **D2=1**：本轮 ASCII-only、fail-closed；不新增 IDNA 依赖；不允许在其他代码边界隐式执行 IDNA 转换。
- **D3=4**：维持 GW-02 候选跨 Origin 拒绝；不因同 Node/同 Registry/生命周期关系自动放行；拒绝观测不得记录 Token/凭据/敏感请求头。
- **D4=1**：按 `R-07 → R-13 → R-03` 三批；C3 最后实现 allowlist/规范化/拒绝规则，不能把 C3 行为提前混入 C2。

### 1.2 当前状态（只读取证）

| 项 | 状态 | 证据 |
|---|---|---|
| C1（R-07/R-13） | CLOSED | `G2-EXECUTION-QUEUE.md:44` |
| C2（R-03） | CLOSED（仅 C2 范围） | `G2-EXECUTION-QUEUE.md:45`；第三轮两路复核 PASS |
| C3（R-06） | 待启动 | `G2-EXECUTION-QUEUE.md:46` |
| 运行时 Redirect allowlist | 不存在 / 0 条可靠条目 | `docs/evidence/3.5.28/redirect-trust-allowlist.md:15-41` |
| 官方跨 Origin 现状 | 非 O 一律当 legacy CDN 放行 | `internal/gateway/redirect_classify.go:45-46`；`gateway.go:747-765` |
| 候选跨 Origin 现状 | GW-02 拒绝 | `gateway.go:771-798` |
| 测试实跑 | 本轮未执行；引用 C2 复核记录 | `REVIEW-G3C-B.md:49` 记录两包 `ok`，不是本轮结果 |

### 1.3 明确不作为项

- 不修改 C2 的候选 A 类、disabled/retired/Unknown 分类、O 快照恢复、snapshot 写回与 no-reauth 顺序。
- 不实现 C 类、不实现 candidate allowlist、不实现任何 Unicode/IDNA 放行。
- 不写配置、DB、Schema、迁移；不新增依赖；不改 `go.mod`/`go.sum`。
- 不把 `docs/evidence/3.5.28/redirect-trust-allowlist.md` 当作运行时配置源；它只是取证记录。
- 不把测试夹具 `cdn.example`、`evil.example`、`mirror.example` 写入生产表；它们全部 `UNVERIFIED`（`redirect-trust-allowlist.md:45-54`）。

---

## 2. 信任键与语义

### 2.1 四元组键

运行时查询键固定为：

```text
(scope, source_id, logical_host, kind)
```

| 字段 | 类型/取值 | 定义与不变量 | C3 行为 |
|---|---|---|---|
| `scope` | `official` / `candidate` | 条目作用域。`official` 必须且只能 `source_id=0`；`candidate` 必须且只能 `source_id>0`。禁止空值、`all`、`all_candidates` | 只查 `official` |
| `source_id` | `int64` | `0` 表示官方直连；`>0` 表示具体候选源；禁止负数；禁止“空表示全部” | 只查 `0` |
| `logical_host` | ASCII 小写 Registry 逻辑 Host | 必须来自不可变 `RegistryRequestIdentity.LogicalHost()`，即 `registryhost.Normalize()` 的结果（如 `docker.io`、`ghcr.io`、`quay.io`）；不是 `to.Host`、不是 `from.Host`、不是 `p.LogicalHost`，跨跳不得重新推导 | 用 `rid.LogicalHost()` |
| `kind` | `cdn` / `external` | B 类与 C 类的两个独立集合；不得跨 kind 回退；未知 kind 拒绝 | 只查 `cdn` |
| `host_pattern` | 规范化后的 ASCII DNS 名 | 精确 Host；不含端口、userinfo、path、query、IP、通配符；必须是 canonical 形式 | exact 比较 |
| `match_type` | `exact` / `suffix` | C3 只允许 `exact`；`suffix` 预留给未来 DEC，加载时拒绝 | 只实现 exact |
| `evidence_ref` | 字符串 | 取证文档锚点/样本 ID；生产条目必填 | 表为空，暂无 |
| `approved_by` / `approved_at` | 字符串 | 所有者逐项批准记录；生产条目必填 | 表为空，暂无 |
| `test_name` | 字符串 | 对应该条目的具名测试 | 表为空，暂无 |

补充规则：

1. **`logical_host` 是 Registry 身份，不是目标 Host。** 不允许用当前 CDN Host、第二跳 Host、`from.Host`、`to.Host`、`r.URL.Host` 选择 allowlist；任务书 §5.7.2 的“禁止”条款必须保留。
2. **`source_id` 与 `scope` 必须互相校验。** 加载时 `official` + `source_id!=0` 或 `candidate` + `source_id<=0` 直接判为非法条目，整表加载失败或该条目拒绝；不得在运行时“修正”。
3. **`kind` 集合独立。** `cdn` 条目不得放行 `external` 目标，`external` 条目不得放行 B 类；C3 不产生 `external` 目标，但测试必须证明查找隔离。
4. **一个键可以有多个 exact `host_pattern`。** 只取并集；不得因一个 pattern 未命中而回退到其他键、其他 scope、其他 source_id、其他 logical_host 或全局表。
5. **删除某一条目只影响同键。** 其他键、其他 Registry、官方/候选之间互不影响；这是 D1 的灰度与回滚粒度。

### 2.2 空表、查表失败与未知值

以下情况全部拒绝，且必须可区分原因（详见 §5）：

| 情况 | 结果 | 建议 reason |
|---|---|---|
| 表不存在 / nil / 未加载 | 拒绝 | `redirect_allowlist_load_error` |
| 表加载失败（非法条目、重复键、未知枚举） | 拒绝 | `redirect_allowlist_load_error` |
| 表有效但总条目为 0 | 拒绝 | `redirect_allowlist_empty` |
| 表非空，但四元组键不存在 | 拒绝 | `redirect_allowlist_missing` |
| 键存在但 exact Host 集合为空 | 拒绝 | `redirect_allowlist_empty` |
| `scope` 未知 | 拒绝 | `redirect_allowlist_unknown_scope` |
| `kind` 未知 | 拒绝 | `redirect_allowlist_unknown_kind` |
| `source_id` 与 scope 不匹配 | 拒绝 | `redirect_allowlist_unknown_key` |
| exact Host 未命中 | 拒绝 | `redirect_allowlist_no_match` |
| 条目为 `suffix`（C3 未启用） | 加载失败/拒绝 | `redirect_allowlist_suffix_not_enabled` |
| 候选跨 Origin 请求尝试查表 | 拒绝（在查表前） | `candidate_cross_origin`（GW-02） |

**关键点**：不得把“空表”实现成“没有配置就跳过检查”；不得把“查表失败”降级为“按 legacy CDN 放行”；不得出现 `err == nil` 但未命中的路径。

### 2.3 exact 与 suffix 的判定

**C3 必须 exact-only；suffix 越界，禁止启用。**

理由：

1. D1 要求真实 CDN Host **逐项取证、逐项批准**。`*.example.com` 一次授权无限多个未取证子域，直接违反“逐项”。
2. D1 明确“不得通过通配符或宽泛 HTTPS 规则绕过”。suffix 即使做 DNS 标签边界，也仍是宽泛授权；攻击者控制的后缀子域、对象存储桶子域、过期子域都可能被纳入。
3. 当前生产表为 0 条；引入 suffix 没有任何已批准的安全收益，只会扩大放行面。
4. R0.26 §5.7.2.1 允许“显式 `*.` + DNS 标签边界”，但这是任务书文本；D1 是更晚的所有者正式裁决，C3 必须按 D1 收紧。若产品确需 suffix，必须另立 DEC，并至少满足：
   - 逐 suffix 取证，证明该 suffix 下所有可解析子域均由该 CDN/Registry 控制；
   - 明确 DNS 标签边界：`*.example.com` 只匹配至少一级子域，不匹配根域 `example.com`，不匹配 `badexample.com`；
   - 拒绝 apex、拒绝多级通配、拒绝 `*` 出现在非首标签；
   - 对后缀做与 exact 相同的 ASCII/端口/IP/userinfo 校验；
   - 有独立负向测试与所有者批准记录。

C3 数据模型可以保留 `MatchSuffix` 常量用于未来兼容，但 **加载器必须拒绝任何 `suffix` 条目**，匹配器不得实现后缀匹配；这样不会出现“代码支持但没人敢用”的隐性放行面。

---

## 3. ASCII-only 规范化边界（R-09）

### 3.1 唯一函数、三个边界

必须只有一个目标 Host 规范化实现（建议名 `normalizeRedirectHost` / `VerifyRedirectTarget`），并且以下三处使用同一函数、同一顺序、同一错误语义：

| 边界 | 输入 | 要求 |
|---|---|---|
| allowlist 输入 | 生产条目 `host_pattern` | 加载时规范化；结果必须与输入完全一致（canonical）；非法条目使加载失败；`suffix` 直接拒绝 |
| 比较 | 重定向目标 `to`（原始 `*url.URL`） | 先做 scheme/port/userinfo，再取 `Hostname()`，规范化后做 exact 比较；不得使用 `endpoint.CanonicalHost` 或 `registryhost.Normalize` 代替 |
| 实际出站目标 | 即将拨号的 `r.URL` | 匹配成功后再次校验：scheme=https、有效端口=443、无 userinfo、Host 为 ASCII、无尾点、canonical Host 与命中条目一致；不一致即拒绝 |

**为什么不能用 `endpoint.CanonicalHost` / `endpoint.FromURL` 做信任判断**：

- `internal/endpoint/endpoint.go:171-204` 的 `CanonicalHost` 会 `TrimSpace`、转小写、去一个尾点，并接受 IPv4/IPv6/IPv4-mapped；这些行为对“Origin 比较”合理，但对 allowlist 是隐式规范化，会掩盖尾点/大小写/IP 差异。
- `endpoint.FromURL` 还允许非 443 端口（`endpoint.go:157-168` 只校验 1-65535），不满足 D1/任务书的 443-only。
- `registryhost.Normalize` 含 Docker Hub 别名与回源 Host 宽规则，只用于 `RegistryRequestIdentity.LogicalHost()`；不得用于目标 Host。
- 因此：`endpoint.FromURL` 只用于 C2 的 Origin 分类相等判断；allowlist 的信任判断必须使用独立的 `internal/redirecttrust` 管道。

### 3.2 规范化顺序（任一步失败即拒绝）

```text
to (*url.URL)
  -> to != nil；可解析
  -> 拒绝 to.User != nil（userinfo）
  -> 要求 to.Scheme 为 https（大小写不敏感；最终仍要求 https）
  -> 基于原始 URL 校验有效端口：缺省=443，显式只能是 "443"；
     拒绝 "8443"、"80"、"0"、空端口 "host:"、前导零/非规范端口
  -> 取 to.Hostname()；拒绝空 Host
  -> 拒绝任何空白（不 trim；含空格/Tab/换行/零宽字符）
  -> 拒绝任何非 ASCII 字节（含 Unicode 点 U+3002/U+FF0E/U+FF61）
  -> 拒绝尾部 "."（C3 决策；见 §3.4）
  -> 拒绝 "%"、反斜杠、控制字符、userinfo 残留
  -> 转小写（仅 ASCII）
  -> 拒绝 IP literal（IPv4/IPv6/方括号/IPv4-mapped/zone）
  -> 校验 DNS labels：1..63、只允许 a-z0-9-、不得首尾连字符、总长<=253、无空标签
  -> 拒绝 FakeIP/特殊用途 IP 字面量（198.18.0.0/15、fc00::/18 等；IP 已先拒绝）
  -> 只允许 GET/HEAD（大小写不敏感）
  -> exact 查表
  -> 实际出站目标再次校验并比较 canonical Host
```

### 3.3 逐项处置表

| 输入/情形 | 处置 | 说明 |
|---|---|---|
| 非 ASCII（U-label、中文、emoji） | **拒绝** | D2=1；不做 IDNA；不让 U-label 进入 SNI/证书/allowlist |
| Unicode 点 `。`/`．`/`｡` | **拒绝** | 非 ASCII 的超集；防止标签边界被改变 |
| 尾点 `cdn.example.` | **拒绝** | C3 选择拒绝而非“去一个尾点”；理由见 §3.4 |
| 大小写（`CDN.EXAMPLE`） | **归一为小写后比较** | DNS/TLS 主机名大小写不敏感；allowlist 条目必须已是小写 canonical；不把大小写当独立拒绝项（若所有者要求拒绝大写，需明确，否则会无必要拒绝合法 CDN） |
| 前导/尾随/内部空白 | **拒绝** | 不 trim；`TrimSpace` 会造成“输入边界不一致” |
| userinfo（`user:pass@host`） | **拒绝** | `to.User != nil`；不得只取 Hostname 后放行 |
| IPv4 字面量 | **拒绝** | `netip.ParseAddr` / `net.ParseIP`；含 `0.0.0.0`、`127.0.0.1`、`169.254.169.254` |
| IPv6 / 方括号 | **拒绝** | 含 `[::1]`、`[::ffff:1.2.3.4]`、zone `%25eth0` |
| FakeIP 段（198.18.0.0/15 等） | **拒绝字面量**；域名解析到 FakeIP 由 SafeHTTP/Guard 拨号层拒绝 | `internal/safehttp/safehttp.go:68` 已列 `198.18.0.0/15`；不得绕过 Guard |
| 端口 ≠ 443（`:8443`、`:80`、`:0`、空端口） | **拒绝** | 必须先于 Hostname 检查；不得先丢端口再匹配 |
| 显式 `:443` / 缺省端口 | **允许** | 有效端口=443 |
| 非 HTTPS（`http`、`ftp`、`ws`、协议相对 `//host`） | **拒绝** | 包含 HTTPS→HTTP 降级；`RedirectPolicy` 已有降级门禁，C3 不得绕过 |
| 非 GET/HEAD（POST/PUT/PATCH/DELETE/OPTIONS） | **拒绝** | `RedirectPolicy` 的 CDN 分支也会校验；C3 管道应先给出明确原因 |
| 空 Host / `.` / `..` / 前导点 / 双点 | **拒绝** | 空标签/非法标签 |
| label 首尾连字符、长度>63、总长>253 | **拒绝** | DNS label 规则 |
| `_`、`+`、`%`、`\`、`#`、`?`、控制字符 | **拒绝** | Host 只允许字母数字和连字符；`?/#` 应属于 URL 结构，不得出现在 Host |
| path/query | **允许，但不参与信任键** | B 类保留签名 Query；匹配只看规范化 Host；不得因 path/query 改变允许结果 |
| fragment | 建议拒绝或忽略且不影响信任 | 不参与请求；建议拒绝以避免审计歧义（可选，不作为 R-06 硬门禁） |
| `xn--...` punycode | 按普通 ASCII 处理 | 不做 IDNA 解码；没有精确条目就不命中；不得自动映射到 U-label |

### 3.4 尾点与大小写的明确取舍

任务文本把“尾点、大小写”列在“明确拒绝的输入”中，但 R0.26 §5.7.2.1 写的是“去一个尾点、转小写”。两者存在表面冲突。本建议的取舍：

- **尾点：拒绝。** 理由：
  1. 允许尾点但实际拨号仍带尾点，会产生“allowlist canonical Host”与“实际出站 Host”的第四个表示；若不重写 URL，三处一致性难以证明。
  2. 若改为“去尾点 + 重写 `r.URL.Host`”，可能改变 Host header，破坏 SigV4/签名 URL（签名可能包含 Host）；重写不是无风险操作。
  3. 拒绝尾点是最小、最强、最容易测试的 fail-closed 选择；当前没有已批准条目，拒绝不会造成已批准 CDN 的可用性损失。
  4. 这是对 R0.26 的**收紧**，不是放宽；必须在 C3 证据/任务书修订中显式记录该偏差。若所有者要求兼容尾点，需单独确认，并采用“strip one dot + 重写 URL Host + 三处一致性测试”的方案。
- **大小写：归一为小写，不拒绝。** 理由：DNS/TLS 主机名大小写不敏感；拒绝大写会无必要地破坏合法 CDN；allowlist 条目在加载时要求已是小写 canonical，目标比较时归一，实际出站 Host 大小写不影响 DNS/SNI/证书。若所有者坚持“任何大写都拒绝”，这是一条更严格的策略，但必须明确写入验收，不能由实现者自行选择。

### 3.5 不引入 IDNA、不做隐式转换

- `go.mod`/`go.sum` 当前无 `golang.org/x/net`、无 `golang.org/x/text`；C3 不得新增。
- 仓库内不得出现 `idna.ToASCII`、`punycode`、`x/net/idna` 的新调用。
- 不得修改 `registryhost.Normalize`、`v2auth.normalizeIdentityHost`、`endpoint.CanonicalHost` 来“顺手支持 Unicode”；它们服务 Registry 身份/回源/Origin 比较，改动会波及凭据键、SNI、allowlist 选择，超出 C3。
- 不得依赖 `net/http` 传输层的隐式 IDNA 转换来做信任判断；策略层看到的 Host 必须已经是 ASCII canonical。
- A-label（`xn--`）是 ASCII，不是 IDNA 转换；按普通精确 Host 处理。

### 3.6 FakeIP 与拨号层

- allowlist 只授权“名字”，不授权“解析结果”。域名即使命中 allowlist，若解析到私网/回环/链路本地/FakeIP，仍必须由现有 SafeHTTP/Guard 拒绝；C3 不得关闭、绕过或复制该检查。
- 拒绝 IP 字面量时，FakeIP 字面量（`198.18.0.1`、`198.19.255.255`、`::ffff:198.18.0.4`）按 `ip_literal`/`fakeip_literal` 拒绝；域名的 FakeIP 解析由拨号层覆盖。
- 不接受 CIDR 条目、IP 段条目、`*.` 后缀条目来“覆盖”FakeIP/私网；allowlist 只存精确 DNS Host。

---

## 4. 插入点与 C2 边界

### 4.1 当前代码地图

| 位置 | 当前行为 | C3 处理 |
|---|---|---|
| `internal/gateway/gateway.go:300-308` | `CheckRedirect` 对 Registry 请求调用 `applyRedirectPolicy` | 保持入口；把 allowlist 表注入该调用链 |
| `gateway.go:695-811` | 唯一裁决入口；官方/候选分支 | 只改官方非 O 分支；候选分支保持 |
| `gateway.go:712-722` | 取 rid、from/to、`endpoint.FromURL`、sameOrigin | 保持；额外把原始 `r.URL` 传给分类器做严格检查 |
| `gateway.go:724-768` | 官方分支：O 或 legacy CDN | O 不变；非 O 改为 allowlist 查询；删除 legacy 放行 |
| `gateway.go:747-765` | legacy CDN：`RedirectPolicy` + 清头 + 日志 + bind | 改为 allowlist 命中后同样清头/no-reauth，但 basis=allowlist；未命中在清头前拒绝 |
| `gateway.go:771-798` | 候选跨 Origin：GW-02 拒绝 + 脱敏观测 | **完全保持**；不得插入 allowlist 查询 |
| `gateway.go:800-810` | 候选同 Origin：A 分类/写回 | 保持 |
| `gateway.go:682-687` | `isBlobPlan` 仅旧测试夹具 | 不得用于 C3 分类；不得复活“blob 即 CDN” |
| `gateway.go:813-816` | `recheckRedirectPolicy` 旧夹具路径 | 生产不得复用；C3 不调用 |
| `redirect_classify.go:39-57` | `classifyOfficialRedirect(ctx, rid, to endpoint.Endpoint)`；非 O 直接返回 legacy CDN | 改为接收原始 `*url.URL`/raw Host；O 判断用 canonical Origin；非 O 查 allowlist；未命中返回 `ErrRedirectTargetUntrusted` |
| `redirect_classify.go:110-139` | `bindRedirectTarget`；CDN 只要求 basis != none | 增加 `BasisAllowlist`；生产 CDN 只接受 allowlist 依据；拒绝 legacy basis |
| `v2auth/redirect_state.go:80-87` | 只有 `legacy_cdn` basis | 新增 `allowlist`；保留 legacy 常量仅供历史状态单测/传输层夹具，不作为生产依据 |
| `v2auth/identity.go:465-472` | CDN 只校验 GET/HEAD + HTTPS，无 443/Host | 保持函数作为第二道语义门；C3 的 redirecttrust 管道负责 443/Host/ASCII；两者都必须通过 |
| `metrics/auth.go:32-49` | 候选跨 Origin 拒绝计数 | 新增官方 allowlist 拒绝计数；不混用 `AuthCrossOriginDenied` |

### 4.2 `classifyOfficialRedirect` 的具体改法（设计，不是实现）

当前签名只拿到 `endpoint.Endpoint`，**已经丢失原始 Host/端口/尾点信息**（`endpoint.FromURL` 会规范化）。因此 C3 必须先改签名/传参，例如：

```text
classifyOfficialRedirect(ctx, rid, toRaw *url.URL, toEP endpoint.Endpoint)
```

或者只传 `toRaw`，在函数内部调用 `endpoint.FromURL` 得到 `toEP` 做 O 比较。无论哪种，必须满足：

1. **O 判断不变**：`toEP.Origin() == rid.OfficialOrigin()` 仍用 canonical 完整 Origin；O 不经过 allowlist，不改变 O 的初始快照恢复语义。
2. **非 O 才查 allowlist**：`redirecttrust.Lookup(scope=official, source_id=0, logical_host=rid.LogicalHost(), kind=cdn, host=normalized(toRaw))`。
3. **查询前先做严格目标校验**：scheme/userinfo/port/Hostname/ASCII/尾点/空白/IP/label/method；校验失败返回带 reason 的 `ErrRedirectTargetUntrusted`，不得进入查表。
4. **命中后返回** `Class=RedirectTargetCDN`、`Basis=RedirectBasisAllowlist`、`HasSnapshot=false`；不得返回 legacy basis。
5. **未命中/空表/加载失败/未知值**：返回 `ErrRedirectTargetUntrusted`（包裹 `ErrPolicyMissing`），不得返回 CDN，不得回退到“任意 HTTPS”。
6. **每跳都查**：B→B 的第二跳、第三跳仍用 `rid.LogicalHost()` 查同一键；不得因为上一跳已命中就跳过。B→O 回到官方 Origin 时恢复初始快照；B→未知拒绝。

### 4.3 官方分支的放行条件

官方非 O 目标只有在以下全部成立时才允许：

- `rid.Valid()` 且 `rid.SourceID()==0`；
- `to` 通过 §3 的全部严格检查；
- `redirecttrust` 查询返回 exact 命中；
- `v2auth.RedirectPolicy(RedirectCDN, ...)` 也通过（第二道门）；
- `bindRedirectTarget` 接受 `BasisAllowlist`；
- 清 `Authorization`、`Cookie`，写 no-reauth，保留签名 Query；
- 记录 `matched_rule=R06.allowlist.exact`、`basis=allowlist`、`source_registry=rid.LogicalHost()`。

任一不成立即拒绝；**不得**在失败后尝试 `RedirectRegistry`、legacy CDN、其他 allowlist 键或“任意 HTTPS GET/HEAD”。

### 4.4 候选、C/External 与 C2 语义

- **候选跨 Origin**：`gateway.go:771-798` 保持原样；在 `classifyCandidateRedirect`/allowlist 之前直接拒绝。不得因为存在 candidate allowlist 条目而放行；不得因同 Node、同 Registry、同一 logical_host、Endpoint 生命周期关系自动放行。
- **候选同 Origin（A）**：保持 `classifyCandidateRedirect`、snapshot 写回、sameEndpointPolicy、no-reauth 顺序；C3 不碰。
- **O**：保持 `InitialOfficialSnapshot` 恢复、清头、`RedirectPolicy(RedirectRegistry)`；C3 不碰。
- **disabled/retired/Unknown**：保持 C2 的可区分错误与 fail-closed；C3 不把失败目标降级为 B/C。
- **C/External**：C3 不产生 `RedirectTargetExternal`，不实现外部 allowlist 查询；`kind=external` 只存在于数据模型，运行时不可达。若未来要启用 C，必须另立 DEC、单独取证、单独测试，不得借用 B 的条目。
- **`isBlobPlan`**：只作为旧测试夹具；C3 不得按资源类型判类，不得把 blob 预置为 CDN。
- **`recheckRedirectPolicy`**：C1 前旧夹具；生产不得调用；C3 不复活其官方 Node 级 Resolve 分支。

---

## 5. 拒绝与观测

### 5.1 拒绝原因分类

建议定义稳定的 reason code（ASCII、无用户输入、无敏感信息），并全部包裹 `v2auth.ErrPolicyMissing` + `ErrRedirectTargetUntrusted`（或现有 disabled/retired sentinel），以便 `errors.Is` 与审计：

| reason code | 触发条件 | 备注 |
|---|---|---|
| `redirect_allowlist_load_error` | 表 nil、加载失败、非法条目、重复键、未知枚举 | 最高优先级；不得降级 |
| `redirect_allowlist_empty` | 表有效但总条目为 0，或该键 exact 集合为空 | D1 空表拒绝 |
| `redirect_allowlist_missing` | 四元组键不存在 | 不回退其他键 |
| `redirect_allowlist_no_match` | 键存在但 Host 未命中 | exact 未命中 |
| `redirect_allowlist_unknown_scope` | scope 非 official/candidate | 加载/查询拒绝 |
| `redirect_allowlist_unknown_kind` | kind 非 cdn/external | 加载/查询拒绝 |
| `redirect_allowlist_unknown_key` | source_id 与 scope 不匹配等 | 加载拒绝 |
| `redirect_allowlist_suffix_not_enabled` | 条目 match_type=suffix | C3 禁止 |
| `redirect_target_unparseable` | URL/Host 无法解析 | 不记录原始 URL |
| `redirect_target_userinfo` | `to.User != nil` | 拒绝凭据 |
| `redirect_target_scheme_not_https` | scheme != https | 含降级 |
| `redirect_target_port_not_443` | 有效端口 != 443 | 含 `:8443`、`:80`、`:0` |
| `redirect_target_port_empty` | `host:` 空端口 | 不先丢端口 |
| `redirect_target_host_empty` | Hostname 为空 | |
| `redirect_target_host_non_ascii` | 含非 ASCII/Unicode 点 | D2=1 |
| `redirect_target_host_trailing_dot` | 尾点 | C3 决策 |
| `redirect_target_host_whitespace` | 任意空白 | 不 trim |
| `redirect_target_host_invalid_label` | 空标签/连字符/超长/非法字符/%/反斜杠 | |
| `redirect_target_ip_literal` | IPv4/IPv6/方括号/mapped/zone | 含 FakeIP 字面量 |
| `redirect_target_fakeip_literal` | 198.18.0.0/15、fc00::/18 等 | 可与 ip_literal 合并 |
| `redirect_target_method_not_get_head` | 非 GET/HEAD | |
| `redirect_target_hop_limit` | >5 跳 | 现有 |
| `redirect_target_unknown` | 其他不可分类 | 通用 |
| `candidate_cross_origin` | 候选跨 Origin | GW-02，保持不变 |

拒绝原因必须**先具体后通用**：例如 `:8443` 返回 `port_not_443`，而不是 `unparseable`；IP 字面量返回 `ip_literal`，而不是 `no_match`。但 `endpoint.FromURL` 在分类前失败时，若无法区分，允许返回 `unparseable`，不得为此放宽或重写 C2 的 Origin 解析。

### 5.2 可审计字段与禁止字段

**允许记录（D3 兼容）**：

| 字段 | 说明 |
|---|---|
| `request_id` | 现有 logging.RequestID |
| `source_registry` | `rid.LogicalHost()`，不是目标 Host |
| `source_id` | 0 或候选 ID |
| `current_origin` | `fromEP.Origin()`，不含 path/query/userinfo |
| `candidate_origin` | `toEP.Origin()`，仅在可安全解析时记录 |
| `deny_reason` | 上表 reason code |
| `matched_rule` | `R06.allowlist.exact` / `GW-02.candidate_cross_origin_deny` |
| `target_kind` | `cdn` / `external`（C3 只会 cdn） |
| `target_class` | 候选观测的 Endpoint 生命周期状态；官方可省略 |
| `target_endpoint_id` | 候选观测可选；官方不适用 |
| `hop` | 当前跳数 |

**禁止记录**：

- `Authorization`、`Proxy-Authorization`、`Cookie`、`Set-Cookie`、`WWW-Authenticate`、`X-Api-Key`、任何 Token/凭据/密码/私钥。
- 完整 URL（尤其带 `X-Amz-Signature`、`sig`、`token` 等签名 Query）；签名 Query 本身是凭据材料。
- userinfo；原始未校验 Host（可能含控制字符/非 ASCII/超长）；请求/响应体；任意请求头集合。
- 不要把 `err.Error()` 原样打印，如果它可能包含完整 URL/Query；日志用 reason + Origin，不用 raw error。

**日志示例（安全形态）**：

```text
level=warn msg="官方跨 Origin 重定向拒绝"
request_id=... source_registry=ghcr.io source_id=0
current_origin=https://ghcr.io:443 candidate_origin=https://pkg-containers.githubusercontent.com:443
deny_reason=redirect_allowlist_no_match matched_rule=R06.allowlist.exact target_kind=cdn hop=1
```

不得出现 `Authorization`、`Cookie`、`X-Amz-Signature`、完整 `Location` URL。

### 5.3 指标

- 保留 `auth_policy_missing_total`：所有拒绝都应递增（现有惯例）。
- 保留 `auth_redirect_cross_origin_denied_total`：只用于候选跨 Origin，不得把官方 allowlist 拒绝混入。
- 新增 `auth_redirect_untrusted_total`：官方 B 类 allowlist 拒绝计数。可选增加固定枚举 label `reason`；如果加 label，必须只允许 §5.1 的固定集合，禁止用户输入，避免高基数。
- 可选：`auth_redirect_allowlist_hit_total`（按 `logical_host` 或固定 registry 枚举）；不要用任意 Host 作 label。
- 不得为了指标新增配置键/Schema；指标是代码内计数。

---

## 6. 存储与配置边界

### 6.1 推荐：独立静态代码表

**唯一权威数据源：`internal/redirecttrust` 包内的不可变 `Table`/`entries`。**

| 方案 | 判定 | 理由 |
|---|---|---|
| 静态代码表（推荐） | **采用** | 单一来源、不可变、可审计、随代码评审/发布；无 Schema/配置键/依赖；空表即安全默认；回滚=改代码/删条目 |
| 配置文件键 | **拒绝（需所有者 DEC）** | 运维可绕过逐项取证直接加 Host，违反 D1；新增配置键属于自动停止条件；还需处理热加载、校验、回滚 |
| DB 表 | **拒绝（需所有者 DEC）** | 新增 Schema/迁移/备份/回滚；运行时可变条目可绕过证据与批准；属于自动停止条件 |
| `registryhost.defaultHosts` | **拒绝复用** | 这是回源准入名单，不是 Redirect trust；用它放行会把任意 Registry Host 当 CDN，违反四元组语义 |
| 现有取证 Markdown | **仅证据，不是运行时** | 任务书明确“唯一存放位置”是代码数据源；Markdown 不得被程序读取为配置 |
| 测试夹具 | **仅测试** | `cdn.example`/`evil.example`/`mirror.example` 全部 UNVERIFIED；不得进入生产表 |

### 6.2 表的结构与加载

建议契约（名称可调整，语义不变）：

```text
type Scope string    // "official" | "candidate"
type Kind string     // "cdn" | "external"
type MatchType string // "exact" | "suffix"（C3 只允许 exact）

type Entry struct {
    Scope       Scope
    SourceID    int64
    LogicalHost string   // registryhost.Normalize 后的逻辑 Host
    Kind        Kind
    HostPattern string   // canonical ASCII exact host
    MatchType   MatchType
    EvidenceRef string
    ApprovedBy  string
    ApprovedAt  string
    TestName    string
}

type Table struct { ... } // 不可变；无导出可变字段
func Default() Table       // 生产表；C3 为 0 条
func New(entries []Entry) (Table, error) // 加载/校验；测试与未来生产条目使用
func (t Table) Lookup(scope Scope, sourceID int64, logicalHost string, kind Kind, host string) (Entry, Reason, error)
```

加载校验（`New`）：

1. `scope` 只能是 official/candidate；`source_id` 规则见 §2.1；`kind` 只能是 cdn/external；`match_type` 只能是 exact（suffix 直接返回 `suffix_not_enabled`）。
2. `logical_host` 必须 ASCII、小写、无端口/尾点/空白、合法 DNS labels；不得是 IP；不得做 Docker 别名归一（调用方传 `rid.LogicalHost()`，已是归一值）。
3. `host_pattern` 必须通过 §3 的 `normalizeRedirectHost`，且结果与输入完全一致；不得含端口/userinfo/path/query/IP/通配符；尾点/大写/非 ASCII 直接拒绝。
4. 重复键+重复 Host 拒绝；同键多 exact Host 允许；同键 suffix 拒绝。
5. 生产条目必须 `evidence_ref`/`approved_by`/`approved_at`/`test_name` 非空；测试条目也建议填 `test://`，以保持同一结构。
6. 任一非法条目：`New` 返回错误；生产启动时记录错误并使用 **空表 deny**，或直接拒绝启动（两种都不放行；建议 fail-fast 更易发现构建错误）。运行时 nil/未加载表一律 deny，不得 panic 后放行。
7. 不可变：构造后只读；不得提供 setter；不得在请求路径写全局变量；并发只读安全。

### 6.3 生产表与证据

- C3 生产 `Default()` 返回 **0 条**；这与 `redirect-trust-allowlist.md` 当前“0 条可靠条目”一致。
- 生产表与证据文档分离：文档记录字段、样本、时间、批准；代码表只放已批准条目。二者必须在同一提交/发布中更新，但程序不读取文档。
- 增加一个单元测试 `TestProductionRedirectTrustHasNoUnapprovedEntries`：
  - C3 阶段断言生产表为 0 条；
  - 未来有批准条目时，断言每条都有 `evidence_ref`/`approved_by`/`approved_at`/`test_name`，且 `logical_host`/`kind`/`match_type` 合法；
  - 禁止测试夹具进入生产表。
- 删除某条目只影响该键；回滚条目=发布删除；回滚机制=保持空表 deny，而不是回退到 permissive 代码。

### 6.4 自动停止条件对照

| 变更 | 是否触发停止 | 本建议 |
|---|---|---|
| 新增 Schema/迁移 | 是 | 不做；不新增 DB 表/列 |
| 新增配置键 | 是 | 不做；无 runtime switch/config |
| 新增依赖（含 IDNA） | 是 | 不做；`go.mod`/`go.sum` 不变 |
| 身份/凭据/Realm/Token/SNI 语义变化 | 是 | 不做；只加 allowlist basis 与目标校验 |
| 无法单事务回滚 | 是 | 代码包+接线可单提交回滚；数据无迁移；但“回退到 permissive”会重开 R-06，需所有者接受 |
| Redirect 语义变化 | 需评估 | 新增 `RedirectBasisAllowlist` 是枚举扩展，不改变现有 O/A/disabled/retired/Unknown；若治理按“任何 Redirect 语义变化”从严解释，需在 C3 启动前由所有者确认该枚举扩展在授权范围内 |

---

## 7. 关闭 R-06 的验收条件与负向测试清单

### 7.1 关闭前提

R-06 不能由本设计报告关闭。关闭必须同时满足：

1. 代码实现已提交，且最终代码 SHA 固定；
2. 具名测试全部通过（本轮未执行，以下是验收要求，不是结果）；
3. `docs/evidence/3.5.28/redirect-trust-allowlist.md` 更新为“0 条可靠条目/空表 fail-closed”或逐条批准记录；
4. 独立 Reviewer 对 Finding、测试、证据、SHA 复核 PASS；
5. 不把“设计建议”或“测试夹具”写成“生产条目”；
6. R-09 的 IDNA 子项仍标记未完成（D2=1 偏差），不得声称 R-09 全部关闭。

### 7.2 代码/行为验收（必须全部满足）

- [ ] 新增 `internal/redirecttrust`，生产表 0 条；无配置/DB/Schema/依赖变更。
- [ ] 四元组键 `(scope, source_id, logical_host, kind)` 精确匹配；无跨 scope/source_id/logical_host/kind 回退。
- [ ] 官方非 O 目标只有 exact allowlist 命中才放行；空表/缺失/加载失败/未知/未命中全部拒绝。
- [ ] 不再产生 `legacy_cdn` 生产依据；`bindRedirectTarget` 对 CDN 只接受 `BasisAllowlist`。
- [ ] 候选跨 Origin 仍在查表前按 GW-02 拒绝；candidate 条目不能放行候选，也不能放行官方。
- [ ] O/A/disabled/retired/Unknown 语义不变；C2 的候选测试与 O 恢复测试仍通过。
- [ ] B→B 每跳重新查表；第二跳未命中即拒绝；B→O 恢复初始官方快照；B→Unknown 拒绝。
- [ ] 443-only、userinfo、非 HTTPS、非 GET/HEAD、IP/IPv6/FakeIP 字面量、非 ASCII、Unicode 点、尾点、空白、空标签/非法 label 全部拒绝。
- [ ] allowlist 输入、比较、实际出站目标使用同一规范化；实际出站再校验；不重写 Host（避免签名破坏）。
- [ ] 无 IDNA 依赖/调用；`xn--` 仅按 ASCII exact 处理；非 ASCII 不进入 SNI/证书/allowlist。
- [ ] 拒绝日志只含 D3 允许字段；不含 Token/凭据/Cookie/Authorization/完整 URL/签名 Query。
- [ ] 指标不混用候选与官方拒绝；reason 为固定枚举。

### 7.3 负向测试清单（建议全部实现，命名可调整）

| ID | 场景 | 期望 | 建议测试名 |
|---|---|---|---|
| N01 | 生产表为空，官方跨 Origin `https://cdn.example/blob` | deny `empty` + `ErrPolicyMissing`/`ErrRedirectTargetUntrusted` | `TestRedirectTrustEmptyTableFailsClosed` |
| N02 | 表有别的键，当前 `logical_host` 无键 | deny `missing` | `TestRedirectTrustMissingKeyFailsClosed` |
| N03 | nil/未加载/加载失败表 | deny `load_error`，不 panic 放行 | `TestRedirectTrustLoadFailureFailsClosed` |
| N04 | 表非空但 Host 不在 exact 集合 | deny `no_match` | `TestRedirectTrustNoMatchFailsClosed` |
| N05 | 未知 `kind`/`scope`/`source_id` 组合 | deny `unknown_*` | `TestRedirectTrustUnknownKeyRejected` |
| N06 | 官方条目 `source_id=0`，候选 `source_id=1` 查询 | 不命中 | `TestRedirectTrustKeyIsolation` |
| N07 | `logical_host=ghcr.io` 条目，`quay.io` 查询 | 不命中 | `TestRedirectTrustLogicalHostIsolation` |
| N08 | `kind=cdn` 条目不匹配 `kind=external`，反亦然 | 不命中 | `TestRedirectTrustKindIsolation` |
| N09 | 删除 K1 条目，K1 deny、K2 仍命中 | 隔离 | `TestRedirectTrustDeleteOneKeyOnlyAffectsThatKey` |
| N10 | `match_type=suffix` 条目 | 加载失败/拒绝 | `TestRedirectTrustSuffixRejectedInC3` |
| N11 | IPv4 字面量 `1.2.3.4`、`127.0.0.1`、`169.254.169.254` | deny `ip_literal` | `TestRedirectTrustRejectsIPv4` |
| N12 | IPv6 `[::1]`、`[::ffff:1.2.3.4]`、zone `%25eth0` | deny `ip_literal` | `TestRedirectTrustRejectsIPv6` |
| N13 | FakeIP `198.18.0.1`、`198.19.255.255` | deny `ip_literal`/`fakeip` | `TestRedirectTrustRejectsFakeIPAndNon443` |
| N14 | `https://cdn.example:8443/` | deny `port_not_443` | 同上 |
| N15 | `https://cdn.example:80/`、`:0`、`host:` | deny `port_not_443`/`port_empty` | `TestRedirectTrustRejectsNon443Ports` |
| N16 | `https://cdn.example:443/`、缺省端口 | 命中（若条目存在） | `TestRedirectTrustAllowsExplicit443` |
| N17 | `http://cdn.example/`、`ftp://...`、协议相对 | deny `scheme_not_https` | `TestRedirectTrustRejectsNonHTTPS` |
| N18 | POST/PUT/PATCH/DELETE/OPTIONS | deny `method_not_get_head` | `TestRedirectTrustRejectsNonGetHead` |
| N19 | `https://例子.测试/`、`bücher.example` | deny `host_non_ascii` | `TestRedirectHostRejectsNonASCII` |
| N20 | `example。com`、`example．com`、`example｡com` | deny `host_non_ascii` | `TestRedirectHostRejectsUnicodeDot` |
| N21 | `https://cdn.example./` | deny `host_trailing_dot` | `TestRedirectHostRejectsTrailingDot` |
| N22 | 前导/尾随/内部空白、Tab、换行 | deny `host_whitespace` | `TestRedirectHostRejectsWhitespace` |
| N23 | `https://user:pass@cdn.example/`、`https://user@cdn.example/` | deny `userinfo` | `TestRedirectHostRejectsUserinfo` |
| N24 | `CDN.EXAMPLE` | 归一后命中（若条目存在）；不得因大小写误拒/误放 | `TestRedirectHostCaseNormalized` |
| N25 | `.example.com`、`example..com`、`-example.com`、`example-.com` | deny `invalid_label` | `TestRedirectHostRejectsInvalidLabels` |
| N26 | label>63、总长>253、`_`、`%`、`\` | deny `invalid_label` | `TestRedirectHostRejectsMalformedLabels` |
| N27 | 同 Host 不同 path/query；签名 Query | 命中且 Query 原样保留；path/query 不参与键 | `TestRedirectTrustIgnoresPathQueryButPreservesSignature` |
| N28 | B→B 第二跳 Host 未登记 | 第二跳 deny `no_match` | `TestRedirectTrustBToBRechecksEachHop` |
| N29 | B→B 两跳都登记 | 两跳均命中，basis=allowlist | `TestRedirectTrustBToBAllowedByEntries` |
| N30 | B→O 回官方 Origin | 放行并恢复 `InitialOfficialSnapshot`、清 no-reauth | `TestOfficialBackToOriginStripsHeaders`（保持） |
| N31 | O→B 未登记 | deny；O→B 已登记则命中 | `TestOfficialCrossOriginRequiresAllowlist` |
| N32 | 候选跨 Origin，即使存在 candidate 条目 | 仍 deny GW-02，不查表 | `TestGW02_CandidateCrossOriginRedirectRejected`（保持） |
| N33 | 6 跳 | deny hop limit | `TestRedirectTrustHopLimit` |
| N34 | HTTPS→HTTP 降级 | deny | `TestRedirectTrustRejectsDowngrade` |
| N35 | 测试条目/证据不进入生产表 | 生产表 0 条 | `TestProductionRedirectTrustHasNoUnapprovedEntries` |
| N36 | 日志含 Authorization/Cookie/签名 Query | 断言脱敏 | `TestRedirectTrustDenyLogRedacted` |
| N37 | `go.mod`/`go.sum` 无 IDNA，代码无 `ToASCII`/`punycode` | 通过 | 静态检查（见 §7.6） |

### 7.4 现有测试必须修改（C3 行为变化，不是 C2 回归）

| 测试 | 当前断言 | 必须改成 |
|---|---|---|
| `TestR01_OfficialCrossOriginRedirectStripsAndMarksNoReauth`（`internal/gateway/g2_redirect_test.go:129-155`） | `https://cdn.example` 官方跨 Origin **应放行**；basis=`legacy_cdn` | 默认空表必须 **deny**（`ErrPolicyMissing` + `ErrRedirectTargetUntrusted`）；如需保留清头/Query 断言，拆成注入测试表的新测试，basis=`allowlist` |
| `TestClassifyRedirectTargetOfficialNonOriginRemainsLegacyCDN`（`internal/gateway/redirect_c2_test.go:58-72`） | 非 O 官方目标保持 legacy CDN 放行 | 改名为 `...RequiresAllowlist`；空表 deny；正向用注入表，断言 `BasisAllowlist` |
| `TestOfficialLegacyCDNChainContinuesWithoutPolicy`（`redirect_c2_test.go:135-158`） | `cdn1.example`/`cdn2.example` 两跳 legacy 放行 | 注入两条 exact 条目才放行；每跳 basis=`allowlist`；增加第二跳未登记即 deny 的负向用例 |
| `TestApplyRedirectPolicyCDN`（`redirect_policy_test.go:126-149`） | `cdn.example` 放行、清头、保留签名 Query | 空表 deny；正向拆成注入表测试；断言 Query 保留、basis=allowlist |
| `TestApplyRedirectPolicyRegistryCrossHostStripsAuth`（`redirect_policy_test.go:169-187`） | `mirror.example` 官方跨 Host 放行并清 Authorization | 空表 deny；若需正向，注入 `mirror.example` 条目并改名；这不是候选 A 类测试 |
| `TestApplyRedirectPolicyCDNRejectsUnsafe`（`redirect_policy_test.go:151-167`） | http/POST 返回错误即可 | 注入表，确保错误 reason 是 `scheme_not_https`/`method_not_get_head`，不是 `empty_table`；补 443/IP/尾点用例 |
| `TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch`（`g2_redirect_test.go:157-197`） | 直接构造 `legacy_cdn` basis | 建议改为 `allowlist` basis，避免夹具代表不存在的生产状态；传输层 no-reauth 语义不变 |
| `internal/v2auth/c1_identity_state_test.go:211-219` | legacy basis 状态合法 | 增加 allowlist basis 合法用例；保留 legacy 仅作历史状态单测，明确“生产不再产生” |
| `TestRecheckRedirectPolicyCrossHostRechecks`（`redirect_policy_test.go:96-106`） | 旧夹具允许任意跨 Host | 不得作为生产验收证据；标注“C1 前旧夹具”；建议删除或移出重定向验收 |
| `TestIsBlobPlan` | 仅测试 `isBlobPlan` | 保留，证明没有按 blob 判类；不得在生产路径使用 |

**不要改**：`TestGW02_CandidateCrossOriginRedirectRejected`、`TestGW02_CandidateSameOriginBindsTargetSnapshot`、`TestClassifyRedirectTargetCandidateActiveBindsTargetSnapshot`、`TestClassifyRedirectTargetDisabledAndRetired`、`TestClassifyRedirectTargetUnknownFailsClosed`、`TestClassifyRedirectTargetOfficialOriginWins`、`TestOfficialBackToOriginStripsHeaders`、`TestRedirectChainHolderSurvivesNextHop`（除必要的表注入/新 basis 兼容）。

### 7.5 证据条目隔离

- 生产表与测试表物理/逻辑隔离：测试通过 `New([]Entry{...})` 构造本地表；不得修改包级生产表。
- 生产表 0 条测试：`TestProductionRedirectTrustHasNoUnapprovedEntries`。
- 每条生产条目必须绑定：
  - `logical_host`（Registry 逻辑 Host）；
  - `kind`；
  - `host_pattern`；
  - `evidence_ref`（真实 307/206 链样本、时间、出口、脱敏签名）；
  - `approved_by`/`approved_at`；
  - `test_name`。
- 证据文档中的多条线索不得互相“继承”授权；删除一条只让该 `(scope, source_id, logical_host, kind, host_pattern)` 失败，其他条目不受影响。
- 不得把 `production.cloudfront.docker.com`、`pkg-containers.githubusercontent.com` 等线索直接写入生产表；它们需要逐项批准（D1）。

### 7.6 建议的验证命令（本轮未执行）

```bash
# 单元测试（实现后执行）
go test ./internal/redirecttrust ./internal/gateway ./internal/v2auth -count=1
go vet ./internal/redirecttrust ./internal/gateway ./internal/v2auth

# 关键负向/正向
go test ./internal/gateway -run 'RedirectTrust|GW02|OfficialCrossOrigin|BToB|FakeIP|Non443' -count=1

# 依赖/规范化静态门禁
git diff -- go.mod go.sum
grep -RInE 'idna|ToASCII|punycode' internal/redirecttrust internal/gateway internal/v2auth || true
```

验收时应记录实际命令、exit code、测试计数；不得用“代码审查通过”代替测试实跑。

### 7.7 回滚与关闭后的状态

- C3 代码可单提交回滚；无 Schema/配置/数据迁移。
- **不要**把“回退到 permissive 旧版本”当作普通回滚：那会重新打开 R-06。若 C3 出问题，首选“保留 allowlist 守卫 + 空表 deny”，即安全降级；如需回退代码，必须由所有者明确接受 R-06 重开。
- 删除单条生产条目是安全的 fail-closed 回滚；补条目需重新取证/批准/发布。
- 关闭后状态建议：
  - R-06：`CLOSED`（仅 allowlist/空表/exact/官方 B 范围）；
  - R-09：ASCII-only/443/IP/exact 子项 `CLOSED` 或按台账拆分；IDNA 子项 `OPEN/ACCEPTED_DEVIATION`，不得写全关闭；
  - C3：`DONE`；G2/G3 整体仍需独立复核，不因 R-06 关闭而整体通过。

---

## 8. 最终结论

**可实施（附边界）。**

- **现在可实施**：`internal/redirecttrust` 空表 + exact-only + ASCII-only + 官方 B 类 + 443/IP/userinfo/方法/尾点/空白拒绝 + 空表/缺失/加载失败/未命中拒绝 + D3 脱敏观测 + 每跳复查 + no-reauth/basis=allowlist。该范围不需要新 Schema、配置键或依赖，可单提交回滚。
- **必须所有者逐项裁决后才能启用**：
  1. 任何非空生产 allowlist 条目（D1 逐项取证/批准/Registry 灰度）；
  2. suffix/`*.` 匹配（D1 禁止通配符绕过；需新 DEC + 子域证据 + 标签边界）；
  3. candidate scope allowlist（D3=4 维持 GW-02；启用需新 DEC）；
  4. `kind=external`/C 类（需独立外部 Host 证据与 DEC）；
  5. IDNA/Unicode Host（D2=1；需新依赖 DEC 与全链路 SNI/证书重写）；
  6. 运行时开关/新配置键（自动停止条件；建议用空表作为 kill switch，不新增配置）；
  7. 尾点“拒绝”与 R0.26“去一个尾点”的偏差、以及大小写是否按字面拒绝，需在任务书修订/证据中确认；本建议默认“尾点拒绝、大小写归一”。
- **不建议实施**：任何“任意 HTTPS GET/HEAD 即放行”、legacy CDN 回退、用 `registryhost.defaultHosts` 当 Redirect allowlist、把测试夹具/取证线索直接写入生产表、为了通过测试虚构 CDN 条目。

---

## 附录 A：关键证据索引（基线 `7116a47` / 生产代码 `e2789f6`）

| 文件:行 | 证据 |
|---|---|
| `internal/gateway/gateway.go:300-308` | `CheckRedirect` 对 Registry 请求调用 `applyRedirectPolicy` |
| `internal/gateway/gateway.go:695-811` | 唯一重定向裁决入口 |
| `gateway.go:724-768` | 官方 `SourceID==0` 分支；非 O 走 legacy CDN |
| `gateway.go:747-765` | legacy CDN 放行、清头、日志、bind |
| `gateway.go:771-798` | 候选跨 Origin GW-02 拒绝与脱敏观测 |
| `gateway.go:682-687` | `isBlobPlan` 仅旧夹具，不得用于分类 |
| `gateway.go:813-816` | `recheckRedirectPolicy` 旧夹具，生产不调用 |
| `internal/gateway/redirect_classify.go:39-57` | `classifyOfficialRedirect` 非 O 直接返回 `legacy_cdn` |
| `redirect_classify.go:110-139` | `bindRedirectTarget`；CDN 只要求 basis != none |
| `internal/v2auth/identity.go:416-478` | `RedirectPolicy`；CDN 仅 GET/HEAD + HTTPS，无 443/Host |
| `internal/v2auth/redirect_state.go:80-87` | 只有 `legacy_cdn` basis；注释说 allowlist 由 C3 引入 |
| `internal/v2auth/registry_identity.go:14-82` | 不可变 `RegistryRequestIdentity`、`LogicalHost()`、`Valid()` |
| `internal/endpoint/endpoint.go:133-169` | `FromURL` 允许非 443 端口、接受 IP、拒绝 userinfo |
| `endpoint.go:171-204`、`:219-247` | `CanonicalHost` trim/去尾点/小写/接受 IP；不得用于 allowlist 信任 |
| `internal/safehttp/safehttp.go:68` | FakeIP `198.18.0.0/15` 由 Guard 拒绝 |
| `internal/metrics/auth.go:32-49`、`:100-102` | 候选跨 Origin 拒绝计数；无官方 allowlist 计数 |
| `internal/gateway/g2_redirect_test.go:129-155` | `TestR01` 断言 `cdn.example` 放行 + legacy basis |
| `internal/gateway/redirect_c2_test.go:58-72` | 非 O 官方目标 legacy CDN 测试 |
| `internal/gateway/redirect_c2_test.go:135-158` | B→B legacy 链测试 |
| `internal/gateway/redirect_policy_test.go:126-149` | CDN 放行/清头/保留签名 Query 测试 |
| `internal/gateway/redirect_policy_test.go:151-167` | CDN http/POST 拒绝测试 |
| `internal/gateway/redirect_policy_test.go:169-187` | 官方跨 Host 放行/清 Authorization 测试 |
| `internal/gateway/redirect_policy_test.go:96-106` | `recheckRedirectPolicy` 旧夹具跨 Host 放行 |
| `docs/evidence/3.5.28/redirect-trust-allowlist.md:15-41` | 无运行时 allowlist；0 条可靠条目；R-06/R-09 |
| `docs/evidence/3.5.28/redirect-trust-allowlist.md:45-54` | 测试夹具全部 UNVERIFIED，禁止进入运行时 |
| `docs/evidence/3.5.28/redirect-trust-allowlist.md:58` | `registryhost.defaultHosts` 是回源准入，不是 Redirect trust |
| `docs/evidence/3.5.28/g2/g3c-review/REVIEW-G3C-B.md:57-76` | G3C-B P1-01：官方跨 Origin 无 allowlist；建议测试名 |
| `docs/evidence/3.5.28/g2/decisions/REDIRECT-RULING.md:30-48` | D1=1 / D2=1 / D3=4 / D4=1 正式裁决 |
| `docs/evidence/3.5.28/g2/G2-EXECUTION-QUEUE.md:38-48` | C3 范围；D3 观测字段；C2 已关闭 R-03 |

## 附录 B：建议的最小契约（示意，不是实现）

```text
internal/redirecttrust
  NormalizeRedirectHost(raw string) (host string, err error)
  VerifyRedirectTarget(u *url.URL, method string) (canonical Host, err error)
  Lookup(scope, sourceID, logicalHost, kind, host) (Entry, Reason, error)
  Default() Table        // C3 生产 0 条
  New(entries []Entry) (Table, error) // 加载校验；测试/未来条目
```

- `NormalizeRedirectHost` 只做 ASCII/443/标签/IP/尾点等规范化；不依赖 endpoint/registryhost。
- `Lookup` 只做四元组 + exact；不读取配置/DB/文档；不写全局状态。
- gateway 只调用该包；不得在 gateway 内复制第二套规范化/匹配逻辑。

## 附录 C：不确定性与复核提示

1. 本报告未看到完整原始任务文本之外的隐含要求；如还有未列出的验收项，以所有者裁决/任务书为准。
2. 尾点“拒绝”与 R0.26“去一个尾点”、大小写“拒绝”与 R0.26“转小写”存在文本冲突；本报告按“更严格、fail-closed”取舍，建议在任务书修订/证据中显式记录。若所有者要求兼容，需重新设计“重写 URL Host + 签名 Query 不变”的测试。
3. C3 是否包含 C/External 存在文本张力（背景说“C/External allowlist 留给 C3”，任务第 3 点说“C/External 仍按 GW-02 拒绝”）；本报告按后者执行：C3 只做官方 B，C/External 不产生。若所有者要 C，需单独 DEC 与逐项外部 Host 证据。
4. 新增 `RedirectBasisAllowlist` 是否被治理视为“Redirect 语义变化”需确认；它只是枚举扩展，不改变 O/A/disabled/retired/Unknown 与候选拒绝，但应在 C3 启动记录中说明。
5. 本轮未执行测试、未修改仓库；报告 SHA-256 见最终消息。
