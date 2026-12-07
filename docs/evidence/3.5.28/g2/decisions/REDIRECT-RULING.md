# REDIRECT 决策裁定（3.5.28 G2 阶段3）

- 基线：`beffcc24f34f0f4bbe508ef7505d9ffbac15d653`
- 双顾问：`deleg_b17a70e3`，报告 `REDIRECT-A.md` / `REDIRECT-B.md`，SHA-256 `d53ef0d8…` / `071e9b34…`
- 两份独立意见一致：R-03/R-06/R-07/R-13 缺口真实，建议分阶段实施。

## 裁定：BLOCKED，本批不改代码

按执行约束「发现新的 DEC 冲突 BLOCKED，不得自行改变冻结规则」，本批停在决策边界，不实施：

1. **D1 allowlist 生产条目**：两位顾问均指出空 allowlist 会让 GHCR/Docker Hub 大层 302 全部 503；现有 `redirect-trust-allowlist.md` 没有可放行的真实条目。不能为通过测试虚构 CDN 域名，也不能把空表直接推生产。需要所有者裁决「空表 fail-closed 上线 / 先取真实链路证据再放行」。
2. **D2 IDNA**：B 线确认 `go.mod` 无 `golang.org/x/net`；新增依赖超出当前 G2 文件级授权。暂不允许 Unicode Host，保持 fail-closed；是否加依赖待裁决。
3. **D3 candidate A 跨 Origin**：R-03 要求同 Node 其他 enabled Endpoint 可达，GW-02 已批准规则是候选跨 Origin 一律拒绝；两者直接冲突，必须由所有者裁决，不能主控自选。
4. **D4 hop state 范围**：完整 `RedirectHopState` 与 R-07/R-13 同批会触及 Gateway 多调用点、SNI、凭据重取；属于高风险切片，需单独 DEC 或明确纳入范围。

## 保留事实

- 本批没有修改生产代码、Schema、配置或测试；不关闭任何 finding。
- R-03/R-06/R-07/R-13 仍 `OPEN_G2`。
- 两份顾问报告已归档；不把顾问建议写成已实施。
