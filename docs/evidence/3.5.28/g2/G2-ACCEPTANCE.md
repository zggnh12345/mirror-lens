# G2 实施验收记录（3.5.28）

- 分支：`feat/3.5.28-g2`（**已推送至 origin**；不合并 `main`、不打 tag）
- G2 起点：`7c13c3e158cac0760db201b5e26fff63a2a46482`
- 测试代码 HEAD：`c6f1fc183290a392178ae062e80413b9627ed380`（普通测试、race、vet 均在此代码快照上执行）
- 首次报告提交 HEAD：`47384a31790e48f19dc668bdc9791c1bf64f2679`（验收报告首次落盘；本文件为后续现场修正）
- 推送核验：`47384a3` 已推送到 `origin/feat/3.5.28-g2`，与当时本地 HEAD 一致、工作树干净；现场修正提交另在 `G2-BASELINE-LOCK.md` 登记。
- 结论：**未通过 G2 全量验收**。已完成 7 个 P0 与部分 P1/P2 的生产修复、具名测试和全仓门禁，但仍有 P1/P2 未实施，且没有任何 finding 经独立复核关闭为 `CLOSED`。

## 1. 已实施提交

| 提交 | 内容 |
|---|---|
| `15b6dd6` | G2 授权登记 |
| `66331a1` | G2 台账 |
| `054c61f` | EP-P0-01 无可路由 Endpoint 失败关闭 |
| `3282506` | EP-P0-02 旧 PATCH 禁止改址 |
| `aa9a0fd` | G0-REALM-P0-01 Endpoint 级 Realm 写入 |
| `28a34b4` | GW-01 候选策略 target-first |
| `6416d27` | GW-02/R-01/R-02 逐跳重定向分类与 no-reauth |
| `ce21441` | P1 batch 1：Endpoint 准入/配额/批量/Trust/Probe/Resolver |
| `e8bfdf1` | P1 batch 2：Endpoint SNI、Token Transport 隔离、重定向快照校验 |
| `0504b4a` | RESOLVER-P2-5 DNS 超时分类 |
| `71b594a` | G0-CANCEL-02 context 取消/超时透传 |
| `367150a` | G0-REALM-P1-01/P1-09 单 Endpoint 策略读取 |
| `dfbb4f3` | G0-REALM-P1-02 Host 策略不写退役 Endpoint |
| `c6f1fc1` | F1 竞态测试断言收敛到存活 Endpoint |

## 2. 门禁结果（测试代码 HEAD `c6f1fc1`，报告提交 HEAD `47384a3`）

- `go vet ./...`：通过
- `go test ./... -count=1`：全部包 `ok`，无 FAIL
- `go test -race ./... -count=1`：全部包 `ok`，无 FAIL
- 环境：Go 1.27.3，`TMPDIR=/tmp`，`GOTOOLCHAIN=local`

## 3. 未完成项（阻断 G2 PASS）

- REALM-P1-05/06/10/11；REALM-GET 的 HTTPS 端口语义 BLOCKED
- GW-03、GW-04、GW-05、TP-03、R-05
- R-03/R-04/R-06/R-07/R-13（含空 allowlist fail-closed、身份快照、Token Cookie）
- TOKEN-GEN 的 A2 authSnapshot 与 §5.9 完整配置代际
- EP-P1-03/04（导出旧方法潜在缺陷）、EP-P1-07/09
- P2 其余项
- 全部 finding 的独立复核与 `CLOSED` 状态

## 4. 未验证

- 真实网络重定向链、真实 DNS/TLS 拨号、真实凭据/Token 行为、CDN allowlist 运行时效果
- 默认 `/opt/data` TMPDIR 下 `TestMigrateModePreserved` 的 700/640 权限差异（本记录使用 `TMPDIR=/tmp`）
- 远端分支推送已完成并核验；远端 CI/状态检查不作为通过证据：未查到与 `47384a3` 关联的 push workflow run。
