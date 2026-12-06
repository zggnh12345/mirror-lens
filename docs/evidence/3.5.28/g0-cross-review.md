# 3.5.28 G0 三线独立复核交叉汇总与最终裁决

- 取证标识：G0-3.5.28-20261206
- 复核对象：G0 证据副本 `docs/evidence/3.5.28/`
- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- 取证 HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 任务书 Blob：`f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`
- 第一轮批次：`deleg_7364180e`，2026-12-06 18:13:20 派发
- 第一轮复核快照：`g0-findings.md` SHA-256 `06aa1ed2807eac41ad6ba9881cab8f204287718d08bcbc97b5f78af269e24ec5`（复核中被外部修正，见下）
- 第一轮修正后快照：`g0-findings.md` SHA-256 `cec5aa44ae6b53c630661316d49cf226d0f277132a589b17eb6b49548d1392b5`
- 最终快照：`g0-findings.md` SHA-256 `c4c3dea9b9ad2237ef6cfa4185e6e6b021647c6d8ddb67b601cde19f5490e675`

## 1. 三线结论

| 线 | Verdict | P0 | P1 | P2 | 报告 | 报告 SHA-256 |
|---|---|---:|---:|---:|---|---|
| A 证据链完整性 | CHANGES_REQUIRED | 0 | 1 | 8 | `/opt/data/cache/scratch/g0-review/line-a/G0-REVIEW-line-a.md` | `596e919a326ff3ee06b7aedaab0f041bbba57f5c6e6a99f944c6102417129fc1` |
| B Endpoint/Realm/Config | CHANGES_REQUIRED | 0 | 1 | 4 | `/opt/data/cache/scratch/g0-review/line-b/G0-REVIEW-line-b.md` | `83ad4553655cf074f28dbad08baeafb47cda61b53da1875e2e5e67674d47070e` |
| C Gateway/Redirect/Token | CHANGES_REQUIRED | 0 | 4 | 11 | `/opt/data/cache/scratch/g0-review/line-c/G0-REVIEW-line-c.md` | `be2112f70158592a7907407665b97badb293ff323519d0cae15bd2beb333ea0c` |

三线均确认：核心 P0/P1 代码结论（EP-P0-01/02、G0-REALM-P0-01、GW-01～05、TP-01～06、SN-01～06、OB-01～03、R-01～R-11、R-13、G0-CANCEL-01/02）的关键代码/SQL/配置事实可回源；基线命令退出码、原始日志字节数与 SHA-256、source-file-inventory 的 577 个 Go 文件与行数均复算一致；未发现静态审查被写成运行时通过；UI 生效口径仍为 PENDING。

## 2. 第一轮裁决

`CHANGES_REQUIRED / P0=0 / P1=6 / P2=23`（三线原始计数合计，含跨线重复；任何 P/P1 未以意见折中关闭）。

P1 全部为证据表述或锚点错误，不推翻底层生产缺陷判定：
- A-P1：`g0-findings.md` P2 合计 25 与裁决 24 互斥。
- B-P1：`EP-P1-07` 把已存在的 `normalizeURL` 写成“不规范化”，并误述比较对象。
- C-P1-01：虚构 CDN allowlist 占位条目与不存在的测试名。
- C-P1-02：虚构 Token 响应 `application/json` 校验。
- C-P1-03：虚构/错配 Token cache 测试证据。
- C-P1-04：虚构 `t.rt` 字段与错误结构体锚点。

## 3. 已执行的证据修正（不触碰生产代码/Schema/配置）

1. `g0-findings.md`：补作者；合计与裁决统一为 P2=25；文件数最终改为“账本25+汇总1+交叉复核1=27”；Redirect 编号列补 R-13；EP-P1-07 表述改为“`normalizeURL` 已去尾斜杠与地址校验，但未归一大小写，且仅与 `cur.BaseURL` 单一判据比较，未与未退役集合比较”；账本按修正后文件重新计算 SHA-256。
2. `resolver-callgraph.md`：摘要 P2 改为 4 并列入 P2-5；§7 增列 P2-5；删去无日志的“只读执行验证”措辞；`config.example.yaml` 行号改 `:248-249`。
3. `ip-classification-inventory.md`：删去无日志的“本轮 go test”表述，改为引用 `baseline-test-report.md` 并标 `UNVERIFIED`；行号改 `:248-249`。
4. `config-inventory.md`：`config.example.yaml` 行号统一改 `:248-249`。
5. `endpoint-entry-inventory.md`、`endpoint-lifecycle-audit.md`：修正 EP-P1-07 事实描述。
6. `baseline.md`、`baseline-test-report.md`、`source-file-inventory.md`、`taskbook-identity.txt`：补齐任务书 Blob、日期、作者、方法、限制等头部元数据。
7. `gateway-cancellation-audit.md`：store/gateway 行号修正为 `:63/:70-72/:73-75/:81`、`:1125-1127`、`:771`/`:766`、`:355-357`。
8. `gateway-policy-callgraph.md`：`main.go:295` 构造、`:421-431` 仅传参。
9. `sni-invalidation-audit.md`：旧 PATCH 锚点改 `api.go:980-991`、`manage.go:91-95`。
10. `registry-token-path-inventory.md`、`redirect-auth-audit.md`：删除虚构测试名与 `application/json` 校验；`t.rt` 改 `rt`；结构体锚点改 `registryprivate.go:157-165`/`:158`；tokenCacheKey 锚点改 `registryprivate.go:167-178`；任务书锚点改 `:1381`/`:1680`；测试名改真实 `tokencache_reuse_test.go:13/62` 与 `registryauth_test.go:24`。
11. `redirect-trust-allowlist.md`：删除两行虚构 CDN 占位；`evil.example` 来源改真实夹具。
12. `outbound-path-inventory.md`：Token key 锚点明确为 `registryprivate.go:167-178`。

## 4. 第二轮复核

已在三套全新 detached worktree（`/opt/data/cache/scratch/g0-review2/line-a|line-b|line-c`）复制修正后证据，并派发第二批三个独立复核会话 `deleg_87a89f14`，逐条验证上述 P1/P2 闭环；原三线报告作为历史证据保留，不覆盖、不回写。

第二轮结果返回后，本文件将追加最终裁决；在此之前，G0 状态保持 `G0_COMPLETED_WITH_FINDINGS`，不构成 G1/G2、冻结、生产实施或发布授权。

## 5. 第二轮独立复核（`deleg_87a89f14`）

| 线 | Verdict | P0 | P1 | P2 | 报告 | 报告 SHA-256 |
|---|---|---:|---:|---:|---|---|
| A 证据链完整性 | PASS_WITH_P2 | 0 | 0 | 2 | `/opt/data/cache/scratch/g0-review2/line-a/G0-REVIEW2-line-a.md` | `ef59b09f4a5dd4f597dbebb096b524b5706eccbdf7580a995bce428bfd7b5df5` |
| B Endpoint/Realm/Config | CONDITIONAL_PASS | 0 | 0 | 2 | `/opt/data/cache/scratch/g0-review2/line-b/G0-REVIEW2-line-b.md` | `f775d9b8dc75c956ecb5f7bd9702890178f7810341752fedca7d395f39cb53cd` |
| C Gateway/Redirect/Token | PASS_WITH_MINOR_FINDING | 0 | 0 | 1 | `/opt/data/cache/scratch/g0-review2/line-c/G0-REVIEW2-line-c.md` | `0661989193607a2d710570413be25208421392d69e52d4457b69491a9fbf6e04` |

第二轮确认：第一轮 6 个 P1 + 23 个 P2 中，除 5 个纯文档一致性 P2 外全部闭环；账本 25/25 哈希与字节数一致，版本身份锚点、UI PENDING、静态/运行时边界均一致；三项 P0 与所有核心 P1 的代码行号仍成立。新增 5 个 P2 已修正：

1. `g0-findings.md` Redirect 编号列改为 `R-01～R-11、R-13`，`redirect-path-inventory.md` 末尾补编号说明（R-12 未使用）。
2. `g0-findings.md` 的“文件尾计数漏列”改为过去时并注明 `resolver-callgraph.md:16/:161` 已补齐。
3. `g0-findings.md` EP-P1-07 补 `normalizeURL`（去尾斜杠、地址校验、未归一大小写）限定，`endpoint-lifecycle-audit.md:84` 同步。
4. `gateway-cancellation-audit.md:66` 行号改为 `:773-774/:783-784`。
5. 账本按最终文件复算，`g0-findings.md` SHA-256 更新为 `c4c3dea9b9ad2237ef6cfa4185e6e6b021647c6d8ddb67b601cde19f5490e675`。

第三轮一次性最终确认 `deleg_5957768b` 已派发，在上套全新 worktree `/opt/data/cache/scratch/g0-review-final/line-final` 上核验上述 5 项及账本哈希。最终裁决待其返回；在此之前不构成 G1/G2、冻结、生产实施或发布授权。

## 6. 第三轮最终确认（`deleg_5957768b`）

- 工作树：`/opt/data/cache/scratch/g0-review-final/line-final`（detached HEAD `d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`）
- Verdict：`CONFIRMED / P0=0 / P1=0 / P2=0`
- 报告：`/opt/data/cache/scratch/g0-review-final/line-final/G0-FINAL-CONFIRM.md`
- 报告 SHA-256：`f7bf65935dc43849f22f2d481b7f1ce0a9b0ccbc3a989ea84dd8c4525fecfc21`

最终确认结果：第二轮 5 个 P2 全部闭环，未引入新 P0/P1/P2；账本 25 行字节数与 SHA-256 全量复算 25/25 一致；文件总数口径 `账本25 + 汇总1 + 交叉复核1 = 27` 与目录实有文件一致；`g0-findings.md` 自身 SHA-256 `c4c3dea9b9ad2237ef6cfa4185e6e6b021647c6d8ddb67b601cde19f5490e675` 与给定值一致。

## 7. G0 最终裁决

- 裁决：`G0_COMPLETED_WITH_FINDINGS`
- 底层发现计数：`P0=7 / P1=49 / P2=25`
- 证据质量：三轮独立复核闭环，最终 `P0=0 / P1=0 / P2=0`（指复核发现的证据质量问题，不改变底层生产缺陷计数）
- 版本/身份：任务书 Blob `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`；代码基线 `a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`；取证 HEAD `d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 边界：G0 仅为静态取证 + 基线测试；未做真实网络/DNS/TLS/凭据/Redirect 运行时验证；UI 生效口径仍为 `PENDING`。
- 授权：不构成 G1/G2、冻结、生产实施或发布授权；DEC 仍须所有者裁决，G2 生产修改须另行明确范围与授权。

## 8. 下一步门禁（需所有者裁决）

G0 已闭环，但 `7 P0 / 49 P1 / 25 P2` 仍在，按任务书 §8.4/G1 与 §10.1/G2：

- 任一 P0/P1 未关闭，G1-UI-ENDPOINT、G1-FIP 必须 `BLOCKED`，不能进入 G2/G3/G4/G5。
- 本任务书明确不授权 FakeIP Resolver/Canary/Gateway 拨号生产实现；G2 生产修改必须另行生成实施授权记录，列明获准修改文件、配置、Schema、测试/回滚范围、版本与提交边界。
- “全部功能盒全量验证完成”属于 G4/G5 目标，必须以 G1/G2/G3 通过为前提；在 P0/P1 未关闭且未获 G2 明确授权前，Agent 不得自行改生产代码或把模拟测试写成真实环境通过。
- 需所有者明确：① 接受 G0 findings 并裁决 P0/P1 处置顺序；② 是否进入 G1 设计修订；③ 是否给出 G2 文件级授权范围。未获裁决前，本会话停在 G0 完成态。
