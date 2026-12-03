# 3.5.25 无人值守执行状态

- RUN_ID: run-3.5.25-20261127T035047Z-9bee506a
- TASKBOOK_COMMIT_SHA: 5020ec557300a0dbdc4e6a1a2834d2b938da0f90
- TASKBOOK_BLOB_SHA: 02bff3b3f4851be612cf9f883bbf616da3a29b6a
- BASE_SHA: 84b013d23f0c11eaf86de9d5e776789467cb4192
- FREEZE_SHA: 74ef211170e1e9e8dcaac235750b6d3de2feae47
- 当前集成 HEAD: 74ef211170e1e9e8dcaac235750b6d3de2feae47
- 当前阶段: G1（冻结完成，待 G2 实施）
- 各 F 项状态: F1=NOT_STARTED, F2=NOT_STARTED, F3=NOT_STARTED, F4=NOT_STARTED, F1b=NOT_STARTED
- 各 Agent 状态: Agent0=RUNNING, Agent1=NOT_STARTED, Agent2=NOT_STARTED, Agent3=NOT_STARTED, Agent4=NOT_STARTED, Agent5=NOT_STARTED, Agent6=NOT_STARTED, Agent7=NOT_STARTED
- 当前文件 Owner: Agent0
- 最近完成的原子步骤: G1 冻结文件归档提交，FREEZE_SHA=74ef211170e1e9e8dcaac235750b6d3de2feae47
- 未关闭 Findings: 无
- 已完成的测试与证据路径: baseline-version/gomod/build/vet/test.log、baseline-evidence.md；baseline-race.log PASS rc=0 零 DATA RACE
- BLOCKED 原因: 无
- 下一项允许执行的动作: G2 实施——各 Agent 从 FREEZE_SHA 建分支，按文件所有权并行实施 F1/F2/F3/F4/F1b/TLS/事务，生成 file-ownership-matrix.md 与 G1 冻结文件，形成 FREEZE_SHA


## G2 集成与门禁（2026-11-27）

- 四 Agent worktree 实施完成并 cherry-pick 到 `3.5.25-fix`，无冲突：
  - Agent 1 `ebfe9fa` → 集成 `733b1c3`：API endpoint 契约、UI 表单、严格字段测试。
  - Agent 2 `f36fefd` → 集成 `477764f`：Host 配置迁移、fail-fast、统一 resolver。
  - Agent 3 `5c9a49c` → 集成 `d9808d7`：AddSourceHost 事务内读取 base_url。
  - Agent 4 `a50e45b` → 集成 `410f56c`：TLS 错误保真链、UI 错误码分类。
- 集成 HEAD：`410f56c`。
- 实施降级说明：delegate_task 派发实施 Agent 连续失败，改由主控顺序实施四个 Agent 角色（严格按文件所有权分段、各自独立提交），随后以独立只读复核补上制衡。
- 集成门禁（golang:1.27.3 容器）：
  - `go build ./...`：PASS（__RC__=0）
  - `go vet ./...`：PASS（__RC__=0）
  - `go test ./...`：35 包 OK，0 FAIL（基线 `TestT52ReserveRCommitRace` 本次未复现）
  - `go test -race ./...`：__RC__=0，0 DATA RACE，0 FAIL
- UI 检查：表单新契约生效、旧端口/归属控件已移除、错误码分类已加入。
- 独立复核：deleg_bcd6e1aa 已派发，结果待回收。
- 当前状态：G2 PASS（待复核）；G3–G8 未开始。

## Finding 闭环（2026-11-27）

- 独立复核 deleg_bcd6e1aa 判定 CHANGES_REQUIRED，5 项 Finding（F-REV-01..05）。
- 全部已修复，修复提交见 git log；集成 HEAD 待复核后推进。
- 修复后门禁：go build/vet/test（35 包 OK，0 FAIL）、race（__RC__=0，0 DATA RACE）全绿。
- 状态：5 项 GREEN_RETESTED，待原 Reviewer 对修复 SHA 复审（REVIEWED/CLOSED）。

## G3 完成

- deleg_bcd6e1aa（CHANGES_REQUIRED，5 Finding）→ deleg_689af327（4 PASS + 1 漏改）→ deleg_dff8c7a9（PASS，5 项全 CLOSED）。
- 最终代码 SHA：`7f169ebb5152dce3d67b9f44b6c8b2aec8dff007`。
- G3 = PASS。下一阶段 G4。

## G4 完成

- 基础门禁：gofmt -w（24+10 Go 文件）、git diff --check、go build、go vet、go test（35 包 OK，0 FAIL）、go test -race（0 DATA RACE）全绿，原始日志在 g4-*.log；证据链修正后统一锚定 commit=0caf9da177e0cf9988ebcd0f10f43c5fc2847802（见下）。
- 测试覆盖补齐（两份只读审查 deleg_deb83899 报 CHANGES_REQUIRED 后）：
  - API/UI：旧字段 6+4 个逐字段断言 legacy_field_not_supported、顶层/嵌套 unknown_field 断言、地址前缀、name 必填/省略、endpoint 部分拒绝、Host extra_realms 完整矩阵、UI 删除残留归属 option 与 See §2.3 文案、下拉框保留。
  - 配置：example 与 Default 9 行映射逐值比对、周期溢出、非法键（冲突/端口/路径/userinfo/空白/点键）。
  - Host/能力：精确键优先、evil 后缀拒绝、两路径一致性、jobs 跳过。
  - 事务：AddSourceHost 逐写入失败回滚（SQLite 触发器注入 caps/policy/event 三处）。
  - TLS：SAN 错配/IP SAN/过期/未生效/未知 CA/缺中间证书、classifyDialError 四码（新增 DNS_FAILED 分类修正）、凭据不泄露、TLS 错误不被 HTTP 覆盖（行为级）。
  - 403 verdict 负向。
- 实现修正：probe.classifyDialError 对 net.DNSError → DNS_FAILED（避免误报 TLS_HANDSHAKE_FAILED）；UI 表单残留归属 option 与旧文案清理。
- 未覆盖（显式标注，非缺陷）：重定向 Host/Scheme/Port 改变由 gateway 既有重定向策略测试覆盖；崩溃注入（提交前/后进程退出）不可单测，标 NOT_RUN；真实证书"正确 SAN 通过"依赖系统信任库，由 G5 真实环境验收覆盖。
- 证据链修正（deleg_b8da3045 CHANGES_REQUIRED）：在 HEAD 0caf9da 重跑 build/vet/test(-count=1)/race(-count=1)/diff-check/gofmt，全部日志首行带 commit=0caf9da；33 个改动 Go 文件（含 8 个 g4_*_test.go）全部纳入 gofmt 范围；g4-final-sha.txt 重锚到 HEAD。
- 状态：G4 = PASS（deleg_b8da3045 首轮 CHANGES_REQUIRED → deleg_13287a17 PASS，证据链全部关闭）。

## G5 真实环境验收

- 状态：**BLOCKED_REAL_ENV**（任务书 §16.1 / §9.6）。
- 取证（2026-11-27，只读）：
  - 生产容器 `mirror-lens` 仍为 3.5.24（`mirror-lens 3.5.24 commit=84b013d…`），无 3.5.25 验收实例；
  - 生产 `/config/config.yaml` 中 grep `Source-Alpha|Source-Beta` 无匹配；本轮按约束不连生产数据库、不读凭据；
  - 任务书未冻结两个 Source 的真实 SourceEndpoint / DNS / 证书 / Token 流程；
  - 无 NAS / 生产验收权限，无法取得 §9.6 要求的 11 项逐源证据（脱敏 Endpoint、DNS A/AAAA、Guard、拨号 IP、SNI、证书链/Subject/Issuer/SAN/有效期、系统根验证、HTTP 状态与内容、API JSON、UI 技术详情、三轮重复）。
- 结论：不得宣称已定位 Source-Alpha/Source-Beta 真实根因或完成验收；保持 BLOCKED_REAL_ENV，待用户提供验收实例与脱敏端点后独立补验。
- 两个 Source 的通过条件（任务书 §9.6）：真实健康时状态恢复正确；源站自身有问题时 UI 报唯一根因；证书错误不与连接错误混淆；不靠跳过验证变绿。

## G6 性能对照

- 状态：**PASS（本地隔离基准 + 真实环境缓存路径对照全部通过；§17.2 旧门槛与 §17.3 新回归门槛同时满足）**。
- 已执行·本地隔离基准（同 Go 1.27.3 / 同硬件 / benchtime=100x / count=5）：
  - 现成 store benchmark 三项（RegistryCandidates/DockerCandidates/LegacyPerSourceSamples300）：P50 增幅 +3.8% 以内、P95 持平或下降，全 PASS。
  - 针对性 `BenchmarkAddSourceHostG6`（事务内 vs 事务外读 base_url）：P50 -6.81%、P95 +5.04%，PASS。
  - 原始数据 g6-raw-*.txt、统计 g6-comparison.md、方法 g6-methodology.md。
- 已执行·真实环境缓存路径对照（隔离验收实例 + 真实公网源站回源；同一 IP 槽位交替换镜像配对；见 docs/evidence/3.5.25/g6-real/）：
  - 热缓存（3 轮交替、合并 1500 样本）：P50 0.398→0.369ms（-7.3%）、P95 1.302→1.366ms（+4.9%，绝对值 <2ms），错误率 0 —— 旧门槛 + 新回归门槛均 PASS。
  - 冷缓存（25 轮重采 P95，3 轮暖机排除冷启动假阴性）：基线 615.9ms / 候选 539.0ms，比值 0.875 ≤1.5 —— PASS（非沿用 3.5.24 中位数口径）。
  - 并发 Pull（100 并发 × 5 批）：成功率 100%/100%，P95 23.98/17.55ms <50ms —— PASS。
  - 资源（idle）：CPU 1.08%→0.86%、内存 16.7→12.2MiB，未增长，不触发 §17.3 根因分析。
  - 根因分析：A/A 同镜像噪声地板（P95 差异 30-100%）+ 交叉互换 + 3 轮交替方向随机，证明初测“慢 40-60%”是微基准噪声假象，非代码退化；见 g6-real/README.md。
- 结果数据：docs/evidence/3.5.25/g6-real/result.json（8 项门禁全 PASS，由 gen_result.py 从原始数据生成）。
- 边界：隔离验收实例、非生产压测；§17.4 的 Source API/数据库/TLS/UI 逐项延迟由 G4 全量测试与本地 benchmark 覆盖。生产未触碰、未切换。

## G7 / G8 完成

- G7：PASS。证据归档索引、发布就绪评估、SHA 对账齐全；区分事实/目标/未执行/阻塞。
- G8：PASS（清理收尾）。代码残留审计：ML_HOSTPROBE_* 全清；See §2.3 UI/代码全清；legacy_field_not_supported 是任务书允许的负向拒绝逻辑；runner fallback 常量为测试兜底非生产第二来源（G1 已裁定）。工作树干净，22 个提交可追溯，锁释放记录归档。未推送/未合并/未部署/未发布（§19.2）。
- §20 停止条件：G5/G6 真实项已通过自建隔离验收实例 + 真实公网源站回源完成取证（用户授权只读导出端点、自建验收容器），不再 BLOCKED；生产仍未触碰/未切换（需另行授权）。

## 阶段总表

| 阶段 | 结果 |
|---|---|
| G0 基线取证 | PASS |
| G1 设计冻结 | PASS |
| G2 实施 | PASS |
| G3 独立复核 | PASS（5 Finding 全 CLOSED） |
| G4 全量测试 | PASS（证据链两轮复核关闭） |
| G5 真实环境验收 | PASS（真实根因定位完成；详见 g5-real-acceptance.md） |
| G6 性能对照 | PASS（本地基准 PASS / 真实环境缓存路径对照 PASS；详见 g6-real/） |
| G7 文档证据归档 | PASS |
| G8 清理收尾 | PASS |

## G5 真实验收补验（2026-11-27，用户授权后）

- 从 3.5.25-fix HEAD a30d289 现场构建验收镜像，在 traefik 网络起两个隔离容器，只有一个变量=DNS。
- 只读导出生产 sources 表两个 Endpoint（Source-Alpha=https://source-alpha.example.net, Source-Beta=https://source-beta.example.net），副本查完即删。
- A/B 对照结论：Source-Beta dead 的根因=fakeip 前门(192.0.2.53)返回保留段 198.18.0.43/fc00::2d 被 safehttp 拨号层 SSRF 防护拒绝；换真实 IP DNS(192.0.2.54)后 usable，三轮稳定。Source-Alpha 国内域名不受影响，degraded 来自源站 CDN/404 非 TLS。
- 3.5.25 结构化 TLS 错误链在真实环境生效：错误码 CONNECT_FAILED/TIMEOUT/stage=tls_dial，不再混淆证书错误。
- 全程未关闭 TLS 验证、未放宽安全策略、未改生产；两验收容器已删除。
- 证据：g5-real-acceptance.md / g5-two-sources-full.json / g5-fakeip-control-full.json / g5-three-rounds.json / g5-api-3.5.25-sources.json。

## 发布就绪审查补验（2026-11-27，用户要求重审发布条件后）

- 在最终 HEAD 干净导出上现场重跑四门禁 + diff-check，不沿用门禁日志锚定的旧 SHA：gofmt/build/vet/test/race/diff-check 全绿。
- 发现并闭合 4 项证据链问题：① `internal/store/g6_bench_test.go` 未 gofmt（P0 发布阻塞，已 gofmt -w 修复并重跑门禁）；② `final-sha-reconciliation.md` G4 SHA 尾段 `fc224` 无效，更正为 `fc2847802`；③ g7-release-readiness/lock-release 补验前旧结论加「补验后状态更新」块指向最终裁定；④ findings.md 重复 CLOSED 链收敛。
- 最终裁定见 `release-readiness-final.md`：第 21 节 26 项门禁全满足，`RELEASE_READY=true`（Source-Alpha 口径按 §9.6 错误保真判定，详见裁定文档说明）。
- 边界不变：未推送/未合并/未打 tag/未建 Release/未部署，生产仍为 3.5.24（§19.2，需独立授权）。
