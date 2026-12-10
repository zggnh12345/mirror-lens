# Mirror Lens 3.5.29 Gateway FakeIP 无人值守任务书 R2

状态：DESIGN_REVIEW_PENDING，G0基线运行日志已生成待收口；G2未启动；RELEASE_READY=false。

## 0. 唯一入口和不可变正文

R2由本补正全文与下列不可变R1正文构成单一版本，遇任何冲突以本补正为准；R1原件保留，不改写审计历史。实施者和Reviewer必须同时读两部分，不以R1独立执行。
- 正文路径：/opt/data/cache/scratch/ml-fakeip-next/control/TASKBOOK-R1.md
- 正文SHA256：65f4ab311638668bb3190071866570ea0fdfc6b388e20876578db8542d019330。
- 代码唯一基线：ee9afa9964e02e76f716dbf246ea2d5b907ba60f。
- 两份独立起草、两份R1独立审核已落盘，不意味着任何阶段自动PASS。
- 保持R1所有范围、G0–G8门禁、权限边界、本地技术可发布/远端供审分列、E1/E2/E3分层、测试证据和清理要求，唯以下条款逐项取代。
- 不删不覆盖旧分支；3.5.29为工作版本号，从已上线3.5.28专用分支开发；不读生产凭据、不修改生产网络/配置/容器、不发布，不以询问超时替代批准。

## 1. 唯一分类符号（关闭 R1-01）

生产唯一符号：safehttp.ClassifyIP(netip.Addr) AddressClass、safehttp.IsFakeIP(netip.Addr) bool；内部先Unmap，Invalid直接拒绝，两个FakeIP CIDR常量仅在该模块定义。
- safehttp.New永久拒绝表删除重复FakeIP字面量，checkIP先用ClassifyIP拒FakeIP，不改变其他特殊用途拒绝表语义。
- store.CheckEndpointAdmission将其两个MustParsePrefix改为safehttp.IsFakeIP；所有AddSource/AddEndpoint/Batch/Replace/Merge/迁移仍共用原有准入，不重复列表，不改生命周期。
- G0枚举生产源全部两个CIDR字面量及Classify/IsFake调用，G3核查唯一事实源，新增测试证明所有准入调用保持拒绝。
- 精确/15与/18及mapped边界沿用R1，禁止把相邻非FakeIP误当公网可放行。

## 2. DNS查询、错误与协议（关闭 R1-02、R1-04）

取代R1仅凭net.Resolver.StrictErrors的实现选型：采用不可变DedicatedResolver显式DNS消息查询，使用golang.org/x/net/dns/dnsmessage编解码（一个小型Go依赖，不新增服务；版本选择兼容Go1.27并记录go.mod/go.sum变更）。原因是必须区分NODATA、NXDOMAIN及每族错误，不能依赖net.Resolver折叠的IsNotFound结果。

每次resolve发A与AAAA各一条查询，可并行但全部返回后决策，返回两份FamilyResult{Addresses,RCode,NoData,Error}。所有auto/v4/v6都查两族并先完整判定，仅最后选择拨号族。
- 仅NOERROR且对应族无地址、已完成合法CNAME链为NODATA；NODATA为空族，可以与另一健康族组合。
- NXDOMAIN、SERVFAIL、REFUSED、超时、任何一族失败、错误ID/QR/question/type/source、坏包/超长、CNAME循环或超限均resolver_error；绝不把健康A+坏AAAA当成A-only成功。
- UDP连接固定配置IP:port；校验响应ID/问题节、QR、类型和报文完整性。TC则同IP:port TCP长度帧重查；帧长有界，读取遵守context deadline。
- CNAME只使用同Resolver继续查询，最多8跳，循环拒绝；不去系统DNS、不沿用search suffix；查询使用绝对规范域名。记录CNAME/TC协议重查，不把它与HTTP拨号二次解析混淆。
- 同一hop恰好一次Canary完整resolve、一次目标完整resolve。attempt定义为该hop候选IP的TCP尝试，复用同一解析/Canary快照，不触发第二次DNS/Canary。HTTP重新发起的请求或redirect新hop重新评估。替换R1的“每attempt完整授权”措辞。
- Resolver错误用typed error保留原cause与context；Canary invalid仅关闭FakeIP，普通公网仍走专用Resolver。启动DNS服务不可用构造失败；Canary内容invalid允许degraded启动。

新增具名测试：FI-RES-009健康A+AAAA SERVFAIL，无授权无拨号；010 NODATA与NXDOMAIN区分；011错ID/question/QR/UDP截断TCP/CNAME环；FI-DIAL-007同hop两候选attempt共享解析，族查询计数与候选拨号数分开。

## 3. Canary七行逐项映射（关闭 R1-03、R1-07）

完整保留R0.29 §5.4表：
- FI-CAN-001：A空、AAAA空→canary_invalid，两族关闭。
- FI-CAN-002：A全部FakeIP4、AAAA空→4 healthy，6未授权。
- FI-CAN-003：A空、AAAA全部FakeIP6→6 healthy，4未授权。
- FI-CAN-004：A全部FakeIP4、AAAA全部FakeIP6→双族healthy。
- FI-CAN-005：A非空且含非FakeIP4/越界/错误族，AAAA任意→整个canary_invalid，两族关闭。
- FI-CAN-006：AAAA非空且含非FakeIP6/越界/错误族，A任意→整个canary_invalid，两族关闭。
- FI-CAN-007：A/AAAA非空但有混合或跨族→整个canary_invalid，两族关闭。
- FI-CAN-008另列健康转invalid和并发快照不串扰，不混入七行计数。
Canary必须同一个DedicatedResolver实例；每hop复验，不缓存旧健康授权。DNS错误与内容invalid分开。
本轮无已批准Loopback Resolver例外，R0.29 §5.3单独DEC分支本轮不启用；127.0.0.11/53等不得实现期自行放行。

## 4. TLS验证名（关闭 R1-05）

沿基线gateway.installSNIDialer，拆为两个明确情形：
- 无显式Endpoint TLSServerName：tls.Config.ServerName=原始URL DNS Host（无端口/方括号）；该值同时决定SNI与证书DNS验证名。
- 有显式Endpoint TLSServerName：ServerName=显式值，同时决定SNI和证书DNS验证名，与基线sni.go:34–38相同；不能又强制用原URL Host验证。
HTTP Host始终为请求原authority，与TLS验证名分开。FI-TLS-001和003分别用无覆盖/有覆盖的不同Endpoint证书fixture，两者均验证坏证书拒绝。不关闭TLS验证。

## 5. Runtime、Token与生产字段接线（关闭 RV2-01、RV2-02、RV2-03）

主控单写gateway.Options/main.go/gateway.go：
1. Options新增FakeIPRuntime *FakeIPRuntime，runtime拥有唯一generation、ResolverID/实例、Canary策略、Gateway/Token Guard与Transport代次、TokenCache实例。
2. main仅在配置成对且校验通过时构造NewFakeIPRuntime(ctx,config,guardOptions)，构造错误启动失败，成功注入Options；配置不存在保留基线装配。
3. Gateway.New中cli.Transport与独立tokenRT由同一runtime的NewGatewayTransport/NewTokenTransport派生；保留现有meter/auth包装顺序与redirect业务层。不能被后续guard.Client覆盖成死代码。
4. registryAuthTransport.tokenRT/token cache/guardGen/transportGen均来自同一runtime，不另从进程计数生成一套代次；请求Policy与DialAuthorization绑定该快照。重建新代新TokenCache实例，不复用指针；旧代cache key空间与新代隔离。
5. tokenEndpoint()在专用模式下缺tokenRT必须返回识别错误的RT，不回t.base；所有生产模式依旧独立TokenRT。若有legacy单测依赖nil退路，只可通过明确测试构造隔离，不能出现在main/Gateway.New。
6. config/main负责启动配置，Runtime Owner写新resolver/runtime/dial及其transport；Auth Owner写registryauth.go/registryprivate.go/redirect接线及测试，必要internal/v2auth变更归Auth Owner；gateway.go只由主控写，其他线提供接口清单，不并发改同文件。
7. G0与G3逐字段检查Gateway.New/main/registryAuthTransport/fetchToken四符号及实际RT入口。

Realm唯一网络安全执行点是runtime.NewTokenTransport返回的RoundTrip入口：URL strict literal检查→同DedicatedResolver完整A/AAAA→任何FakeIP或DNS错误拒绝→才允许实际base RoundTrip发送HTTP。每个Token redirect都同样过此入口。认证层仍先policy.Allows静态验证再交fetchToken；不在registryAuthTransport预解析Realm然后由RT二次解析，不在v2auth.PolicySnapshot.Allows引入网络I/O。
Auth Owner保证fetchToken只接独立TokenRT，Basic只在安全RT通过后产生实际网络字节。FI-TOK-002用真实DNS与有命中计数的Token上游证明FakeIP Realm的TCP/HTTP/Basic计数均0；FI-TOK-007新旧代相同逻辑key放不同token并断言旧cache零命中；FI-TOK-008缺tokenRT时base零访问。

专用模式所有Gateway/Registry/Token DisableKeepAlives=true并关闭H2，避免连接复用绕过新DNS/Canary。禁用模式保留基线池。runtime启动构造、配置重启生效；不新增SIGHUP/API/watch。内部代替换供生命周期测试，整代atomic swap，旧在途同代，不半拼新旧Resolver/Guard/Cache。

## 6. 源归因执行清单（关闭 R1-06）

新增gateway.LocalEgressError{Kind,Cause}，Kind=resolver_error/canary_invalid/authorization_error，Unwrap保持errors.Is原cause。不可把实际上游connect失败伪装成本地错误。
- unifiedwire.go classifyOutcome识别该类型为中性本地出站错误，不进入OutcomeFail；若需新增Outcome只加中性账本语义，不假装context取消。
- parallel.go reportSource及所有调用点、chunkLease/lease.finish、stream/raw/registry错误处理至scheduler.ReportOutcome的全部分支保留typed error；本地错误不得写源fails/冷却/惩罚，仍保留可观测失败日志。
- G0枚举ReportOutcome/reportSource/finish到Store.RecordOutcome的真实调用链并列符号；G3确认无包装丢失、bool化后误归因。
- errors.Is(context.Canceled/DeadlineExceeded)保持原context中性语义；Probe.classifyDialError不接Gateway错误类型、不无故更改基线。
- FI-LIFE-006对Resolver/Canary/授权错误分别断言scheduler失败计数、冷却、Store fails无增加及账本类别正确；实际源connect失败仍增加基线对应失败统计。

## 7. 命令判据和日志索引（关闭 RV2-04）

gofmt -l .必须exit0且文件列表stdout为空、stderr为空；wrapper元数据不算gofmt输出。不能仅exit0=PASS。每条G4命令分别记录PASS判据、实测输出、退出码、最终SHA，禁止skip冒充覆盖。
基线旧脚本run函数内return使退出码索引/哈希汇总两行不可达，原单命令日志仍保存EXIT_CODE和时间。修wrapper为子shell或局部变量收口后再索引；从已完成原始日志机械提取exit-code与哈希，不假造重跑。基线全部结果仍须检查，不因日志缺索引盲目重复长测试。

## 8. 门禁与问题闭环

R1-01..07与RV2-01..04的设计修复均落在以上条款；这只是主控修订，不是独立CLOSED/PASS。两原Reviewer读取同一R2字节+不可变R1+同一代码基线重新给PASS/CHANGES_REQUIRED/BLOCKED；未过前不进入G2。

G0未完成的调用链枚举、完整基线与清单继续推进；G1只要求设计问题闭合与基线产品问题映射到实施测试，不循环要求G1先修改生产代码。G2按R1及本补正实现完整功能，G3另两名未实施代码Reviewer，G4全量、G5双栈E3、G6性能、G7归档、G8清理全部满足才本地RELEASE_READY=true。缺E3时如实false并继续其他门，不能以模拟换真机，也不能因为缺真机就停止可执行代码工作。
