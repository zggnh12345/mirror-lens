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

## 2026-12-07 更新：裁决包已生成，仍 BLOCKED

- 已按 D1–D4 各派两名独立只读顾问，八份报告归档 `decisions/redirect-pack-20261207/`。
- 集中裁决包：`REDIRECT-OWNER-DECISION-PACK.md`，SHA-256 `3a2721851cbf0b9715d532bfe29cff3049286679131a5361063d918513bd4f95`。
- 顾问共识：D1 采用“空表/未命中 fail-closed + 真实链路精确条目 + 按 Registry 灰度”；D2 本轮 ASCII-only fail-closed，不新增 IDNA 依赖；D3 本批维持 GW-02 候选跨 Origin 拒绝，若关闭 R-03 则选“同 Node + 显式 allowlist”；D4 不采用“最小快照”两批，建议 `R-07 → R-13 → R-03` 三批。
- 以上仍只是顾问建议，不是所有者裁决。D1–D4 保持 `BLOCKED`；未启动 G2-U4，未修改 Redirect 生产代码。
- 等待所有者按裁决包第 10 节回执逐项选择后，才更新本文件裁定状态。

## 2026-12-07 所有者裁决（正式）

所有者按裁决包第 10 节回执逐项确认：

| 决策 | 选择 | 裁定边界 |
| --- | --- | --- |
| D1 | 1 | 空表、未命中均拒绝；真实 CDN Host 必须逐项取证、逐项批准，按 Registry 灰度 |
| D2 | 1 | 本轮 ASCII-only、fail-closed；不新增 IDNA 依赖 |
| D3 | 4 | 维持 GW-02；增加跨 Origin 拒绝观测，不允许同 Node 自动放行 |
| D4 | 1 | 按 `R-07 → R-13 → R-03` 三批实施 |

补充约束（所有者原文要点）：

- D1 不等于立即放行 GHCR/Docker Hub CDN。`production.cloudfront.docker.com` 和 `pkg-containers.githubusercontent.com` 只是取证线索，不能直接进入生产 allowlist。没有经过核验和批准的 Host，一律拒绝；不得通过通配符或宽泛 HTTPS 规则绕过。
- D2 不得隐式做 IDNA 转换。ASCII-only 校验必须覆盖 allowlist 输入、Host 比较和实际出站目标，不能出现不同边界使用不同规范化规则。
- D3 不得改变 GW-02 的安全语义。观测记录至少应能区分拒绝原因、源 Registry、当前 Origin、候选 Origin 和命中的规则；不得记录凭据、Token 或敏感请求头。
- D4 的 C1 必须保持行为不变。C1 只建立身份、初始官方快照及必要载体；C2 才实现逐跳分类和 snapshot 写回；C3 最后实现 allowlist、规范化和拒绝规则。每批单独验收，不能提前把后续批次的行为混进前一批。
- R-03 的验收语义同步调整：不得再要求违反 GW-02 的跨 Origin 可达性；保留逐跳分类、snapshot 写回及拒绝路径的正确性要求。
- 本回执只批准设计方向和分批顺序，不授权扩大 Schema、引入新依赖、改变凭据/Realm/Token/SNI 语义，也不代表 G2/G3 验收通过。
- 实施中如发现与冻结契约冲突、需要新增依赖或数据库迁移，立即停止对应批次并提交新的裁决材料。
- 不得因代码已提交或测试通过直接关闭 Finding；必须由独立 Reviewer 对具体 Finding、具名测试和最终代码 SHA 复核通过后才能转为 `CLOSED`。不得合并 `main`、打 tag、发布或部署。

## 状态更新

- D1/D2/D4：裁决已记录，`BLOCKED` 解除为按批次实施；D1/D2 仅作为 C3 的边界输入，本批不增加生产 allowlist 条目、不引入 IDNA。
- D3：按选项 4 执行，只增加拒绝观测，不改变 `GW-02` 安全语义。
- D4：启动 C1（`R-07` 身份 + `R-13` 初始官方快照 + 必要载体），C1 行为必须保持不变。C2/C3 在 C1 独立复核通过后另行启动。
- R-03/R-06/R-07/R-13 仍为 `OPEN_G2`，不因本裁决自动关闭。
