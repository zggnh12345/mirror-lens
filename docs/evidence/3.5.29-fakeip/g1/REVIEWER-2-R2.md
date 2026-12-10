# Reviewer-2 TASKBOOK-R2 独立设计复核

## 结论：PASS（仅本 Reviewer 的设计复核）

RV2-01..04 全部设计闭合，无剩余阻塞设计 finding。本结论不等于 G0 已完成、两线 G1 已整体通过、实现已通过或 RELEASE_READY=true；主控仍须核对另一独立设计审核及 G0，再依任务书推进 G2。未实施不作为设计缺陷，不代批准新 DEC。

## 审核输入与身份绑定

- 唯一入口：`/opt/data/cache/scratch/ml-fakeip-next/control/TASKBOOK-R2.md`
  - 实测 SHA256：`8e5b17f25a968fbeb72ee43d0a6b76d3b2aa05e2c34a41fd2a26fa0ca6047ab4`
- 纳入的不可变正文：`/opt/data/cache/scratch/ml-fakeip-next/control/TASKBOOK-R1.md`
  - 实测 SHA256：`65f4ab311638668bb3190071866570ea0fdfc6b388e20876578db8542d019330`
  - 与 R2 L8–9 引用一致。已重新阅读两部分；冲突按 R2 L7、L12 的优先级处理，不将 R1 独立执行。
- 基线仓库：`/opt/data/cache/scratch/ml3528-completion-r3/candidate`
  - 本次只读 `git rev-parse HEAD` 实测：`ee9afa9964e02e76f716dbf246ea2d5b907ba60f`。
  - `git status --short` 输出为空。未改源码、任务书、配置或分支；未参与实现、未读另一线报告。
- 旧独立报告：`/opt/data/cache/scratch/ml-fakeip-next/review-2/REVIEW-R1.md`
  - 本次实测 SHA256：`4367a5363c7c6893169ef6a9cdb2bc37acb2d1de9bd95b15d65cc753af8afcf1`。
  - 旧报告保留不改；本报告仅更新设计复核结论。上轮最终消息未给出实测报告哈希，本次补记，不倒填历史。

## 逐 finding 复核

| ID / 原级别 | 修订条款（R2 行号）与基线符号 | 反例消除及结论 |
|---|---|---|
| RV2-01 / P1 | L61、L64、L70、L72；`gateway.New` 的 `tokenAssemblyGeneration`/`guardGen`/`transportGen`，`tokenCacheKeyWithGen`、`tokenCache` | runtime 明确拥有唯一 generation、ResolverID/实例、Guard/Transport 代次与 TokenCache；认证字段取自同一 runtime，不另用进程计数生成一套代次；新代新 cache、不复用指针，整代 atomic swap、旧在途同代。FI-TOK-007 要求同逻辑 key 的新旧代不同 token 且旧 cache 零命中；与 R1 L74、L90、L99 合读，消除新旧对象拼接及跨代缓存命中反例。**设计 CLOSED。** |
| RV2-02 / P1 | L65–66、L69–70；`registryAuthTransport.RoundTrip`、`PolicySnapshot.Allows`、`fetchToken`、`tokenEndpoint`，新增 `NewTokenTransport` | Realm 唯一网络安全点为 Token RT 的 RoundTrip：strict literal 检查→同 DedicatedResolver 完整 A/AAAA→FakeIP/错误拒绝→才发送；每个 Token redirect 也走此入口。认证层仅先做静态 `policy.Allows`；明确不在认证层预解析、不向 v2auth 引入网络 I/O。Auth Owner 归属和 FI-TOK-002 的 TCP/HTTP/Basic 零访问断言齐备。**设计 CLOSED。** |
| RV2-03 / P2 | L60–67、L72；`main`/`gateway.Options`/`Gateway.New`/`registryAuthTransport`/`fetchToken` | `Options.FakeIPRuntime`、main 成对配置构造与错误失败、同 runtime 派生 cli.Transport/独立 tokenRT、保留 meter/auth/redirect 顺序并禁止被 guard.Client 覆盖，均有字段级落点；G0/G3 四符号与实际 RT 入口逐字段核查，主控单写与 Runtime/Auth owner 分工明确。消除“只实现 resolver 未接生产 cli/tokenRT”的反例。**设计 CLOSED。** |
| RV2-04 / P2 | L83–86；R1 L141 `gofmt -l .` 与 G4 wrapper | exit0 且 stdout 文件列表为空、stderr 为空才 PASS；wrapper 元数据不算命令输出，每条 G4 记录判据、输出、退出码与最终 SHA；禁止 skip 冒充覆盖。不能再以 gofmt 返回 0 掩盖未格式化文件。**设计 CLOSED。** |

### 对旧建议的明确修正

接受 R2 L69 的 Token RT 唯一安全入口，取代本 Reviewer 旧报告 RV2-02 中“在 registryAuthTransport 预解析 Realm”的实现建议。预解析后再让底层 Transport 域名解析会产生 TOCTOU；R2 与保留的 R1 L76、L78 合读，要求授权结果绑定实际数字 IP 拨号、Control 校验 attempt 成员资格，不能校验一组 IP 后把域名再交给普通 base Transport 重解析。v2auth 保持纯静态策略层正确，不要求为满足旧建议而添加网络 I/O。

`base RoundTrip` 是安全 Token RT 校验后调用的底层发送动作，不等于 `tokenEndpoint()` 缺 tokenRT 时退回普通 `t.base`。R2 L65、L70 明确专用模式缺失返回错误 RT，所有生产模式独立 TokenRT；legacy nil 退路仅能隔离在明确测试构造，main/Gateway.New 不得到达。FI-TOK-008 以 base 零访问验证该约束。

## 继承范围与门禁复核

- R2 L13、L90–92 保留本轮实施授权及 G0/G1 前置门禁，不移植旧阶段批准、不将 3.5.28 的旧排除扩展到本轮，不授权生产、凭据读取、main/tag/release/GHCR 操作。
- R2 DNS 显式消息查询、两族错误分类、CNAME/TC 协议重查与 HTTP 二次解析的区分，以及同 hop 一次解析/Canary 快照，是 R1 原解析选型与 per-attempt 措辞的明确替代；未发现与本轮四项闭环冲突。
- R1 L86–93 的 O/A/B/C、target-first、no-reauth、allowlist、跳数、凭据目的地、Probe/Pin/Discover 隔离、Store literal 拒绝，以及 L53 无 Schema/业务身份改动仍有效；R2 没有放宽这些安全边界。
- R1 L103–111、L139–153、L165–171 的基线与正式全量测试、最终代码 SHA/文档 SHA 分列、代码变更重签、Dockerfile 实构建和非虚构 VCS 字段证据仍有效。
- R1 L157–161、L169 的 E1/E2/E3、真实双栈拦截证据、关闭模式 p95 增长≤10%、误授权 0、资源增长调查及无 E3 不得 RELEASE_READY=true 均继续有效。R2 L92 明确缺 E3 不停止其余可执行工作，且不得模拟冒充实机。

## 边界与后续验收

本次是同一 ee9 基线上的文档设计复核，没有运行产品、基线全量测试、Docker 构建或 E2/E3/性能验收，也未核验 R2 L86 所述 wrapper 历史日志事实；该条是主控待以原始日志证明的执行收口要求，不在此报告中宣称已通过。上述实现和测试责任仍属于 G0、G2–G8，尤其 G3 必须逐项验证实际 RT 接线、数字 IP 钉住、无 base 退路、新旧 cache 隔离以及真实头部目的地。

本报告只对所列 R2/R1 字节给设计 PASS；规范变更应重新绑定字节并评估是否重审。本 Reviewer 未关闭另一线 finding，也未代替主控冻结或发布批准。
