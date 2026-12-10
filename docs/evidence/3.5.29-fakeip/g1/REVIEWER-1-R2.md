# REVIEW-R2 — Reviewer-1 独立复审

## 结论：PASS（设计修订复审）

本人 R1-01..07 均已在设计层闭合，无剩余阻塞。此 PASS 仅针对 R2 补正及其明确纳入的不可变 R1 合成规范，不表示实现、测试、G0–G8、冻结或发布已经通过；不替代另一独立 Reviewer 的结论。

## 审核对象与实际身份

- 唯一入口：`/opt/data/cache/scratch/ml-fakeip-next/control/TASKBOOK-R2.md`
- R2 实际 SHA256：`8e5b17f25a968fbeb72ee43d0a6b76d3b2aa05e2c34a41fd2a26fa0ca6047ab4`
- 纳入正文：`/opt/data/cache/scratch/ml-fakeip-next/control/TASKBOOK-R1.md`
- R1 实际 SHA256：`65f4ab311638668bb3190071866570ea0fdfc6b388e20876578db8542d019330`，与 R2:9 完全一致。
- 实际代码基线：`ee9afa9964e02e76f716dbf246ea2d5b907ba60f`，与 R2:10 一致；candidate 的 `git status --short` 无输出。
- R2:7–12 明确合成关系、冲突优先级及不继承阶段 PASS；不是同时存在两份互相竞争的实施入口。R1 原件未被改写。

## R1 finding 逐项复核

| ID | 设计复审 | R2 精确行号及源码锚点 | 闭合依据 / 后续实现验收 |
|---|---|---|---|
| R1-01 | CLOSED（设计） | R2:17–21；`safehttp.New/checkIP`、`store.CheckEndpointAdmission` | 已指定唯一 `safehttp.ClassifyIP(netip.Addr) AddressClass` 与 `safehttp.IsFakeIP(netip.Addr) bool`，先 Unmap，CIDR 常量仅在同模块；明确删除 SafeHTTP 表内重复字面量，Store 改调用共享判定且保持既有准入链。G0/G3 承担引用枚举和唯一事实源审查。未要求在设计审核前实现这些符号。 |
| R1-02 | CLOSED（设计） | R2:25–31、33–35；替代 R1:57 的 `net.Resolver.StrictErrors` 选型；基线 `safehttp.dialContextFor` 不再作为专用解析证明 | 已改为 DedicatedResolver + `golang.org/x/net/dns/dnsmessage` 显式报文解析，不再声称 StrictErrors 可证明完整 RRset。`FamilyResult{Addresses,RCode,NoData,Error}` 分族保留结果；所有模式均先取 A/AAAA，任何族失败整次 resolver_error。NOERROR 且合法 CNAME 链完成后的无地址才是 NODATA；NXDOMAIN/SERVFAIL/REFUSED/timeout 不再折叠为空族。指定固定 DNS 服务、UDP/TCP、响应校验、CNAME 上限和无系统回退；FI-RES-009/010/011 提供可执行映射。 |
| R1-03 | CLOSED（设计） | R2:39–48；权威 R0.29 §5.4 原七行表 | FI-CAN-001..007 逐行恢复原表，包括 A 非法、AAAA 非法、混合/跨族；各非法情形都关闭双族。重叠非法条件的结果一致，不构成冲突。健康转换/并发测试独立列为 008，不再冒充七行之一。 |
| R1-04 | CLOSED（设计） | R2:27、30–32、35；R1:74–78 的 DialAuthorization/auto 拨号要求继续有效 | 明确一个 hop 一次完整 Canary resolve、一次完整目标 resolve；attempt 是该 hop 的候选 IP TCP 尝试，复用同一授权解析快照，auto 两族候选不能各自重新查询。HTTP 重发或 redirect 重新评估；CNAME/TC 的 DNS 协议重查与禁止 HTTP 拨号二次解析分开。FI-DIAL-007 分别计查询与候选拨号。 |
| R1-05 | CLOSED（设计） | R2:53–56；`internal/gateway/sni.go installSNIDialer`，尤其 `serverName := host`、策略 `TLSServerName` 覆盖、`tls.Config{ServerName: serverName}` | 本次直接读取基线源码核实：无覆盖以 URL Host 为 ServerName；有覆盖以显式 TLSServerName 同时决定 SNI 和证书验证名。R2 沿此唯一取值，HTTP Host 另保留原 authority，无须实现者自行选择验证对象。无覆盖/有覆盖 fixture 分开，均要求坏证书拒绝。 |
| R1-06 | CLOSED（设计） | R2:76–81；`unifiedwire.go classifyOutcome`、`parallel.go reportSource`、`chunkLease/lease.finish`、`scheduler.ReportOutcome`、`Store.RecordOutcome` | 已命名 `gateway.LocalEgressError{Kind,Cause}` 和三种本地错误，Unwrap 保留 cause；明确归因链传递、中性账本、源 fails/冷却/惩罚零增加，并要求真实 upstream connect 失败仍按原语义记账。FI-LIFE-006 具名覆盖。不再错误要求 Probe 接入 Gateway 类型：Probe.classifyDialError 保持基线隔离。调用链穷举由 G0/G3 验证，不把未实施当设计阻塞。 |
| R1-07 | CLOSED（设计） | R2:49，继承 R1:51；权威 R0.29 §5.3 loopback DEC 分支 | 明确本轮没有已批准 Loopback Resolver 例外，DEC 分支本轮不启用；127.0.0.11/53 不能由实现期自行放开。配置仍拒绝全部 loopback，无遗漏授权路径。 |

## 合成规范的关键一致性

- **DNS 与拨号**：显式 RCode 与分族结果解决了 R1 的证据不足；完整结果检查先于 v4/v6 过滤，同 hop 的数字 IP 拨号共享授权，TC/CNAME 不被错误计为 HTTP 二次解析。
- **Canary 与错误**：内容 invalid 关闭 FakeIP 但不阻断同 Resolver 普通公网；DNS 错误与 invalid 分离，不借旧授权/系统 DNS 回退。
- **Transport/Token/代际**：R2:61–72 把 runtime 接到 Options/main/Gateway.New、独立 TokenRT/cache/generation，保留 meter/auth 包装；Token 每个 RoundTrip 完整检查后才发送 HTTP，无预解析再二次解析；专用模式 H1 不复用且关闭 H2，禁用模式保留基线池。
- **门禁与证据**：R2:90–92 保留 G0/G1 前置但不循环要求先修生产代码；缺 E3 不冒充 E2 为真实拦截证据，也不阻止继续完成可执行工作。G0 尚待收口，本报告不认定其 PASS。
- **权限**：R2:12–13 与纳入 R1:8/26/167/169 保持生产/凭据/发布边界、超时不等于授权、旧分支保留、本地可发布与远端供审分列。本复审没有新增任何授权。

## 工具证据与范围

1. `read_file` 全读 R2（92 行）与不可变 R1（171 行）；按 R2 冲突优先规则核对上述七项，不读取另一审核线报告。
2. `sha256sum TASKBOOK-R1.md TASKBOOK-R2.md` 返回本报告绑定的两个完整 SHA256。
3. candidate 中 `git rev-parse HEAD` 返回 `ee9afa9964e02e76f716dbf246ea2d5b907ba60f`；`git status --short` 空。
4. `git show HEAD:internal/gateway/sni.go` 实际返回 installSNIDialer，确认显式 ServerName 的基线语义；没有为非必要范围扩查。
5. 一次 `execute_code` 调用被无人值守审批拦截，返回未执行、tool_calls_made=0；随后以普通工具取得所需读数，不影响上述证据。
6. 未运行实现、build/test/race 或真实网络实验；生产能力仍需 G2 实现及 G3–G8 实证，不能凭本次设计 PASS 宣称已完成。

仅创建本报告，未修改 R1/R2、源码、配置、分支或外部系统。**Reviewer-1 设计结论 PASS；RELEASE_READY 仍为 false。**
