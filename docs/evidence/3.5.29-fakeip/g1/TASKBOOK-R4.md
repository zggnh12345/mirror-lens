# Mirror Lens 3.5.29 FakeIP 任务书 R4 修订入口

R4由本文件与固定R3正文共同组成；必须同时读取。R3路径 /opt/data/cache/scratch/ml-fakeip-next/control/TASKBOOK-R3.md，SHA256 a5f608e80fa26f777ca6705b04dd474b5e0fc37d851980e4e87d14b9d5a37fae。冲突以R4为准。R3中的产品语义、配置、来源证明、literal永拒和文件所有权保持；撤销对R1/R2的所有规范性隐式继承。R1/R2仅历史材料。下面完整定义门禁与身份，无需从旧文档猜取值。R3审核原件不改，本轮未宣称设计或实现PASS。

## 1. 修复 A-01：有效TLS身份与连接复用

普通同身份HTTP keepalive/H2保留。Gateway带Endpoint显式TLS验证名时，不能共享单一按URL authority分池的Transport：安装Gateway身份路由RT，在guard URL检查之后、认证/计量原包装位置以内，按规范化URL origin（scheme+lowercase DNS host+effective port）和有效TLS验证名（显式TLSServerName，否则URL DNS host）分开池。不同有效验证名绝不共享连接；有效名变化后新请求路由新键，旧在途允许完成但不能给新身份复用。Token不安装Endpoint SNI路由，保持独立Guard/RT/池。

实现优先简单有界方案：普通默认TLS身份继续现有Transport池；显式SNI覆盖采用每请求独立Transport并禁止该覆盖请求连接复用，Body.Close/读取结束后CloseIdleConnections，关闭H2仅限显式覆盖请求。这样不引入无限键池或淘汰线程、不改变普通域名/H2性能。R3关于保留池/H2要求明确只约束普通默认TLS身份，不要求跨请求复用显式覆盖TLS身份。独立Reviewer可据此审核，不再要求跨覆盖身份共享池。

测试同一authority顺序与并发A/B显式SNI真实握手与连接ID，B不得走A连接；默认相同身份可复用并保持H2；Token无Endpoint覆盖。手写TLS必须有独立10秒握手超时或更小父deadline，不关闭业务证书验证。

## 2. 修复身份矛盾：不提交的封存候选

本轮禁止commit指所有执行者包括主控，不为了Git clean扩大权限。正式身份为CANDIDATE_TREE_SHA256，不是旧HEAD或虚构提交。BASE_HEAD记录产品基线ee9afa9964e02e76f716dbf246ea2d5b907ba60f；SOURCE_HEAD单列实施树Git HEAD。保留未提交实施成果，不reset/clean。

主控实现候选封存脚本：枚举git ls-files -co --exclude-standard -z，排除.git及已声明构建产物，不排除源码/测试/配置/脚本/文档；路径排序，记录相对路径、mode和原始字节SHA256；符号链接记录link目标而非跟随。manifest本身在树外。以manifest原始字节SHA256为树摘要；记录git status --porcelain、tracked diff --binary与untracked清单/各文件哈希。复制完整受检文件集合到独立候选导出树，禁止复制.git，逐项核对manifest。测试缓存/日志/二进制在导出树外，G4前后复算manifest必须相同。变更任一源码/测试使旧正式证据失效，修订后重新封存/复核/重跑。

容器构建上下文来自同一导出树，独立审核也读同一封存树。构建时版本commit字段标注tree摘要，不冒称VCS提交；二进制运行版本回读3.5.29并与构建日志/哈希绑定。G7代码归档从该树产出，解包后逐项验证manifest；最终交付包包含代码归档及门禁证据，最终包SHA在包外给出。G8所谓干净是相对封存候选无变化、无本轮临时运行残留；实施Git工作树允许且必须如实显示预期未提交改动。不得以空git status充当候选身份。

## 3. 自足门禁

G0：核实产品基线、SOURCE_HEAD和断点实际差异；旧基线目录 control/g0 的 environment/format/diff/build/vet/test/race.log及SHA256SUMS，逐文件哈希核验、每命令EXIT_CODE核实，确认对应ee9产品字节且无源码漂移才复用；否则在独立ee9副本补跑。来源图枚举全部Guard构造、Dialer、DNS→数字IP、裸RT与Token默认client调用，逐个注明普通开关或Pin strict，不允许未归属出口。Go工具链1.27.3记录官方SHA校验。

G1：两个起草稿→主控合并→两个未起草Reviewer对相同R4+固定R3独立审核，缺陷修复重审，设计PASS不等于代码PASS。G2：TDD按R3所有权实施；新测试清单manifest以稳定ID关联实际包/TestName/生产入口/Owner/命令/日志路径，未写REQUIRED不假冒存在；G3两名未实施Reviewer审同一封存摘要，追真实生产调用链和所有测试断言，P0/P1/安全P2均须修复后独立复核，无条件式自审关闭。

G4正式命令（均在封存候选导出树，输出在树外）：
1. go version；go env GOMOD GOPATH GOCACHE GOTOOLCHAIN CGO_ENABLED；工具链与环境白名单记录。
2. gofmt -l .：exit0且stdout/stderr空。
3. 实施树 git diff --check HEAD + git diff --cached --check；untracked文本逐文件空白检查；封存树与实施源manifest一致，所有命令结束再次一致。
4. go build ./...
5. go vet ./...
6. go test ./... -count=1 -timeout 40m
7. go test -race ./... -count=1 -timeout 60m
8. go test ./... -count=20 -timeout 120m（先量单轮，若120m不足在首次执行前按20倍+余量增设并留证，不用超时伪作断言失败；禁止偷换为仅专项）。
9. bash scripts/check-version.sh 3.5.29（实际先读脚本用法，若要求参数或环境按真实契约记录完整argv）。
10. go build -trimpath -ldflags按项目真实version符号绑定树摘要与实际BuildDate -o树外产物 .；真实--version或项目实际版本出口回读。
11. Dockerfile实际构建隔离镜像，仅新本地标签不push，构建上下文绑定同树，起隔离实例读回版本/healthz，检查镜像ID与二进制哈希。

命令逐个保存argv/cwd/起止实际时间/工具链/环境白名单/候选摘要/原始stdout与stderr/真实退出码。诊断运行另标PRE_GATE，超时/失败原日志不覆盖，串行复跑新路径。与基线命令/结果逐项对照。E1具名测试逐个检查确实RUN，no tests to run不算PASS。

G5：E2受控DNS与真实socket验证开/关、4/6/auto、公网混合、非法候选零socket、literal各入口、Host/SNI/坏证书、redirect/Token测试凭据目标、取消与共享预算、保存后待重启；浏览器实际操作安全分组开关并API与磁盘回读。E3现有真实透明FakeIP网络隔离产品实例，系统DNS答案、内核路由、实际拨号目标、TLS/Host、上游响应内容哈希、产品版本及退出码，每场景至少3轮，IPv4/IPv6分别取证；不开生产配置、不读敏感配置、不改路由凑条件。E2不能升E3。E3缺失→G5 BLOCKED_REAL_ENV→最终RELEASE_READY=false，其他门继续。

G6：同机同工具链基线ee9与候选off，候选on公网/fake4/fake6/auto/错误拒绝/Token/Redirect/重启首请求。各场景5轮，每轮100尝试，预热各轮10次另计不入统计，所有正式失败/超时入分母；p50/p95/p99按nearest-rank，对成功延迟和含失败终止延迟分别报告，失败率/拒绝率单列，不能丢失败美化。off对照新增错误0、成功延迟p95增长≤10%，噪声须隔离重复并保留两份；on不存在同路径基线时报告绝对耗时/增量来源不造比值，受控健康成功率100%、误授权0。记录DNS调用数/连接/CPU/RSS/goroutine；连续5轮后资源持续增长/泄漏阻断，>15%资源增长必须根因和隔离重复，未解释不PASS。不要求Canary预算。

G7：归档docs/evidence/3.5.29-fakeip/{g0,g1,g2,g3,g4,g5-controlled,g5-real,g6,final}逻辑结构；可置最终交付包而非Git提交。唯一动态状态；原始失败/审核报告不可覆盖；文件清单包含脚本原始字节、日志、测试ID映射、所有输入哈希。SHA256SUMS排除自身，解包独立校验全过。候选摘要、baseline、任务书R3/R4哈希、二进制/镜像身份、报告身份分别列明，无自指哈希。

G8：先归档后删除精确本轮临时进程PID、容器ID、网络ID、测试数据与副本，不碰既有资源；保留工作实施成果和交付包。隔离验证关闭新开关重启回退、旧3.5.28+原样旧配置可启动（不修改生产），无Schema迁移。源manifest前后零漂移。两名独立终审确认G0–G8全满足才RELEASE_READY=true，否则准确列阻断；不将推送权限当本地技术门，也不自行执行远端/生产操作。

测试清单稳定ID：SW-CFG/SW-API/SW-UI归Config/UI；SW-IP/SW-LITERAL/SW-DNS/SW-DIAL/SW-LIFE归Egress；SW-STORE/SW-GW/SW-AUTH/SW-PROBE/SW-DISCOVER/SW-PIN/SW-TLS-POOL归主控集成。每ID覆盖R3行为清单，在实施交付新增test-manifest.tsv绑定包与真实TestName，日志g2/<ID>/red.log与green.log或既有正确行为验证说明，正式G4另存，不硬造已有行为RED。
