# Mirror Lens 3.5.29 FakeIP 无人值守任务书 R3

本文件为当前唯一入口。代码产品基线 ee9afa9964e02e76f716dbf246ea2d5b907ba60f；实施树 /opt/data/cache/scratch/ml-fakeip-next/implementation；修改前完整断点 checkpoint-before-switch-r3。旧 R1/R2 与既有审核保持历史原件，不继承其 PASS。R1/R2 中不冲突的 G0–G8 证据、独立复核、发布权限及清理要求继续适用；本文件明确列举的替代语义优先。RELEASE_READY=false，当前待独立设计审核。

## 1. 已确认需求与主控技术取值

用户要求真正支持 198.18.0.0/15、fc00::/18；设置中心→配置参数→安全增加开关；不需要 resolver/canary 或静态映射；添加节点直接写 FakeIP 应拒绝；用户已明确继续实施至可发布状态。这些是需求与执行授权，不代表技术门禁已过，不授权发布/推送/合并main/生产切换或敏感配置查询。

唯一配置 security.allow_fakeip，Config.Security.AllowFakeIP bool，默认 false，重启生效，无环境专用默认值。它允许普通域名通过现有系统 DNS 解析得到精确 FakeIP 地址后建立连接；覆盖普通 Gateway/Registry/Token/Probe HTTP与TLS/Discover 域名出站。地址放行不赋予任何业务目标或凭据权限，既有认证、Realm、Origin、allowlist、no-reauth与redirect策略不变。

所有节点/Endpoint/URL首跳/重定向 FakeIP literal 始终拒绝，含 IPv4-mapped IPv6。Pin 的实际IP身份钉住和严格回落路径不授FakeIP权限。CheckIP/CheckIPStrict和无来源数字地址的Dialer保持FakeIP永拒；新开关不能扩大 RFC1918、普通ULA、loopback、CGNAT、link-local、NAT64、文档与其他特殊段权限。分类唯一事实源 safehttp.ClassifyIP/IsFakeIP，先Unmap。

主控选择 B 稿的普通出站统一开关、逐候选判定和连接池保留，不采用 A 稿 Gateway-only、Token解析FakeIP永拒、全结果单个非法即全部拒绝及强制禁H2/keepalive。此为设计取值，不宣称用户指定了配置键或具体实现。

## 2. 明确废止的旧方案条款

R1/R2 所有 dedicated resolver/canary 成对配置、Canary健康授权、启动DNS检查、自建DNS协议、必须纯FakeIP结果、专用ResolverID、额外Endpoint授权票据、整代替换框架、专用模式禁连接复用以及Token/Probe/Discover域名FakeIP永拒条款均由本版替代。对应协议专用测试与未使用依赖核验后移除，不以保留旧测试为由保留旧产品限制。历史报告不可覆盖。

保留基线已有认证代次/cache隔离、独立TokenGuard/TokenRT，不为布尔开关新造一套身份。删除旧Runtime构造/接线/旧配置控制能力；旧两键不得推导true或继续授权。未知YAML字段按原有机制保留，不主动迁移用户生产配置；新配置不依赖旧键即可启动。

## 3. 精确数据流与接口契约

safehttp.Options增加AllowFakeIP bool，但CheckIP与CheckIPStrict永不按它放行；Clone复制配置且创建独立实例。提供Guard.DialContext(ctx,network,addr)，普通Client使用同一来源感知实现；StrictClient/StrictDialer仍不授FakeIP权限。

- literal：按原Guard规则检查，FakeIP立即拒绝，无目标socket。
- domain：单次LookupNetIP(ctx,"ip",host)，错误或空结果失败；不可使用err伴随的部分结果。候选Unmap、去重、按IPFamily选择；每个候选分类检查，精确FakeIP只有开关开启且本次域名查询来源成立才可拨，其他候选走原Guard。禁止候选绝不建立socket；可尝试同一结果内其他合法候选，不回退其他resolver、不重新解析兜底。
- 数字拨号闭包只接受本次已验证候选和原端口，不把域名重新交net.Dialer；来源证明不由外部header/context/存库FakeIP提供，不导出裸viaDomain免检接口。
- auto保持有界双族竞速，v4/v6不跨族；DNS+全部TCP尝试共用一个DialTimeout预算，取消保留errors.Is，失败者取消且迟到连接关闭，无goroutine泄漏；连接预算不绑定response body生命周期。TLS保持原有握手/证书验证与超时。
- Client最外层RoundTripper每次Check URL，覆盖首跳/直接RT/复用/redirect，不只依赖CheckRedirect。Proxy=nil，不借环境代理绕检查。保留CloseIdleConnections能力与底层Transport访问方式，适配installSNIDialer的类型断言，不能导致显式Endpoint SNI失效。
- HTTP Host/URL authority不改成IP；默认TLS使用原域名，显式Endpoint TLSServerName按既有契约覆盖SNI和验证名；Token不得继承数据面Endpoint SNI。
- Token独立Guard/池/RT使用相同安全bool，但仍受Realm等静态授权；缺独立TokenRT不得回数据面base。安全地址不等于凭据授权。
- Probe TLS改用来源感知TCP拨号，不能预解析数字地址后丢来源；保留其诊断证书读取与verifyChain契约。Discover启动注入配置，不用静态默认Guard漏接开关；准入过滤不解析DNS。Pin所有严格路径不接新权限。

重启是唯一生效点，保存后GET展示已保存值并明确Restart=true，不冒称live权限已切换。开启不保证网络具备FakeIP透明接管，本程序不改路由、不维护映射。

## 4. UI/API与所有权

沿用/api/config的values map[string]string协议。新增Section=出站安全，映射现有安全分类，label=允许FakeIP网段；提示说明默认关闭、只放域名解析结果、字面量永拒、需既有接管网络、重启生效。新字段严格接受true/false，垃圾值400且不改变配置；缺键保留。复用现有bool控件，无需另加tab。

文件独占：
1. Config/UI owner：internal/config/config.go、docs.go、fakeip_test.go及新增专项配置测试，internal/api/config.go及新专项测试、config.example.yaml。禁止main/gateway/safehttp。
2. Egress owner：internal/safehttp/中实现和专项测试；提供明确接口清单，不改其他包。
3. 主控后续串行集成：main.go、gateway装配/auth/sni、Probe/Discover接线，移除gateway旧fakeip runtime/dns/transport及其专用测试、核验go.mod/sum依赖；分类/store准入与原业务守卫保留。现有LocalEgress归因仅按实际需要保留，不将普通上游失败伪装本地错误。

每个Owner TDD逐行为RED→GREEN留原始日志，禁止commit/push/tag/生产操作。并行Owner使用隔离副本，不合并整树，仅合并其独占改动文件并核验哈希；正式集成门禁串行运行。

## 5. 验收门禁与完成定义

G0既有基线日志重新核实身份与可复用性，缺失项补证；Go1.27.3官方校验工具链在toolchain/go/bin/go。G1当前R3同字节两名未起草Reviewer独立审查，未通过先修订，不直接实现。G2按新语义实现，G3两名未实施Reviewer覆盖所有生产调用入口及测试实质，不只核计数。发现问题主控修复后重新独立复核，不改旧结论。

具名测试映射至少涵盖：
- 配置默认/加载/文档/示例/旧键不授权；API安全分组、true/false保存回读、非法值零改写、既有CSRF/auth、重启生效；真实浏览器控件操作，不以HTML字符串替代。
- 两精确段首尾/邻界/mapped、AllowPrivate和Loopback组合，其他特殊段零放宽。
- Store所有Add/Batch/Replace/Merge等入口literal拒绝和事务无副作用；域名正常保存不解析。
- DNS off拒/on可拨fake4/fake6/双族；公网混合可拨、非法候选零socket；错误/空结果；一次lookup和数字拨号；auto/v4/v6、共享预算、取消、迟到连接和长body。
- URL首跳/直接RT/所有redirect literal零socket；Gateway各产品路径、Token、Probe HTTP/TLS、Discover真实装配；Pin strict不放行。
- TLS/SNI/Host/Endpoint override/坏证书/Token不继承SNI；池与H2保留；认证/no-reauth/allowlist/缓存身份不回退；Token独立且零非法凭据外发。
- 生命周期并发/race与错误归因；在隔离副本反向变异literal/网段/漏接线守卫，必须断言失败而非编译失败。

G4正式干净代码SHA上逐条执行gofmt -l .（stdout与stderr空）、git diff --check、build、vet、全仓test与race、专项count=20、版本检查、容器构建与产物身份；命令/工具链/时间/HEAD/工作树/原始输出/退出码入仓库外日志。缺项不记PASS；诊断脏树绿不替代正式门。

G5 E1单测、E2受控DNS/真实socket双栈、E3现有真实FakeIP接管网络分列；隔离产品实例不动生产，实测开关4/6/auto/public/literal/TLS/redirect/Token/重启并读回版本。没有真实接管或IPv6证据如实BLOCKED_REAL_ENV，继续其他门，模拟不冒称真实。

G6同机同工具链基线与候选off/on对照，公网/fake4/fake6/auto与失败路径，保留R1不冲突的p95/误授权0/无泄漏标准；不保留Canary查询预算。G7归档最终代码SHA、任务书身份、原始日志/脚本/Reviewer/哈希清单及可交付包；G8只清理本轮临时资源并确认无残留/工作树干净。独立终审确认G0–G8均满足才RELEASE_READY=true。外部发布、push、tag、合并main、生产操作不在本授权内；不以此停止本地可完成工作。
