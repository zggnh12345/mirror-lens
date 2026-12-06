# 3.5.28 G0 findings 汇总（静态取证）

- 取证标识：G0-3.5.28-20261206
- 代码基线：a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8
- 取证 HEAD：d50bbcd7aada0b36bf49430a341a9ff9a5699a9e
- 活动任务书 Blob：f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb
- 身份清单 Blob：adf187055bbf8c127c64e2865a1cf26135cb2b26
- UI 修订稿 Blob：e591090f2ded6bdb2c9e51752bfec74a8e1748c0；UI 生效口径仍为 PENDING
- 生成时间：2026-12-06
- 作者：Hermes Agent（G0 主控）
- 方法：HEAD 静态代码取证 + 基线构建/vet/test；未运行服务、未做真实 DNS/TLS/Registry/Redirect 运行时验证。
- 性质：G0 是冻结前取证，不表示实现完成、不表示测试验收通过、不构成 G1/G2/发布授权。

## 1. 证据文件账本

| 文件 | 字节 | SHA-256 |
|---|---:|---|
| `baseline-test-report.md` | 4244 | `a3584c39e03d4d41109cf3529868eb3f467cd87c8970fad74e5e8015c92ebc93` |
| `baseline.md` | 2775 | `37a00ca090f5019494ac8adf659a241008228fbab761b0a40d1b1dd0ebe51d5f` |
| `config-inventory.md` | 15618 | `6d7f1bf77e8dba917e3b4cf3b13a43f110e78e6c323c973bcdc02b223d35ca85` |
| `endpoint-entry-inventory.md` | 26237 | `9d8b1b163a8a40e50f794599fe97d871c1bf429305cd1d0a1912c17a07f6002d` |
| `endpoint-lifecycle-audit.md` | 19791 | `3b1909d6b69eff3f5572e20caa45de0032de30b2495d619edededf95d7965bb1` |
| `endpoint-quota-audit.md` | 13429 | `93d520ea5ab2c155472d2cad924582f1af38c4a7103d8676cd5d6a1e8f446795` |
| `endpoint-transaction-audit.md` | 22523 | `7a738c87de50945106bebb427e3ea5af0561d1f98e9d5174dcf4133f5b2ed904` |
| `g0-dispatch-context.md` | 1767 | `75d938c38141ceb317d29be41a6d3ee2f1a72b323b7cc59b50fc3f5b89ab02ca` |
| `gateway-cancellation-audit.md` | 6176 | `4eb68b86629fd1ea2f2ecdb96eeb0a727b589d8d1a23299a95644d91ce0d9a0a` |
| `gateway-policy-callgraph.md` | 9728 | `972120741d40064be863b481340121b0a8e28bca872af4811f44b6cf3698457d` |
| `ip-classification-inventory.md` | 15520 | `eeef302a15275fa00ac628b153fb0bcb281cb47b455da6b0d26a88141928177e` |
| `outbound-path-inventory.md` | 9700 | `15ea9fd92328c5ec77699f6d53e47e7626181fb921a6d8fa8ad3f4530123b76f` |
| `realm-crud-audit.md` | 22673 | `93be7cc0f44c365e738d11d7303c43435ea151ad30653798842bc01da7ee10a1` |
| `realm-policy-audit.md` | 41844 | `66e8c1d1177c8fa64797c1be308291a331d720d0508a5dc07e7fb4ab8b08309a` |
| `realm-summary-audit.md` | 23556 | `c776e23c01148697b901239546cbea7119fe30aefb0c3567e42293e2d672b735` |
| `realm-transaction-audit.md` | 33734 | `bbd4f3886a4220407cd8e9be82cce1fbfcc59131507955c02b9153495dbc7250` |
| `redirect-auth-audit.md` | 12303 | `866c41c32f98ab1630b32fffc61a8e9578d0eee90e81b1aab2d110d9b1cf775d` |
| `redirect-path-inventory.md` | 16643 | `cc5082a502a2671c60e73b8800166cf7a8785433ddbea80085bbf89cc0ba473f` |
| `redirect-trust-allowlist.md` | 10115 | `946eaff3f08a962e7387180038b212064a4f7b3a31430e1ff6a76dd502d54ff4` |
| `registry-token-path-inventory.md` | 10329 | `1cf1fa95d05710afec73a5c0e67f47aa7850813528911aecf09158261f969d7e` |
| `resolver-callgraph.md` | 23383 | `70b447ace3aafe8136d9344d2d31c13535b5ae796d41aa62b48f86b41e34b5bd` |
| `sni-invalidation-audit.md` | 9920 | `d21370b3eb4b9c924232ba663f7015e1f13e87be69f27802293f739e26d79373` |
| `source-file-inventory.md` | 68244 | `ab72e35cde0c40ec0e4168fcc1a2cf7796e2340d4b9c587696c50a2ce46ea0d5` |
| `taskbook-identity.txt` | 1945 | `701811c1ec7437efd28962faf522a032e25577548155eafe9bf91b871f435fa9` |
| `trust-pin-audit.md` | 9230 | `d58f2adc7b0f10f6aacfeff287ebfcd5bb4c8629edfec5f8afc55be1d592a626` |

账本登记 25 份证据文件；加本汇总与交叉复核各 1 份，共 27 份。SHA-256 为当前修正后快照的复算值。
## 2. 各取证线计数（按文件自身主责口径，不做跨文件去重）

| 取证线 | P0 | P1 | P2 | 主要编号 |
|---|---:|---:|---:|---|
| Endpoint | 2 | 10 | 5 | EP-P0-01/02；EP-P1-01～10；EP-P2-01～05 |
| Realm | 1 | 11 | 6 | G0-REALM-P0-01；P1-01～11；P2-01～06 |
| Gateway 策略/信任/SNI/出站/取消 | 2 | 16 | 4 | GW-01～05；TP-01～06；SN-01～06；OB-01～03；G0-CANCEL-01/02 |
| Redirect/Token/Allowlist | 2 | 6 | 4 | R-01～R-11、R-13（R-01/R-02 为 P0；R-12 未使用，已合并/未单列） |
| Resolver/IP 分类/配置 | 0 | 6 | 6 | P1-1～6；P2-1/2/3/4/5/6（与其它线存在交叉引用） |
| **合计（未去重）** | **7** | **49** | **25** | 跨文件重复项在 G2 实施台账中需合并；P2-5 记录在 `resolver-callgraph.md:132` 表内，原文件尾计数漏列，现已在 `resolver-callgraph.md:16`、`:161` 补齐，已按表内事实计入 |

## 3. P0 冻结前缺口

| 编号 | 来源 | 缺口 | 关键证据 |
|---|---|---|---|
| EP-P0-01 | endpoint entry/lifecycle/quota | 零 Endpoint/零 enabled 未判不可路由，`sources.base_url` 仍进入候选并拨号 | `sources.go:232,284-287,336-339,409-412`；`scheduler.go:580`；`runner.go:206` |
| EP-P0-02 | endpoint entry/lifecycle/transaction/quota | 旧 Source PATCH 仍是生产改址入口，`ReplaceEndpoint()` 先插后退役并把多 Endpoint 压成 1 个 | `api.go:990-991`；`manage.go:95`；`host.go:233-277` |
| G0-REALM-P0-01 | realm policy/transaction | 旧 Node 级 Realm 写接口仍生产可达，fan-out 覆盖 Endpoint 级策略并复活 disabled Host | `policy.go:91,100,235,275`；`api/policy.go:81-110`；`web/settings.html:530-544` |
| GW-01 | gateway-policy-callgraph | target 已知时 `withRegistryPolicy()` 仍先做 Node 级 `Resolve()`；target 失败关闭被前置 Node 摘要旁路 | `gateway.go:771,772-774,779-785`；`store/policy.go:63-68` |
| GW-02 | gateway-policy-callgraph | Redirect 复核只传 `toEP.Host()` 做 Node 级 `Resolve()`，未按目标 Endpoint/URL 分类并绑定目标快照 | `gateway.go:736-746`；任务书 `:1499,:1586-1589` |
| R-01 | redirect-path-inventory | Blob 请求首跳预置 CDN，后续任意目标按 CDN 处理，无 O/A/disabled/retired/B/C/Unknown 分类与 allowlist | `gateway.go:1613-1615,284-287,688-697`；`v2auth/identity.go:274-281` |
| R-02 | redirect-auth-audit | 无 `RedirectHopState`/no-reauth；源 Realm 的 Bearer/Token 可在非源 Host 401 后继续取 Token 并发送 | `registryprivate.go:186-257,334-338`；`gateway.go:284-292,701-709` |

## 4. P1 冻结前缺口（按取证线）

- **Endpoint**：EP-P1-01 FakeIP/私网准入未落在 Store 边界；EP-P1-02 16 配额含 tombstone；EP-P1-03 改址先插后退役致 UNIQUE 冲突；EP-P1-04 多旧 Endpoint 同 Host Realm 复制主键冲突；EP-P1-05 正式写入未统一 `BEGIN IMMEDIATE`/`...Conn` 且 AddSource 独立实现；EP-P1-06 `sources.base_url` 未原子重算；EP-P1-07 旧 PATCH 经 `normalizeURL`（去尾斜杠、地址校验，但未归一大小写）后仅与单个 `cur.BaseURL` 比较，未与未退役 Endpoint 集合比较；EP-P1-08 批量保存入口缺失；EP-P1-09 Realm 生命周期未过滤退役并存在初始化成功假象；EP-P1-10 退役行可被重新启用。
- **Realm**：G0-REALM-P1-01～P1-11，覆盖摘要读取退役/禁用/非首选行、零 Endpoint 静默成功、普通事务、HTTP 明文例外、删除副作用、继承来源、旧 PATCH 冲突、Endpoint 级 CRUD 缺失、摘要规则不统一、Node 摘要探测、多个 preferred 静默 `LIMIT 1`。
- **Gateway/Trust/SNI/出站/取消**：GW-03～GW-05（Node 级摘要、Redirect 快照丢弃、逐跳状态/no-reauth 缺失）；TP-01～TP-04（Host 漂移/重新确认/取消信任/空 pin）；SN-01～SN-05（SNI 同 ID 更新、规范化、gen+1、诊断/探测失效）；OB-01/OB-02（Endpoint 探测绕过 Guard；Blob 按首跳预判 CDN）；G0-CANCEL-01/02（策略解析前未检查 `ctx.Err()`；取消被包装为 `ErrPolicyMissing`）。
- **Redirect/Token/Allowlist**：R-03（无目标分类且 recheck 结果丢弃）、R-04（跨 Origin 不清 Cookie）、R-05（Token Transport/连接池共用）、R-06（运行时 trust allowlist 缺失）、R-07（无 `RegistryRequestIdentity`/身份分轴）、R-13（初始官方快照缺失）。
- **Resolver/IP 分类/配置**：P1-1 Endpoint 探测裸客户端；P1-2 无统一分类器与 FakeIP6 类别；P1-3 `AllowPrivate=true` 放行 `fc00::/18`；P1-4 Token Transport 共用；P1-5 `tlsInfo` 双系统 DNS 路径；P1-6 Endpoint POST 无准入检查。

## 5. P2 冻结前缺口（按取证线）

- Endpoint：EP-P2-01～05（base_url 镜像分叉、tombstone helper 缺失、迁移未复用规范化、SNI 无生命周期更新、`SelectEndpoint()` 排序反向）。
- Realm：G0-REALM-P2-01～06（Merge 冲突只保留最后 Realm、审计缺 Endpoint/gen、单项 GET 不校验归档/退役、`SetRepoHost()` 普通事务、tombstone 谓词缺失、集合摘要不排除 retired Node）。
- Gateway/Trust/SNI/出站：TP-05/TP-06、SN-06、OB-03（Discover 使用默认 Guard）。
- Redirect/Token：R-08（无外层 10 跳保护，当前不可达）、R-09（目标规范化/匹配流水线缺失）、R-10（Token cache key 缺 Guard/Transport generation）、R-11（`VerifyCredential()` plan 缺 `LogicalUpstream`）。
- Resolver/配置：P2-1 `Relay.Resolver` 仅注释、P2-2 `ip_family` 文档与实现不一致、P2-3 pin 注释陈旧、P2-4 无 Gateway FakeIP 配置、P2-5 `classifyErr` 把 DNS 超时归为 `TransportTimeout` 而非 `TransportDNS`（`resolver-callgraph.md:132`，原文件尾计数漏列，现已在 `resolver-callgraph.md:16`、`:161` 补齐）、P2-6 无配置/代际切换。

## 6. 基线测试与环境差异

- `gofmt -l .`、`git diff --check`、`go build ./...`、`go vet ./...`：全部 rc=0。
- `TMPDIR=/tmp`：`go test ./... -count=1`、`go test -race ./... -count=1` 全部 rc=0。
- 默认 `/opt/data`（btrfs）：唯一失败 `TestMigrateModePreserved`，`迁移后权限 = 700，期望 640`；已作为环境差异记录，不在 G0 修改测试或生产代码。
- 原始日志位于 `/opt/data/cache/scratch/g0-baseline-evidence/`。

## 7. G0 裁决

- G0 取证交付物已生成：账本登记 25 份证据文件 + 本汇总 1 份 + 交叉复核 1 份 = 27 份。
- 裁决：`G0_COMPLETED_WITH_FINDINGS`；静态基线存在 7 个 P0、49 个 P1、25 个 P2（跨文件未去重）。
- 因存在 P0/P1，G0 不构成设计通过；G1/G2/生产实施、冻结、发布均未授权。
- 未修改生产代码、Schema、配置；未提交、未推送；所有文件仅位于 G0 独立 worktree。
- 后续：三线独立复核已完成并要求修正证据锚点；修正后须再次独立确认，再由所有者决定 P0/P1 处置与是否进入 G1。

## 8. 未验证事项

- 真实 Redirect 链、真实 DNS/TLS 拨号、真实 Registry/Realm Token 行为、凭据 fail closed、CDN allowlist 运行时效果，均未做运行时验证。
- 默认 TMPDIR 下 `TestMigrateModePreserved` 是否为最终验收口径，需所有者裁决。
- 真实 CDN 域名与 allowlist 条目未虚构；`redirect-trust-allowlist.md` 仅记录任务书要求与现有测试夹具，不提供放行依据。
- Branch Protection 与强制状态检查为平台设置，本地只读 git 无法独立验证。
