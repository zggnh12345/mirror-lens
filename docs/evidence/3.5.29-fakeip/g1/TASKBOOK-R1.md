# Mirror Lens 3.5.29 Gateway FakeIP 实现无人值守任务书

- 修订：R1，主控合并稿，DESIGN_REVIEW_PENDING；不是技术 PASS。
- 目标：真正实现 `198.18.0.0/15`、`fc00::/18` 的 Gateway 域名解析授权拨号；不是全局解除 SSRF。
- 唯一代码基线：`ee9afa9964e02e76f716dbf246ea2d5b907ba60f`（已发布 3.5.28）。
- 实施分支：`feat/3.5.29-gateway-fakeip`，独立 worktree，从该基线建立；不覆盖任何旧分支。
- 3.5.29 是主控选用的工作版本号，不冒称所有者明确拍板。实时远端 main 已核为上述 SHA，未返回 heads/3.5.29；本地 origin/3.5.29=4d37d067 是历史缓存引用，不得写成实时远端事实。
- 依据用户本轮明确要求，自动完成两稿、主控汇总、两名新独立设计审核、范围内实现、独立代码复核及全部验收到可发布；不包含生产配置、DNS/路由变更、重建已有容器、敏感凭据读取、推送令牌解密、main 合并、tag、发布、GHCR 推送或切生产。
- 当前 `RELEASE_READY=false`；G0=RUNNING，G1=REVIEW_PENDING，G2–G8=NOT_STARTED。

## 0. 来源、权限与合并裁定

规范参考为基线 docs/3.5.25-unattended-delivery.md、docs/3.5.27-unattended-delivery.md；同时核对 skill 所载 3.5.27 R2.3-20 权威分支来源，只借用治理结构，不把旧版阶段批准搬到新版本。
FakeIP 技术来源是基线 docs/drafts/3.5.28-r29/3.5.28-版本总任务书-R0.29.md 的 §5.2–5.9、§14、§26。3.5.28 曾排除生产 FakeIP 实现，本轮用户明确要求新增实现，不改旧范围历史。

独立草稿原件保留：
- A：../author-a/TASKBOOK.md，SHA256=8ea6b5c3a6b270e53bddf0742a05621149cab0ed7ac63212364c24ba9a583f8a。
- B：../author-b/TASKBOOK.md，SHA256=b70a5dc818a15466112c7fc6067064875a7cb70b5470704c7886818ffc343e2d。
原稿是提案，不是并行规范；本文件及后续明确取代修订才是唯一实施入口。两作者独立会话、只读同一仓库，并非独立 worktree；不夸称物理或模型独立。

主控实际比较后裁定：
1. A 的 v4/v6 只查单族与完整 A/AAAA 校验冲突，采用 B 的所有模式都取完整 A/AAAA，整组检查后才按模式选择。不能隐藏未选族的恶意结果。
2. A 只对 FakeIP 禁连接复用仍可能让域名先公网后 FakeIP 时跳过新解析，采用 B：专用 Resolver 模式的所有出站 Transport 禁 keepalive 且关闭 HTTP/2；每 hop 每 attempt 完整授权，关 H2 防多路复用绕过。关闭 FakeIP 配置时基线路径保持原池。
3. Canary 任一非空族非法必须全局 invalid，关闭两族，不能只关闭非法族。原文 §5.4 已回源，不再留待核验。
4. 原稿的 SIGHUP 新接口不是本轮必需，采用启动装配+重启生效；不新增配置 API/信号/文件监视器。内部 runtime 构造与替换契约测试代际，不宣称存在生产热加载。生产配置文件变化只有重启后生效。
5. 不以询问超时推定批准，不作废/删旧分支，不把远端推送硬塞进技术 RELEASE_READY；本地可发布包和 REMOTE_REVIEW_READY 分列。需凭据时不解密、不以技术闭环替代安全授权。
6. A 的 canary .invalid 示例弃用，配置文档仅写 `<canary-domain>`，明确不可直接运行；测试保留域只在显式测试 DNS 中映射。
7. G1 不要求先修复尚未授权实施的基线产品 P0/P1；要求每项已有设计处置与测试映射。G3/G4 前才要求实现内安全缺陷全部闭环，消除 G1/G2 循环。
8. 本地受控网络证据与真实现网拦截证据分开；真实 socket 不自动变为现网 REAL_PASS。任何缺项不以模拟替代，不假报可发布。

历史 FIP-001/002/003/005/006/009/010/011 的已批取值仅在对应语义范围继承；004 为 R0.5_CONTRACT_FIXED，不伪装 APPROVED。新事项只作技术实现选择，不新增所有者 DEC APPROVED；若确实与既有冻结安全语义冲突，保持相关项 BLOCKED，其余工作继续。

## 1. 基线事实与真实锚点

基线工作树此前核实干净；以下必须 G0 重新记录 Blob 和符号，行号仅作定位：
- safehttp.go New:61–88：两个 FakeIP 前缀已在永久拒绝表；checkIP:139 先 Unmap；dialContextFor:244，auto 交标准拨号、强制族用 DefaultResolver；clientFor:304。
- main.go probe.Configure:205、Gateway Guard/TokenGuard:439；Probe AllowPrivate 现被 Gateway 共用，不能借新功能放宽它。
- gateway.go New:280–318 装配独立 Token；Registry redirect:715–854；registryauth.go fetchToken:198–257 使用传入 RT；registryprivate.go token key:177–194 有 Endpoint/Policy/Guard/Transport 代次骨架。
- store/endpoints.go CheckEndpointAdmission、AddEndpoint；endpoint_batch.go BatchUpdateEndpoints；host.go ReplaceEndpoint；merge.go MergeNodes：现有 literal 拒绝必须保留，不无故重写生命周期。
- pin.go pinnedClient 为严格钉住出口；probe.go tlsInfo/tlsDialTarget 用独立系统解析；Discover 默认 SafeHTTP。
- Dockerfile 使用 golang:1.27-alpine，二进制路径 /usr/local/bin/mirror-lens，ENTRYPOINT mirror-lens。Docker COPY 构建未必携带 git 元数据，不能强求其中 VCS stamping 必然存在；以常量、ldflags commit、OCI revision 和来源构建清单证明同一 SHA。

G0 枚举所有出站与入口、Resolver/Redirect/Token/SNI/Host/身份、INSERT source_endpoints 与准入调用者；分别登记已实现守卫和待实现能力。历史 PASS 不继承。

## 2. 单一分类器与配置

分类位于 internal/safehttp，共享唯一前缀事实源，第一步 Unmap。至少区分 Invalid、FakeIP4、FakeIP6、RFC1918、普通 ULA、Loopback、LinkLocal、CGNAT、Documentation、Benchmark、Special、Public。全局 Check/CheckStrict、Store 准入和 runtime 使用同一 FakeIP 判定，不复制表。

精确边界：198.18.0.0 到 198.19.255.255；fc00:: 到 fc00:3fff:ffff:ffff:ffff:ffff:ffff:ffff。198.17.255.255、198.20.0.0、fc00:4000::、fd00::1 不属于 FakeIP，但仍按其地址类别约束，不意味着公网可放行。mapped FakeIP 先 Unmap 再拒绝。

唯一配置：gateway.fakeip_resolver（IP:port）、gateway.fakeip_canary（域名）。同时缺省=关闭；仅一项=配置错误。不得新增 allow_fakeip、自定义 CIDR、环境变量 shadow。Resolver ParseAddrPort、port 非零、不带 zone，拒绝域名/URL/userinfo/path、loopback（含127.0.0.11/53）、FakeIP、unspecified、linklocal、CGNAT、文档和特殊地址；显式 RFC1918、非 FakeIP ULA、公网单播可作 DNS 服务地址，不等于允许这些地址作 HTTP 上游。Canary 必须域名，不接受 literal、scheme、userinfo、path、空标签；不接系统 DNS。

不改 Schema/凭据格式/AAD/Cache Epoch/Endpoint ID/Realm 身份，不持久化 DNS/FakeIP 作为业务身份，不改现有生产配置。

## 3. Resolver、Canary 与 RRset

使用 net.Resolver{PreferGo:true, StrictErrors:true, Dial:固定目标}，Dial 只连显式配置 IP:port，支持 UDP 与截断后的 TCP；禁止默认 resolver fallback、search suffix 的系统解析捷径和再次域名拨号。查询用规范化绝对 DNS 名（单终点点），Host/SNI 不带尾点歧义。每个请求 hop 得到完整 A/AAAA（包括 NODATA），对错误和空结果明确处理。

所有 auto/v4/v6 均查完整 A/AAAA；只在完整检查后过滤拨号族。NODATA 是空族；NXDOMAIN/超时/SERVFAIL/部分查询失败不是成功空族，不吞错后授权，返回 resolver_error。Resolver 查询失败不使用缓存旧授权或系统 DNS。

Canary 使用同一 Resolver 实例，完整表：
- A空、AAAA空：canary_invalid，两族拒绝。
- A全FakeIP4、AAAA空：只授权4。
- A空、AAAA全FakeIP6：只授权6。
- A全FakeIP4、AAAA全FakeIP6：两族授权。
- 任一非空族含公网/普通私网/越界/错族/混合：整个 canary_invalid，两族拒绝。

Canary 检查在启动完成；每个受控 hop 在处理目标前以同一 Resolver 复验，不后台无限缓存成功态。Resolver错误与canary_invalid区分；invalid 不阻断同 Resolver 的普通公网目标。健康状态本次请求快照局部绑定，不能由并发请求可变共享布尔误授权。启动 Resolver 不可用报告构造失败；普通 Canary invalid 则可以 degraded 启动，不授 FakeIP。单次操作 context 有界，超时沿用已有 dial timeout，不引入隐藏无限重试。

目标 RRset 无FakeIP：按原有 Guard/AllowPrivate 语义，无系统DNS回退。有FakeIP：每个非空族必须全是本族FakeIP，整组不合即拒绝，禁止过滤非法地址继续。合法纯4、纯6、双FakeIP仍必须对应本次Canary族授权；无请求族地址=无可用地址错误。

## 4. 授权、拨号与传输

每跳 immutable DialAuthorization 绑定：原始URL Host、viaDomain、NodeID、实际EndpointID/Gen/Origin、scheme/port、hop、ResolverID/generation、完整resolvedIPs与分类、选中IP/族、Canary授权、policy、GuardGen、Transport类型/代次。官方直连 Node/Endpoint 的0值是显式官方语义，不因字段为0整体拒绝；候选必须真实Endpoint快照，禁止降级Node策略。

授权只能由私有构造函数由可信解析生成，slice深拷贝，不暴露写入口。校验Host/Origin/Endpoint/generation/成员资格。URL literal FakeIP（含mapped）从始至终拒绝；非FakeIP literal遵守原 Guard。

拨号仅用本次候选集合的数字IP:port，无二次DNS。auto 用受控两族竞速，胜者selectedIP=conn.RemoteAddr，失败候选不产生复用授权；取消loser，关闭迟到成功连接，所有等待有界。v4/v6只拨相应族。底层Control验证实际IP属于该attempt允许目标，不单靠允许网段。

TLS按原始URL DNS Host验证；HTTP Host保持原authority；既有显式Endpoint SNI须保留其已冻结语义，不能凭FakeIP覆盖它。不关闭证书验证，不把IP写入Host/Realm/缓存身份。client timeout为0以保持大文件语义，connect/TLS/header分别有界，context控制body。

专用Resolver启用时普通Gateway、Registry、Token全部DisableKeepAlives=true，并关闭HTTP/2（TLSNextProto空映射、ForceAttemptHTTP2=false），防pool复用跳过新授权。禁用模式保留基线池。Token有独立Guard/Transport/连接池，其策略永拒FakeIP域名结果及literal，配置启用时必须同专用Resolver服务，不回系统DNS。不仅是新建Client。

## 5. Gateway/Registry/Redirect/凭据和隔离

Gateway首跳、普通Redirect、Registry/CDN、Token所有RT入口逐个接线，不能认为CheckRedirect自动覆盖自定义RT。保留现有O/A/B/C、disabled/retired/unknown、target-first、跨Origin和allowlist规则，不新增allowlist成员；无授权跨Origin拒绝。

每hop重建授权。A类绑定目标Endpoint快照；B/C no-reauth在读凭据/策略/Challenge之前生效，清Authorization/Cookie，仅既有匿名语义。B/C无显式Endpoint授权时不授FakeIP；普通官方直连按原官方身份显式处理。Registry累计5跳和Token累计3跳沿基线既有门禁，第4个Token跳拒绝，不能通过Realm变更重置。

Realm literal/DNS FakeIP一律拒绝；Basic只到已批准Token目标，Token Transport不可退回t.base。Token key保留Source/EndpointID/EndpointGen/PolicyGen/GuardGen/TransportGen/Realm/Service/Scope及现有凭据身份，generation变化整套cache隔离；未知代次不跨代命中。

Probe/Pin/Discover不读取Gateway配置、不使用Canary或域名授权；Probe allow_private普通ULA兼容照旧、FakeIP永拒；TLS显式解析链独立验证。Pin已钉住和fallback严格拒FakeIP；Discover默认守卫不变。
Store所有AddSource/Add/Batch/Replace/Merge/导入/迁移/遗留入口literal拒绝；失败事务无副作用。不清理生产旧数据，不借安全检查做自动退役或身份变更。

取消必须errors.Is保持context错误，避免把本地DNS/Canary/授权故障算成源故障；定位现有归因入口实现最小typed error区分，不扩展到无关性能旧分支。

## 6. Runtime 代际和生命周期

运行代完整拥有Resolver、Canary策略、Guard、Gateway/Registry/Token Transport及Token cache。启动一次构造发布，配置仅重启生效。内部替换用于生命周期控制及测试，不开放生产热更新入口。若替换，完整构造成功才atomic发布；失败保持旧代；旧代停止接新请求、关闭idle，已有请求保留同代至结束或context取消，不能中途拼新旧对象。关闭所有owned资源，不持久化token/连接池；重启新代重新验证Canary。每hop即使同代仍重新DNS/Canary授权。

## 7. 阶段门禁、所有权、恢复

G0：基线身份、工具链、出口与入口清单、baseline gofmt/build/vet/test/race；基线失败逐条保留并对照，不改旧代码。输出source-inventory、outbound-map、baseline-commands、findings。
G1：两原稿核验、主控冲突裁定、两名未参与起草的设计Reviewer独立审同一R1字节+基线，不互读。所有阻塞设计缺陷修订、回源、重审后才冻结。记录TASKBOOK_BLOB/SHA256与freeze提交。
G2：用户本轮已明确要求实现至可发布，G0/G1通过后按TDD自动推进，不另造审批；不覆盖凭据/生产/DEC保留权限。
G3：两名未实施该范围的代码Reviewer审同一最终提交；不得自己修自己审。P0/P1/安全正确性P2逐项RED→FIXED→GREEN→独立REVIEWED→CLOSED；报告原件不改。
G4：最终代码/测试已提交、工作树clean、G3通过后的正式全量命令。诊断运行另标PRE_GATE，不继承。
G5：实机双栈、真实DNS拦截路径、SNI/Host/凭据/故障。受控实验单列，缺现网条件不得替代。
G6：同机同工具链基线对照与安全误授权0。
G7：台账、证据、身份链、发布包、哈希校验。
G8：隔离资源清理、回滚演练、最终复核，可发布判定。

文件所有权：主控config/main/version/集成；IP Owner仅safehttp分类及Store准入必要调用；Runtime Owner新Gateway resolver/runtime/dial及测试；Auth Owner registryauth/private/redirect及测试。gateway.go共享文件由主控单写，其他Owner给接线建议。实施分批串行或明确互斥，禁止两人同文件。每批先定公共接口，再实现依赖调用者，不留stub。

唯一execution-state.json/或.md记录阶段、任务、PID/后台session、owner、输入输出SHA、下一步、阻断类型；finding-ledger每ID一行，不用批次摘要代替。中断恢复先读台账、git/worktree、真实任务状态，核实未运行后续做，不重发活任务。

## 8. 测试与证据矩阵（每项具名）

- FI-CLS-001..005：两段所有首尾/邻界、Unmap、各类地址、AllowPrivate/Loopback开关全组合。
- FI-LIT-001..005：Gateway/Redirect/Token/Store全入口与mapped literal，无DB副作用。
- FI-RES-001..008：配置成对、严格地址、UDP/TCP、尾点、系统DNS计数0、NXDOMAIN/SERVFAIL/超时/部分族错误、auto/v4/v6完整查询。
- FI-CAN-001..007：§3七类Canary表，健康转invalid双族关闭、invalid普通公网继续、并发状态不串扰。
- FI-DNS-001..006：纯公网/合法FakeIP4/6/双族；任何混合包括未选族混合整组拒绝；空和错族错误；第二次解析计数0。
- FI-DIAL-001..006：成员资格、跨Host/Endpoint/代次伪造失败、selectedIP与实际目标相等、auto取消loser及迟到连接关闭、强制族、无候选失败。
- FI-TLS-001..003：真实TLS原域名SNI/Host、坏证书拒绝、显式Endpoint SNI保持。
- FI-POOL-001..004：关闭模式原池复用；专用模式H1/H2不得绕过DNS；同Host答案变化重解析；代切换cache/pool隔离。
- FI-GW-001..006：普通/Registry/CDN首跳及多跳、O/A/B/C/disabled/retired/no-reauth/计数，不新增allowlist。
- FI-TOK-001..006：literal/DNS/Redirect FakeIP拒绝、凭据目的地、Token独立RT无fallback、缓存全部身份代次。
- FI-ISO-001..004：Probe HTTP/TLS、Pin pinned/fallback、Discover负向且配置来源独立。
- FI-LIFE-001..005：并发、取消、startup错误、重启、新旧代隔离、无goroutine/连接泄漏，DNS故障不污染源健康。
- FI-NEG-001..003：在临时副本删除混合/Token/无fallback守卫，断言相应测试真实失败，不能只编译失败。副本删，原树零注入。

每条矩阵映射实际Go test名/或harness场景、命令、code SHA、日志及退出码。不支持/未执行写NOT_RUN/BLOCKED，不写PASS。Fixture保留域可在专用测试DNS映射，不代表公网canary。

## 9. 全量命令与构建身份

先发现真实工具链（PATH无go已实测，不猜旧路径），记录go version、env、OS、CPU/内存预算、Docker版本。优先已有工具链；不可用用项目匹配Go1.27临时容器，代码通过docker cp或已有挂载，不新增宿主bind mount。测试TMPDIR=/tmp只限测试进程，证据位于scratch。

串行保存每条argv/cwd/环境白名单/开始结束/退出码/HEAD/stdout/stderr/SHA256：
```
gofmt -l .
git diff --check
git diff --check <baseline>..HEAD
go build ./...
go vet ./...
go test ./... -count=1
go test -race ./... -count=1
go test ./... -count=20 -timeout <实测单轮乘20加余量>
scripts/check-version.sh
go build -trimpath -ldflags '<COMMIT与BuildDate>' -o <scratch产物> .
<scratch产物> --version
```
基线与候选同工具链、资源/网络条件；无测试被skip冒充覆盖。race需要CGO/C编译器时补测试环境而非关闭race。容器Dockerfile实际构建保存完整日志，VERSION=3.5.29、COMMIT=最终SHA，镜像内--version与OCI label回读；本地镜像不推GHCR。非Docker构建能取得VCS时验证revision/modified=false；Docker去掉.git时用来源树清单+ldflags+label一致性，不编造vcs字段。二次同输入构建比哈希，可复现性差异记录原因。

## 10. G5分层与性能

E1 UNIT：mock/httptest，E2 CONTROLLED_SOCKET：自建DNS+TLS上游+隔离双栈真实内核路由、运行真实产品；E3 REAL_INTERCEPTION：实际部署网络中的专用Resolver与FakeIP拦截服务，域名经真实FakeIP映射到实际上游。E2不自动升级E3。不得修改现有生产DNS/代理配置凑证据；只读发现现有可用验收入口，不读凭据配置。无E3则记BLOCKED_REAL_ENV，继续完成E2及其余所有门，不报RELEASE_READY=true。

G5具名场景：4/6/auto分别真实连接；完整DNS及Canary；Host/SNI与证书；普通公网；Resolver故障零系统回退；Canary故障；混合结果；literal API；Registry/Realm/Token实际请求头目的地（仅测试凭据）；Redirect逐跳；重启/代际；Probe/Pin/Discover隔离。DNS日志/抓包、内核路由、连接目标、上游本地地址（不能把server peer客户端地址误认成拨号目标）、SNI/Host/内容哈希/版本/退出码全部归档脱敏；至少3轮。

G6：同机ee9基线与候选关闭模式、专用Resolver公网、4/6/auto、故障拒绝、Token/Redirect、重启首请求；每场景5轮、每轮100尝试，失败/超时入分母。报告p50/p95/p99、成功/错误/拒绝率、DNS数、连接、CPU/RSS/goroutine。关闭模式新增错误0，延迟p95增长≤10%（噪声需重复与置信证据，不偷改阈值）。专用模式额外DNS/TLS开销单列预算，不能用不存在的基线比较；受控健康成功率100%、误授权0。任何资源持续增长/泄漏阻断；>15%资源增长做根因与隔离重复，不把安全成本藏掉。

## 11. 归档、最终SHA、发布和回滚

docs/evidence/3.5.29-fakeip/{g0,g1,g2,g3,g4,g5-controlled,g5-real,g6,final}；仅一份动态状态，原始报告和原始失败不覆盖。SHA256SUMS排除自身；身份清单不自指自身最终hash。先commit生产/测试形成FINAL_CODE_SHA，再执行最终门禁，文档后续提交DOCUMENT_HEAD分列，最终代码树差异须为空；若代码/测试变，相关G3/G4/G5/G6重签，禁止用旧SHA绿灯。

清理临时进程用记录PID，不pkill宽泛名字；隔离容器/网络/副本按本轮精确ID删除，既有资源不碰。先归档再清理。回滚在隔离环境验证旧3.5.28二进制+旧配置重新启动，移除新gateway两键，不假设旧版忽略未知配置；无DB操作。不执行生产回滚/部署。

RELEASE_READY=true当且仅当G0–G8全部PASS、两设计+两代码独立审核关闭所有安全缺陷、全矩阵具名通过、双栈E3实证、性能与产物身份/归档/清理完成。无需远端推送才定义本地技术可发布；REMOTE_REVIEW_READY单独登记，未授权令牌读取时NOT_DONE，不编造远端handle。

交付报告固定列baseline/freeze/final/document SHA、任务书blob/sha256、G0–G8、E1/E2/E3、未关闭finding、原始日志、包路径/哈希、工作树、远端供审状态、RELEASE_READY及未执行main/tag/Release/GHCR/生产切换。真实阻断要列尝试过的替代方案与失败证据；不以一份清单替代可继续的实现。
