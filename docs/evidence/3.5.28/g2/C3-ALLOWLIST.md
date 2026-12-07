# C3 官方 B 类 CDN allowlist（3.5.28 G2，R-06）

- 分支：`feat/3.5.28-g2`
- 基线：`7116a47`（C2 关闭 R-03 后）
- 代码提交：`c516778`（allowlist 包与空生产表）、`ca97e60`（接线与测试）；文档：`aa16135`
- 最终代码/测试快照：`ca97e608b0ab56bea3bd2ce36568d3366500d7ec`
- 状态：`R-06=CLOSED`（仅官方 B 类空表 allowlist + 拒绝路径）；两路独立复核 `PASS`（P0=P1=P2=0）；未合并 `main`、未发布/部署
- 顾问报告：`c3-design/ADVICE-C3-SEC.md`（SHA-256 `249fddb8…d694b8`）、`c3-design/ADVICE-C3-ENG.md`（SHA-256 `c250e29d…82b7c`）

## 1. 范围与明确不做

本批只实现官方（`SourceID=0`）非 O 目标的 B 类 CDN allowlist 与拒绝路径：

- 新增唯一权威模块 `internal/redirecttrust`，键为 `(scope, source_id, logical_host, kind)`；
- 空表、未命中、目标非法一律 fail closed；命中才按 CDN 无认证语义放行；
- exact-only、ASCII-only、仅 HTTPS 443、拒绝 userinfo/IP 字面量/非 GET/HEAD；
- 不改 O/A/disabled/retired/Unknown 语义，不碰候选跨 Origin（GW-02），不实现 C/External 接线。

明确不做（需所有者逐项裁决，本轮未实施）：

- 任何非空生产条目（`table.go` 当前 0 条）；
- 通配符/`*.suffix`、候选 allowlist、`external`/C 类接线；
- IDNA/Unicode 转换、运行时配置键、DB 表、管理接口、运行时开关；
- 由响应头、资源类型、后缀或 IP 段动态推断条目。

依据：所有者裁决 `D1=1`（空表/未命中拒绝、逐项取证批准、按 Registry 灰度、禁止通配符或宽泛 HTTPS）、`D2=1`（ASCII-only、不新增 IDNA）、`D3=4`（维持 GW-02）、`D4=1`（三批顺序）。存储采用编译期空表，零 Schema、零配置键、零新依赖；未触发“新增 Schema/配置需所有者裁决”的自动停止条件。

## 2. 实现

### 2.1 规范化与匹配（唯一管道）

1. `logical_host` 必须是 `registryhost.Normalize()` 后的 Registry 身份 Host；调用方只传 `RegistryRequestIdentity.LogicalHost()`，不得用 `from/to` Host 选择 allowlist。
2. 目标 Host 由 `endpoint.FromURL` → `endpoint.CanonicalHost` 得到：小写、去一个尾点、ASCII 标签校验；非 ASCII 直接拒绝，不做 IDNA。
3. 顺序：拒绝 userinfo（上游 `endpoint.FromURL`）→ 仅 HTTPS → 仅 443 → 拒绝 IP 字面量（含 IPv4/IPv6/IPv4-mapped/FakeIP 段，`netip.ParseAddr`）→ 空表 → 键不存在 → 精确比较。
4. 条目构造校验：scope/source_id/kind 合法；`HostPattern` 禁止 `*`、端口、路径、userinfo、IP；`Evidence` 必填；重复条目报错。
5. 无后缀、无跨键回退、无“任意 HTTPS”兜底。

### 2.2 接线

- `internal/gateway/redirect_classify.go`：`classifyOfficialRedirect` 的非 O 分支改为查表；命中返回 `CDN + cdn_allowlist`，未命中返回 `ErrPolicyMissing + ErrRedirectTargetUntrusted + *DenyError`。
- `internal/gateway/gateway.go`：`Options.RedirectTrust` 仅测试注入；生产默认 `redirecttrust.Default()`；`CheckRedirect` 走 `applyRedirectPolicyWithTrust`；拒绝日志只写 `deny_reason`/Host/Origin，不含 URL、query、Authorization、Cookie。
- `internal/v2auth/redirect_state.go`：新增 `RedirectBasisCDNAllowlist = "cdn_allowlist"`；`legacy_cdn` 仅保留历史状态兼容，生产不再产生。
- 对外表现沿用 `ErrPolicyMissing` → `503` 与 `X-ML-Error: auth_policy_missing`，不新增错误码。

## 3. 行为影响与上线门禁

- **可用性影响（最高风险）**：空表上线后，所有官方跨 Origin CDN 302 都会 `503`，直到按 Registry 逐项批准条目。这正是 `D1=1` 的授权语义（“未获批准前接受失败”）。
- 同 Origin（O）、候选同 Origin（A）、候选 disabled/retired/Unknown、候选跨 Origin（GW-02）行为不变。
- B→B 多跳：每一跳都重新按同一 `logical_host` 查表；未批准的第二跳会拒绝。
- 回滚：回退 `ca97e60`/`c516778` 或回退二进制；无数据迁移、无配置残留。
- 部署前必须由所有者提供首批逐项取证条目；本批代码本身不包含任何真实 CDN Host。

## 4. 证据

| 项 | 值 |
|---|---|
| 门禁 `logs/c3-gate.log` | 6 项：gofmt / diff --check / build / vet / 全量测试 / redirecttrust `-race`；EXIT 0；SHA-256 `978c166348b38104a1ae5eaaddd517bba09eac75ce43963a3a408685f5232893` |
| 具名测试 `logs/c3-named-tests.log` | 31 项 PASS、31 个 EXIT 0；SHA-256 `1603abbf8d043a82e23bcb4c4fceadc856b7d1f6324d4ef8b2bf81ff08ab0177` |
| 静态守卫 `logs/c3-static-guard.log` | 生产表无测试 Host、无 IDNA/通配符、条目数 0；SHA-256 `967650cf78ba8fbf7a6c8f7189a60a10e4018c81273ba382b19a745ccd6bebbc` |
| 安全/契约复核 `c3-review/REVIEW-C3-SECURITY.md` | `PASS`，P0=P1=P2=0；SHA-256 `f2b7c07b992443d2f31f8d8b78267362b252025550ad0a9379ef00bf99456bc1` |
| 证据/验收复核 `c3-review/REVIEW-C3-EVIDENCE.md` | `PASS`，P0=P1=P2=0；独立重跑 31/31、反事实 3 项 FAIL；SHA-256 `6dae4c1828e70e7390821d03dee6fac3dbf1f8df868a9ed7f3a3536196fbe74f` |

具名测试覆盖：

- 单元：条目构造拒绝（通配符、IP、非 ASCII、重复、空证据、scope/source_id/kind）、规范化、空表、精确匹配、键隔离、scheme/port/IP/logical_host 拒绝、并发安全、生产表守卫。
- Gateway：空表拒绝、命中放行且清认证头/Cookie 并保留签名 query、未命中/伪装 Host 拒绝、跨 Registry/跨 scope 隔离、O 不查表、候选跨 Origin 仍 GW-02、多跳逐跳查表、非 GET/HEAD 拒绝、FakeIP/非 443 拒绝、真实 `http.Client` 302 链 fail closed、`openUpstream` 命中表放行。

### 4.1 已知非本批问题

- `TestReplicaRaceSlowCandidatesStillConfirm` 在全量并行跑时以 1.019s 超过 1s 阈值失败一次；单独重跑 3/3 通过（0.66–1.06s），属负载敏感计时抖动，与本批改动无关，未修改阈值。登记为观察项（建议后续按 `G2-GATE-FLAKE-02` 处理）。

## 5. 关闭记录（R-06）

1. 安全/契约复核对 `ca97e60` + `aa16135` 判定 `PASS`（P0=P1=P2=0），确认空表 fail closed、无通配符/IDNA/配置键、O/A/GW-02 未变、日志无敏感字段；
2. 证据/验收复核判定 `PASS`（P0=P1=P2=0），独立重跑 31/31、反事实 3 项 FAIL、日志 SHA/HEAD 一致；
3. `R-06` 于 2026-12-07 转 `CLOSED`，范围仅官方 B 类；C/External 接线、非空生产条目仍不在关闭范围。

### 5.1 复核观察（不阻断，后续批次处理）

- allowlist 拒绝未递增指标（建议 `auth_redirect_untrusted_total`）；
- `RedirectHopState.Validate()` 未白名单化 basis 枚举（C2 既有）；
- `HostPattern` 对十进制/十六进制 IP 形态仅靠 `netip` 拒绝，空表+拨号层兜底，当前不可利用；
- `gateway.go` CDN 日志 basis 字段硬编码字符串，可改用 `target.Basis`；
- `TestProductionTableEntriesValid` 在空表下无判别力；`G2-GATE-FLAKE-02` 缺原始失败日志；
- `redirect-trust-allowlist.md` 需补 C3 运行时指针。
