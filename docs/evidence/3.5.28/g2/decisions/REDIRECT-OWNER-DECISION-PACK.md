# Redirect 所有者裁决包（D1–D4）

- 状态（生成时快照）：`WAITING_OWNER_DECISION`；已由 §11 所有者回执更新为 `DECIDED`
- 生成日期：2026-12-07（CST）
- 代码快照（生成时）：`f67fbe66153921bf587c5a9b3dc765b854f8af12`
- 顾问分析时 HEAD：`e2bb9ed52b491888a836a7c5baba936855c9bdd9`（D1/D2 派发时）/ `ef6e9a6`（D3/D4 回注时本地 HEAD，未影响只读分析）
- 当前分支：`feat/3.5.28-g2`
- 生产代码/Schema/配置：本包生成过程未修改；Redirect 相关生产代码保持 `f67fbe6` 状态
- 结论边界：本文件只整合顾问意见，**不是裁决**。未获所有者逐项选择前，D1–D4 仍为 `BLOCKED`，R-03/R-06/R-07/R-13 仍为 `OPEN_G2`。

## 1. 顾问与证据

| 决策 | 顾问 A | 顾问 B | A 报告 SHA-256 | B 报告 SHA-256 |
|---|---|---|---|---|
| D1 空 allowlist / 真实 CDN 条目 | `D1-A.md` | `D1-B.md` | `2830b4518a2864de8a05b1e8fe2713f68393dc657123a22d163db1f319f66154` | `fcbc5b74bf0c7d926f5cd936f621a89f31060f7a159ed9d2950ebdbfdf4a6b79` |
| D2 IDNA / Host 规范化 | `D2-A.md` | `D2-B.md` | `e258a60c3b959456c6a23217056eabdbe5d215c418cd67eb0b4f9ef1059a066b` | `c0c3e667bdb333fd030e5ad06e8baa931998741bce0943c95ae3ed907ace4b5e` |
| D3 候选跨 Origin | `D3-A.md` | `D3-B.md` | `85dc843d8fa3427efebbab6101076dfc75df3b474624a5881e3be591bd684d9b` | `6d2ce6b038957b1534fdd5893959ed144f08285fbcacbbc1e7c441877a8c4c2d` |
| D4 RedirectHopState 范围 | `D4-A.md` | `D4-B.md` | `73bc6059928f3aae4ac0cda750af1cc7acf58e43a71266cf9d2dda75243b0bac` | `d2a498de52d37fdc8bdf994ed8f173aafa06ed04de8c683b425480a6921972fc` |

隔离说明：

- 八份报告均由独立子代理只读生成，未修改仓库。
- `D1-B` 自述检索时曾短暂看到 `REDIRECT-A.md` 前 20 行摘要，声明未引用其中任何内容；其结论均有独立代码/文档/实测证据。此偏离已如实登记，不隐藏。
- `D3-A/D3-B`、`D4-A/D4-B` 未读取彼此报告；`D4-A` 观察到分析期间仓库有主控的并发文档提交，未触碰工作树。
- 所有报告只给建议，未做规则裁定。

## 2. 总裁决摘要

四项决策的共同结论：

1. **当前代码不能直接进入 Redirect 实施。** 官方跨 Origin 没有运行时 allowlist；逐跳分类只比较目标快照、不写回；没有不可变 `RegistryRequestIdentity` 和初始官方快照。
2. **D1 两名顾问都反对“只把空表说成 fail-closed 就上线”。** 空表必须先是代码行为（当前并无该代码）；生产可用性需要先用真实链路取证并建立精确条目。建议的落地形态是：空表/未命中默认拒绝 + 真实条目按 Registry 灰度 + 默认关闭的运行时开关。
3. **D2 两名顾问都建议本轮保持 ASCII-only fail-closed，不新增 `golang.org/x/net/idna`。** IDNA 不是本轮可自动吸收的依赖；若要做，必须所有者单独授权，且只能 U-label→A-label 单边界规范化，不能让 U-label 进入 SNI/证书/allowlist/Token。
4. **D3 两名顾问都建议本批维持 GW-02 候选跨 Origin 拒绝。** 关键事实：`source_endpoints UNIQUE(node_id, origin)` 使“同 Node 另一个 Endpoint”必然是不同的 Origin，因此 R-03 的“同 Node 其他 enabled Endpoint 可达”在实现上必然要求候选跨 Origin；这与 GW-02“候选跨 Origin 一律拒绝”正面冲突。若所有者要关闭 R-03，两名顾问都倾向“同 Node + 显式 allowlist（默认空表）”的分阶段方案，而不是仅按 Node 生命周期自动授权。
5. **D4 两名顾问都反对只做“最小 initialOfficialSnapshot”一批。** 身份必须先于快照，快照先于分类；差异只在提交粒度：A 倾向完整 `RedirectHopState`（若分批，只允许同一 DEC/PR 内两段原子交付），B 倾向三批 `R-07 → R-13 → R-03`。两者都不接受题述“最小快照 + 逐跳分类”两批原样拆法。

## 3. D1：官方跨 Origin allowlist

### 3.1 事实

- `internal/gateway/gateway.go:716-735`：官方 `SourceID==0` 跨 Origin 分支只按 `sameOrigin` 选择 CDN，清理认证/Cookie 后直接放行；没有 allowlist 查询。
- `internal/v2auth/identity.go:274-281`：CDN 策略只限制 GET/HEAD + HTTPS；不表达 443-only、IP 字面量拒绝、尾点/IDNA、精确 Host 绑定。
- `docs/evidence/3.5.28/redirect-trust-allowlist.md`：运行时 allowlist 当前 0 条；不存在可直接放行的生产 CDN 条目。
- 本次安全出口采样（仅线索，不是批准条目）：Docker Hub 大层 307 到 `production.cloudfront.docker.com`，GHCR 到 `pkg-containers.githubusercontent.com`；单地域/单时点样本不能证明全地域稳定，也不能直接写入 allowlist。

### 3.2 方案

| 方案 | 行为 | 大层下载 | 安全 | 运维/回滚 |
|---|---|---|---|---|
| D1-A 空表直接 fail-closed 上线 | 实现 allowlist，但保持 0 条；官方跨 Origin 未命中即拒绝 | GHCR/Docker Hub 冷缓存大层会失败 | 默认拒绝最强 | 无条目可回滚；不能回退到无 allowlist 版本，否则重开 R-06 |
| D1-B 先取真实链路再建精确条目（顾问共识） | 空表/未命中是硬失败；按 `(scope=official, source_id, logical_host, kind=cdn)` 精确 Host + 443 建条目；按 Registry 灰度 | 已取证 key 可下载；未取证 key 仍失败 | 高；精确 Host、无宽泛后缀、no-reauth | 删除该 key 条目只让该 key fail-closed；可按 key 隔离 |
| D1-C 临时放宽所有 HTTPS CDN | 任何 HTTPS 跨 Origin 放行 | 可用性最高 | 直接重开 R-06，禁止 | 不可接受 |

两名顾问的实质建议均为 **D1-B 的硬约束形态**：空表/未命中永远拒绝；真实链路取证后才增加精确条目；生产与条目同批、先 staging/canary。D1-A 将其表述为“A 的硬约束 + B 的放行条件”。

### 3.3 待所有者选择

- **D1-1（顾问共识，推荐）**：批准“空表/未命中 fail-closed + 真实链路取证后建立精确 Host 条目 + 按 Registry 灰度 + 默认关闭运行时开关”；先实现机制，不填虚构条目。
- **D1-2**：批准“空表 fail-closed 直接上生产”，明确接受 GHCR/Docker Hub 冷缓存大层不可用，作为安全降级。
- **D1-3**：其他（请具体说明放行范围/条目来源/回滚条件）。

未选择前：不得在 allowlist 中填入任何未经取证的真实或示例 CDN 域名，不得放行全部 HTTPS CDN。

## 4. D2：IDNA 与 Host 规范化

### 4.1 事实

- `go.mod` / `go.sum` 当前没有 `golang.org/x/net` / `golang.org/x/text` 直接依赖。
- `internal/endpoint/endpoint.go:219-244`：Host 逐字节 ASCII-only；`internal/endpoint/endpoint_test.go:80` 明确拒绝 `例子.测试`。
- `internal/v2auth/identity.go:225-285`、`internal/gateway/sni.go:24-43`：策略与 SNI 均按 ASCII/A-label 语义工作；U-label 进入 SNI/证书会握手失败或校验失败。
- 顾问实验：`idna.ToASCII` 只是 Punycode 包装，对空格/下划线/超长标签可能不报错，错误时还可能返回半成品字符串；必须丢弃错误返回值，且必须用严格 profile/完整校验。
- `REDIRECT-RULING.md:12`、`G2-EXECUTION-QUEUE.md`：新增依赖属于自动停止项，超出当前 G2 文件级授权。

### 4.2 方案

| 方案 | 依赖 | 安全/SNI | 与任务书 |
|---|---|---|---|
| D2-A ASCII-only fail-closed（顾问共识） | 无 | 最易证明；SNI/证书无歧义 | 暂不满足 R0.28 的 IDNA ToASCII 子项，需登记偏差 |
| D2-B 引入 `x/net/idna` | 新增 `x/net` + 传递 `x/text` | 需把 URL Host/SNI/证书/allowlist 全链路重写为 A-label；错误处理不当会 fail-open | 满足 IDNA 条款，但需独立依赖 DEC 和全链路实现 |
| D2-C 自实现 Punycode/IDNA | 无外部模块 | 维护 Unicode 表和测试向量，安全成本最高 | 不推荐 |

两名顾问一致建议 **本轮 ASCII-only fail-closed**，并把 IDNA 作为单独获批批次；D2-B 还建议先补齐 443-only、IP 字面量拒绝、尾点、exact/显式 suffix，再考虑 IDNA。

### 4.3 待所有者选择

- **D2-1（顾问共识，推荐）**：本轮接受 ASCII-only fail-closed 作为阶段性偏差；R-09/S-34 的 IDNA 子项继续标记未完成，不关闭。
- **D2-2**：单独批准引入 `golang.org/x/net/idna`，限定固定版本、严格 profile、单边界 U-label→A-label、全链路 SNI/证书/allowlist 重写和独立回归；不得与 D1/D3 混批。
- **D2-3**：其他（请说明依赖与验收边界）。

未选择前：不新增依赖，不修改现有 ASCII-only 拒绝边界，不为 Unicode Host 放行。

## 5. D3：候选 Endpoint 跨 Origin

### 5.1 冲突事实

- `source_endpoints` 的 `UNIQUE(node_id, origin)`（`internal/store/schema/canonical.sql:81`，`docs/3.5.27-design-freeze.md:15`）意味着同一 Node 内另一个 Endpoint 必然具有不同 Origin。
- 因此 R-03/S-17/S-20 的“同 Node 其他 enabled Endpoint 可达”= 候选跨 Origin 可达；GW-02 的“候选跨 Origin 一律拒绝”无法同时成立。二者必须由所有者定优先级。
- 当前候选跨 Origin 在 `internal/gateway/gateway.go:740-742` 解析前直接拒绝；`TestGW02_CandidateCrossOriginRedirectRejected` 固化该行为。
- 当前候选路径还缺：目标 `PolicySnapshot` 写回、不可变 `RegistryRequestIdentity`、候选凭据 `CredentialTargetHost`、显式 Cookie/Authorization 清理、目标 SNI 写回。只删除 `sameOrigin` 判断会造成错 SNI、源策略/Token 串用或凭据泄露。

### 5.2 方案

| 方案 | 授权边界 | 安全 | 代价 |
|---|---|---|---|
| D3-A 保持拒绝（GW-02 现状，顾问共识） | 候选跨 Origin 全拒绝；同 Origin 继续目标校验 | 最低风险；零新增出站路径 | R-03/S-17/S-20 继续 OPEN；真实多 Endpoint 302 可能 503 |
| D3-B 同 Node + 显式 allowlist（若关闭 R-03，顾问共识） | 目标须同 Node、enabled、非墓碑、对当前 logical_host 有 Realm 策略，且命中显式 candidate allowlist；空表/未命中拒绝 | 比仅 Node 强；可按目标精确回滚 | 需修改 GW-02、扩展 allowlist kind/键、先完成 D4/R-07/A2；运维成本高 |
| D3-C 仅同 Node 生命周期即授权 | 任一 enabled、非墓碑同 Node Endpoint 可达 | 把 Node 配置分组当安全边界；未来 A2 凭据启用后横向移动风险高 | 与 GW-02 正面冲突；回滚粒度粗；不推荐 |
| D3-D 保持拒绝 + 只增观测 | 行为不变，只记录被拒目标/频次 | 不改变风险 | 不关闭 R-03，但为裁决积累真实数据 |

D3-A 与 D3-B 的分歧只在“是否本轮满足 R-03”，不在安全实现细节：两者都要求先有 R-07、D4 写回、显式清 Cookie/Authorization、目标 SNI/Token 隔离。

### 5.3 待所有者选择

- **D3-1（顾问共识，当前批推荐）**：维持 GW-02 候选跨 Origin 拒绝；R-03/S-17/S-20 继续 OPEN，不以其他 PASS 冒充关闭。
- **D3-2**：授权收窄/修订 GW-02，采用“同 Node + 显式 candidate allowlist（默认空表）”分阶段方案；实施前必须先完成 D4/R-07 和独立 DEC 扩展 allowlist 键。
- **D3-3**：仅按同 Node 生命周期授权（顾问不推荐）。
- **D3-4**：维持拒绝并增加脱敏观测，先采集真实链路再决定 D3-1/D3-2。

未选择前：不得删除 `gateway.go:740-742` 的拒绝，不得修改 `TestGW02_CandidateCrossOriginRedirectRejected` 的拒绝语义。

## 6. D4：RedirectHopState 范围

### 6.1 事实

- 当前 `v2auth/hop.go` 只有 `WithNoReauth/IsNoReauth` 布尔，无可清除 API，无逐跳 Stage/Class/Snapshot。
- `PolicySnapshot` 无 `OfficialOrigin`、`CredentialTargetHost`、初始官方快照；`WithPolicy` 还顺带写 `WithRegistry`。
- `applyRedirectPolicy` 官方分支不查 allowlist；`recheckRedirectPolicy` 解析目标后只比较、不写回；下一跳仍用源策略。
- `sni.go` 只读 `PolicyFromContext`；不写回目标 `TLSServerName` 会用错 SNI。
- 候选凭据只在 official 路径读取；候选跨 Origin 目前匿名，S-17 的按目标 Realm 认证无法实现。
- 生产调用点：7 个 `withRegistryPolicy`、2 个 `AuthorizeCredential`；测试调用点更多，迁移必须一次性覆盖，漏迁会混用旧策略。

### 6.2 方案

| 方案 | 粒度 | 评价 |
|---|---|---|
| D4-A 完整 `RedirectHopState` 单批 | 身份、初始快照、逐跳分类、allowlist、SNI/凭据/Token 一次实施 | D4-A 倾向；语义最原子，但同时触碰 D1/D2/D3，diff 大、回滚全有或全无，不建议作为首选落地 |
| D4-B 三批 `R-07 → R-13 → R-03`（顾问共识的可落地形态） | C1 身份+初始快照+HopState 载体+RoundTrip/no-reauth 顺序（行为不变）；C2 分类+snapshot 写回+O 恢复+SNI/凭据/Token（A 跨 Origin 受 D3 阻塞）；C3 allowlist/规范化/拒绝/审计（受 D1/D2 阻塞） | 依赖顺序正确，每批可独立测试/回滚；与 U4 三批一致 |
| D4-C 题述“最小 initialOfficialSnapshot + 逐跳分类”两批 | 先只存快照，再做分类 | 两名顾问都不建议：快照无稳定身份/无消费者；分类仍要从 from/to 临时推导身份或返工 |

两名顾问的共同底线：**不得只做 initialOfficialSnapshot；R-07 身份是 R-13 快照与 R-03 分类的共同锚点；B/C→O 必须恢复初始官方快照并显式清 no-reauth；no-reauth 只逐跳有效；SNI/凭据/Token 必须与写入口同批切换。**

### 6.3 待所有者选择

- **D4-1（顾问共识，推荐）**：批准三批 C1/C2/C3，按 `R-07 → R-13 → R-03` 顺序；C2 的候选跨 Origin 部分仍需 D3 裁决，C3 仍需 D1/D2 裁决。
- **D4-2**：批准完整 `RedirectHopState` 单批；需接受更大 diff、全有或全无回滚和更长的独立复核。
- **D4-3**：批准“最小快照 + 分类”两批（顾问不建议；需说明为何接受依赖倒置）。
- **D4-4**：其他（请给出批次边界和验收顺序）。

未选择前：不启动任何 Redirect 生产代码修改。

## 7. 依赖关系与裁决顺序

建议的依赖图（不是裁决，只是实施前置关系）：

```text
D4 粒度
  └─ C1: R-07 RegistryRequestIdentity + R-13 初始官方快照 + HopState 载体（行为不变）
       └─ C2: 逐跳分类 + 目标 snapshot 写回 + O 恢复 + SNI/凭据/Token
            ├─ D3 决定候选跨 Origin 是否可达（否则维持拒绝）
            └─ C3: 官方 B/C allowlist + 规范化 + 空表 fail-closed
                 ├─ D1 决定条目来源/灰度/生产时机
                 └─ D2 决定 ASCII-only 或 IDNA
```

关键约束：

- D3 不解决，C2 的候选 A 类不能放行；C2 可以先完成“分类/写回/拒绝”而不放行候选跨 Origin。
- D1/D2 不解决，C3 不能进入生产；空表 fail-closed 机制本身可以在 C1/C2 先实现，但不得填虚构条目。
- D4 未选粒度，C1 不应启动；否则会出现无消费者快照或半迁移调用点。
- 任一决策选择“新增依赖/修改冻结规则”的选项，都必须另立 DEC 并更新 `G2-AUTHORIZATION.md`，不能只在本包内口头扩大授权。

## 8. 选择后的执行与停止规则

所有者逐项选择后：

1. 先把选择写入 `REDIRECT-RULING.md`（D1–D4 状态、日期、选择、边界），再更新 `G2-EXECUTION-QUEUE.md`。
2. 只启动被选择且依赖已满足的批次；未被选择的项保持 `BLOCKED/OPEN_G2`。
3. 每个实施子批次仍需：双顾问设计评审 → 文件级范围 → 实施 → 具名测试 → 独立只读复核 → 证据绑定 SHA。
4. 出现未批准 Schema/依赖/身份/凭据/Redirect 语义变化，立即停止该项生产修改，只出证据和方案。
5. 最终 G3 不得复用本轮旧报告；必须对新代码快照重新三线复核。

## 9. 当前未关闭项（不因本包改变）

- `R-03`：`CLOSED`（C2 范围；初始 `fe62e21`、首轮 `91573b7`、第二轮 `e2789f6`，第三轮两路复核 `PASS`）；`R-06`：`CLOSED`（C3 已实施 `c516778`/`ca97e60`，两路复核 `PASS`；仅官方 B）；`R-07`、`R-13` 已由 `CLOSURE-R-07`/`CLOSURE-R-13` 转 `CLOSED`。
- `G3C-B`：`CHANGES_REQUIRED`，三项 P1 仍成立。
- `CLOSED=7`（`EP-P2-01`～`EP-P2-04` + `R-07` + `R-13` + `R-03`）；`R-07/R-13` 已由 `CLOSURE-R-07`/`CLOSURE-R-13` 定向复核关闭，`R-03` 已由 C2 第三轮两路复核关闭（仅 C2 范围），不代表 G2 整体通过。
- `D1–D4`：已由所有者逐项裁决为 `D1=1 / D2=1 / D3=4 / D4=1`，C1 已完成并关闭 R-07/R-13；C2 三轮复核完成，第三轮两路 `PASS`，`R-03` 已在 C2 范围 `CLOSED`；C3 已实施空表 allowlist，两路复核 `PASS`，`R-06` 已在 C3 范围 `CLOSED`；Redirect 三批全部收口。
- 未合并 `main`、未打 tag、未发布/部署。

## 10. 所有者选择回执格式

可直接按下面格式回复（只需选择，不必解释；需要改边界时补充说明）：

```text
D1: 1 / 2 / 3
D2: 1 / 2 / 3
D3: 1 / 2 / 3 / 4
D4: 1 / 2 / 3 / 4
备注：
```

收到选择后，主控只执行被授权范围，并把选择与边界写回 `REDIRECT-RULING.md`；不会把“顾问推荐”当成“所有者已批准”。

## 11. 所有者回执（2026-12-07）

- `D1: 1`、`D2: 1`、`D3: 4`、`D4: 1`。
- 正式裁定与边界已写入 `REDIRECT-RULING.md` 的“2026-12-07 所有者裁决（正式）”。
- 本包状态从 `WAITING_OWNER_DECISION` 更新为 `DECIDED`；C1 已关闭 `R-07/R-13`，C2 已实施 `R-03` 并修复首轮与第二轮复核缺陷；C3 已实施 `R-06` 空表 allowlist 并经两路复核 `PASS`，`R-06` 已在 C3 范围 `CLOSED`。
- C1 已完成并关闭 R-07/R-13；C2 当前代码 `e2789f6`（第三轮两路复核 `PASS`，P0=P1=P2=0），`R-03` 已在 C2 范围 `CLOSED`；C3 已实施空表 allowlist（`c516778`/`ca97e60`），两路复核 `PASS`，`R-06` 已在 C3 范围 `CLOSED`。
