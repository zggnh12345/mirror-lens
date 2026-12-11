# R4 独立设计复审 A

## 结论：PASS

**R3 原审核 A-01、A-02、A-03 均在设计契约层闭合；未发现需要阻断 R4 的新增安全矛盾。** 本结论针对 R4 与固定 R3 组成的可实施任务书，不是代码、正式门禁或发布验收 PASS，不授予冻结、commit、push 或生产操作权限。单份审核不代表两名独立 Reviewer 的 G1 已整体通过，`RELEASE_READY` 不能据本报告改为 true。

## 1. 审核对象与实算身份

| 对象 | 本次实算/查阅结果 |
|---|---|
| R4 | `/opt/data/cache/scratch/ml-fakeip-next/control/TASKBOOK-R4.md` |
| R4 SHA-256 | `411995333dc01be1f440732c81f027775a26484534a9b514c5afca193e9e72d5` |
| 固定 R3 | `/opt/data/cache/scratch/ml-fakeip-next/control/TASKBOOK-R3.md` |
| R3 SHA-256 | `a5f608e80fa26f777ca6705b04dd474b5e0fc37d851980e4e87d14b9d5a37fae`；与 R4:3 指定值一致 |
| 原 A 报告 | `/opt/data/cache/scratch/ml-fakeip-next/review-r3-a/REVIEW.md`，逐项复核 A-01 至 A-03 |
| 唯一源码快照 | `/opt/data/cache/scratch/ml-fakeip-next/checkpoint-before-switch-r3` |
| 快照 Git HEAD | `ab5bdbfa0a910ca3615184dece1d12b6e6542db1`；实测存在 tracked 修改及 untracked 文件，HEAD 不代表完整受检内容 |
| 文档指定产品基线 | `ee9afa9964e02e76f716dbf246ea2d5b907ba60f`；本次未验证其旧 G0 日志或产品字节对应关系 |

已完整读取 R3、R4；未读取 R1/R2 或另一 Reviewer 报告。所有下述源码路径相对上述唯一快照。R4:3 的覆盖关系是本轮规范依据：R1/R2 不再有隐式规范效力，冲突时 R4 优先。

## 2. 原问题闭合核对

| 原问题 | 裁定 | 落点及闭合依据 |
|---|---|---|
| A-01 / TLS 身份与连接复用 | CLOSED / design PASS | R4:7–11 明确默认身份保留普通池/H2；显式 SNI 覆盖每请求独立 Transport、禁止该请求连接复用且仅对此关闭 H2。有效名变化后新请求不能走旧身份连接，旧在途可完成；Token 不安装 Endpoint SNI 路由。顺序与并发 A/B 的真实握手、连接 ID、默认身份复用/H2 及 Token 隔离均有验收要求，另明确手写 TLS 的独立 10 秒或更小父 deadline。 |
| A-02 / 禁 commit 与正式身份冲突 | CLOSED / design PASS | R4:15–19 将候选身份改为 `CANDIDATE_TREE_SHA256`，区分 `BASE_HEAD` 与 `SOURCE_HEAD`，禁止以旧 HEAD 或空 status 代替。枚举 tracked/untracked、排序路径、mode、内容哈希及链接目标，manifest 在树外；导出同一受检集合、禁止复制 .git、逐项校验。构建、容器、独立审核、归档及 G4 前后复算均绑定同一内容身份；G8 的干净明确定义为相对封存候选无变化，不要求清除实施成果。 |
| A-03 / 不固定的旧门禁继承 | CLOSED / design PASS | R4:3 撤销 R1/R2 的规范性继承；:23–48 展开 G0–G8，G0 列日志与校验条件，G4 给实际命令与证据要求，G6 给场景、样本、分位算法、失败分母、阈值与资源条件，G5 明确真实环境缺失传播为非发布就绪。:25、40、50 固定测试 ID、Owner、映射字段和日志位置，并要求逐项确认真实 RUN。实际包/TestName 允许实施交付时补齐，不冒称当前已有测试。 |

### A-01 的修订不是恢复旧问题

R4:7 的“按 origin 与有效验证名分开池”是隔离目标；:9 明确选择每请求独立覆盖 Transport，是比跨覆盖身份分池更严格且有界的具体实现，不要求创建无限缓存。普通默认身份的复用/H2 与显式覆盖请求的禁复用分属不同集合，不构成矛盾。原 A-01 提出的“相同身份仍可复用”据 R4 的显式取值限于普通默认身份；不再要求显式覆盖身份跨请求复用，也不要求对其验证 H2。

R4:9 的 Body 关闭/读完后的 `CloseIdleConnections` 是回收要求，不能被实现为唯一的“禁复用”机制；必须同时兑现该条前半句的连接不复用约束。错误返回和取消也须完成资源回收，接受 R3:28、58 与 R4:44 的生命周期及无泄漏验收。上述是现有条款的执行含义，不是新增阻断条件。

## 3. 只读源码交叉核对及安全扫描

| 核查项 | 实际源码事实 / 设计判断 |
|---|---|
| TLS 覆盖为什么不能只修拨号器 | `internal/gateway/sni.go:15–24` 对裸 Transport 做类型断言并安装 `DialTLSContext`；:34–39 在建连时从请求策略取验证名并手写握手。`internal/safehttp/safehttp.go:304–314` 是共享 Transport，开启 H2，设置 10 秒 TLSHandshakeTimeout。现状不能证明跨身份复用安全，手写握手也不能仅以 Transport 字段证明其超时已经落实；R4 规定的是待实现的修复。 |
| 包装次序与 Token 分离 | `internal/gateway/gateway.go:282–291` 建立 Gateway Client 与独立 Token RT；:303–326 显示计量位于认证重试下层。R4:7 要求身份路由在 guard URL 检查之后、原认证/计量包装以内，保留既有边界。快照 :294–298 还存在旧 Runtime 替换分支，按 R3:19、43 应删除，不认作 R4 已实现。 |
| Token 不因地址授权而获得凭据权限 | `internal/gateway/registryauth.go:198–201` 在缺独立 Token RT 时拒绝；:244–258 保留 Token redirect 守卫。R3:9、19、31 保留 Realm/Origin/no-reauth/allowlist 与身份缓存边界；R4:7、11 再排除 Token Endpoint SNI 覆盖。没有以统一 bool 合并数据面池或放宽凭据目标的条文。 |
| 来源证明及 literal | R3:11、23–27、32 未被 R4 放宽：FakeIP literal 各入口永拒，先 Unmap，仅本次系统 DNS 域名结果可带来源拨号；CheckIP/Strict/Pin 无新权限；不把域名重新交数字拨号器，不接受 header/context/库存地址伪造来源。R4:42、50 保留逐入口实测与映射要求。 |
| 自足身份与证据链 | R4:17–19、30、46、48 覆盖候选清单、构建上下文、前后不变性、归档解包校验和外置最终包哈希，未把 manifest 自身摘要写回自身；禁止 commit 与未提交实施成果可保留不再冲突。源码/测试改变使旧正式证据失效。 |
| 性能与失败可见性 | R4:44 明确每场景 5 轮、每轮 100 正式尝试、10 次预热另计、nearest-rank；成功延迟与含失败终止延迟分别报告，失败不丢分母。off 新增错误 0、成功 p95 增长不超过 10%；on 无同路径基线不造比值，受控健康成功率 100%、误授权 0；资源持续增长/泄漏阻断，超过 15% 必须解释与隔离重复。不存在依赖旧版才能判定通过的性能数值。 |
| 真实环境与回退 | R4:42、48 区分 E2 与 E3、要求双族实际证据、缺失阻断发布而非停止其他门，并要求隔离回退和旧版本原配置启动；没有授权修改生产路由、敏感配置或以受控环境替代真实接管。 |

本次没有发现上述目标之间新增不可同时满足的安全要求。没有要求恢复专用 Resolver、Canary、Gateway-only、纯 FakeIP 答案限制，亦未把 ordinary Token/Probe/Discover 域名流量重新排除在统一开关之外。

## 4. 门禁与证据状态

| 门禁/对象 | 状态 | 证据类别 | 剩余事项 |
|---|---|---|---|
| 本报告的 R4+固定 R3 设计复审 | PASS | design ruling | 无必须修订项；不代表其他独立 Reviewer 结论。 |
| G1 整体双 Reviewer | NOT_RUN（整体未由本报告核验） | to-implement requirement | 主控须汇总同字节独立报告；本次不读取另一份报告。 |
| G0 基线、来源图、官方工具链校验 | NOT_RUN | to-implement requirement | 本次只实算任务书哈希与查询快照身份，未复用/验收旧日志。 |
| G2/G3 实施、测试映射、代码审核 | NOT_RUN | to-implement requirement | 需实际完成封存及同摘要独立代码审核；快照不是完成证明。 |
| G4/G6/G7/G8 正式测试、性能、归档、清理与回退 | NOT_RUN | to-implement requirement | 本次未执行，不能写技术门禁通过。 |
| G5 E1/E2 | NOT_RUN | to-implement requirement | 无单测或受控网络执行证据由本报告产生。 |
| G5 E3 | NOT_RUN | needs-real-environment | 未探测环境；不虚称已实测或已确认环境缺失。实际缺证按 R4 传播 BLOCKED_REAL_ENV。 |

**裁定：可将本报告作为 G1 的一份独立设计 PASS 输入；不得据此将 G0–G8 或 RELEASE_READY 记为通过。**

## 5. 副作用与限制

仅新增本文件 `/opt/data/cache/scratch/ml-fakeip-next/review-r4-a/REVIEW.md`。未修改任务书、源码、原报告、技能或配置；未 commit/push/tag，未访问生产或凭据，未运行构建、测试、容器、网络探针或清理命令。只读代码检查只覆盖本报告列出的相关调用链，不冒称全仓实施审计完成。
