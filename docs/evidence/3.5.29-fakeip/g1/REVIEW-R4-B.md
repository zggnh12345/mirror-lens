# R4 独立复审 B：任务书可执行性与安全边界

## 结论：PASS（设计审核，不是实现验收）

R4 与指定固定 R3 合读后，上一轮 B-R3-01、B-R3-02 均已形成可执行闭环；显式 Endpoint SNI 的每请求独立 Transport 方案也能消除跨有效 TLS 身份连接复用。未发现需要阻止本轮设计通过的缺陷，不新增 resolver、canary、静态映射或其他产品限制。

此 PASS 只表示当前文本具备实施与验收依据；不宣称代码、双栈真实网络、性能或发布门已通过。RELEASE_READY 仍为 false。是否具备完整 G1 双 Reviewer 证据由主控汇总，本报告本身不授予冻结、提交、推送或生产操作权限。

## 1. 输入身份与范围

实际执行 SHA-256，退出码 0：

| 输入 | SHA-256 |
|---|---|
| control/TASKBOOK-R4.md | `411995333dc01be1f440732c81f027775a26484534a9b514c5afca193e9e72d5` |
| control/TASKBOOK-R3.md | `a5f608e80fa26f777ca6705b04dd474b5e0fc37d851980e4e87d14b9d5a37fae` |
| review-r3-b/REVIEW.md | `9c591a1b7593c06f6db77e661ca69ce2fe1cb059955ccaf30dbb391555c1daab` |

固定代码快照：`/opt/data/cache/scratch/ml-fakeip-next/checkpoint-before-switch-r3`。实读 Git HEAD 为 `ab5bdbfa0a910ca3615184dece1d12b6e6542db1`，不得冒称产品基线 `ee9afa9964e02e76f716dbf246ea2d5b907ba60f` 或完整候选身份。

另实算快照审阅指纹（不是 R4 正式候选摘要）：递归枚举快照中除顶层 `.git` 外的普通文件和符号链接，按 POSIX 相对路径排序，每项为 `[相对路径, 四位八进制权限, file或symlink, 内容SHA256]`；链接内容使用 `os.fsencode(os.readlink(path))`，不跟随链接。以 `json.dumps(rows, ensure_ascii=True, separators=(",", ":")) + "\n"` 的 UTF-8 字节计算 SHA-256。共 1779 项，摘要为 `6645407e13b40cf8f1bc8a9373abcd4304dd1924e0eba72d7792b04529ff5eee`。清单只在内存中生成，没有新增清单文件。

仅读取指定 R4、固定 R3、指定上一轮 B 报告及快照代码；未读其他审核线、R1/R2 或可变实施树。未运行构建测试、查询敏感配置或访问生产。工具技能仅用于审核方法，不作为项目规范输入。

## 2. 上轮问题关闭核验

| 项目 | 结论 | 文本依据与判断 |
|---|---|---|
| B-R3-01：隐式继承、门禁不自足 | PASS | R4 L3 明确撤销 R1/R2 规范性继承；L23–50 完整重述 G0–G8、测试映射、证据等级和完成条件。G6 给出样本、预热、分母、nearest-rank、off 新增错误 0、成功延迟 p95 增长不超过 10%、误授权 0、健康受控成功率 100%、资源增长处理规则，不再需要猜旧阈值。 |
| B-R3-02：禁止 commit 与干净 SHA 冲突 | PASS | R4 L15–19、L30、L46–48 用树外 manifest、完整导出树、逐项验证、测试前后不漂移取代 clean HEAD；BASE_HEAD、SOURCE_HEAD、候选摘要各司其职，未提交成果保留。日志和构建产物在树外，G7 解包复核，G8 不要求清掉合法实施改动。 |
| 显式 TLS 身份与池隔离 | PASS | R4 L7–11 指定身份路由位置和有效验证名，L9 以覆盖请求独立 Transport、禁复用和仅覆盖请求禁 H2 实现保守隔离；默认身份仍保留原池/H2，Token 独立。没有要求新建无界身份池。 |

R4 优先规则明确，R3 中旧的“正式干净代码 SHA”“专项 count=20”“工作树干净”等被 R4 的具体规定替代，不应再把它们解释成必须提交或只跑专项的平行要求。

## 3. 代码可行性与安全边界

### 3.1 显式 SNI：机制成立，不能只修类型断言

快照 `internal/gateway/sni.go:14–18` 直接断言裸 `*http.Transport`；`:24–43` 在连接建立时才从 context 选 TLSServerName 并手写 TLS 握手。这不能自行保证后续请求按 TLS 身份分池，也会在新增 Guard RT 包装后静默不安装。

`internal/gateway/gateway.go:282–291` 是 Gateway 与 Token 的实际装配点；`:303–326` 显示计量位于底层与认证重试之间。R4 明确要求在 Guard URL 检查后、既有认证/计量内部安装身份路由，因此可以保持业务层边界而替换错误的连接身份机制。

每个显式覆盖 RoundTrip 创建独立 Transport，即使 URL authority 相同，A/B 也没有共享连接池；请求使用不可变的有效验证名，不能在共享 Transport 上按请求临时写 TLS 配置。顺序与并发 A/B 真实握手、连接 ID、默认身份 H2/复用、Token 不继承覆盖名均已在 R4 L11 设验收要求。手写 TLS 的独立 10 秒或更小父 deadline 也已明确，不能再误认为底层 Transport 的握手超时会自动覆盖自定义握手。

错误返回、无 Body、Body 读完/关闭、取消时的连接收尾，应随每请求 Transport 的实现测试一并验证；这是兑现既有禁复用/无泄漏要求，不是新增设计阻断。不得因本轮方案而全局禁用 H2/keepalive。

### 3.2 地址许可不是身份或凭据许可

固定 R3 L9–11、L23–32 保持：唯一默认关闭 bool，仅许可本次域名系统 DNS 结果中的精确 `198.18.0.0/15`、`fc00::/18`；Unmap 后分类；节点、Endpoint、首跳 URL、直接 RT、重定向 FakeIP literal 永拒；Pin strict、CheckIP/CheckIPStrict、无域名来源的数字拨号不授该权限。

快照 `internal/safehttp/safehttp.go:138–159` 已在其他私网判断前拒绝 FakeIP，`:244–280` 显示现有拨号需要改成来源感知实现，`:304–325` 显示现有裸 Transport 与仅重定向 URL 检查需要补首跳 RT 门禁。R3 已明确这些为待实施目标，不是声称现状已正确。

单次 LookupNetIP、拒绝带错部分结果、候选筛选后仅拨数字 IP、原端口不变且不重解析，足以形成域名来源闭包；混合结果内合法候选可继续尝试，不意味着非法候选可建 socket。无需 resolver/canary/静态映射，不放宽普通 ULA、其他特殊地址或原凭据授权。

Token 独立 Guard/RT/池，Realm、Origin、allowlist、no-reauth 与缓存身份不变；Probe 保持诊断与业务验证区分，Discover 启动接线，配置保存与 live 权限分开、仅重启生效。R4 没有冲销这些 R3 安全要求。

### 3.3 封存与版本门可以执行

R4 所列 Git 枚举包含 tracked 与非忽略 untracked 文件，要求源码/测试/配置/脚本/文档不被排除，manifest 在树外；独立导出、逐项核对与门禁前后复算能够把无 commit 的代码状态固定下来。实现封存脚本时应对缺失 tracked 文件明确报错或如实记录删除，不把 ls-files 中不存在的路径当正常文件复制；这是脚本错误处理，不需要扩大提交权限。

快照 `scripts/check-version.sh:15–20` 不接受裸 `3.5.29` 参数，而 `:42–50` 支持 `--ref-type tag --tag v3.5.29` 的版本一致性校验。R4 L36 已明确先读真实用法并记录完整 argv，因此应按真实参数运行，不应因示意首段的裸参数再次定为 blocker，也无需创建实际 Git tag。

`internal/version/version.go:13–28` 给出真实版本常量、Commit/BuildDate 注入点和 `-version` 信息出口；`Dockerfile:7–20` 已有对应构建参数与符号。候选必须把常量更新到 3.5.29，并把树摘要注入 Commit 字段且明确它不是 VCS commit，再读回产物验证。快照目前还是 3.5.28 属于待实施，不是设计缺陷。

## 4. 分门结论与未执行项

| 对象 | 设计结论 | 本次实现/运行证据状态 | 剩余责任 |
|---|---|---|---|
| 产品开关、来源闭包、literal 与凭据边界 | PASS | NOT_RUN：to-implement requirement | G2/G3 验证所有生产入口与断言 |
| SNI 身份路由、覆盖请求独立池 | PASS | NOT_RUN：to-implement requirement | 真实握手、并发/顺序身份、H2、错误清理测试 |
| G0 基线与工具链 | PASS：定义可执行 | NOT_RUN | 核验 ee9 对应字节、旧日志退出码与官方工具链 SHA |
| G1 独立设计审核 | 本报告 PASS | 第二份结论不在本审核范围 | 主控合并同字节双审证据 |
| G2/G3/G4 实施、代码双审、正式命令 | PASS：定义可执行 | NOT_RUN | 封存同一候选，真实运行并保留失败原件 |
| G5 E1/E2/E3 | PASS：证据等级明确 | NOT_RUN；E3 needs-real-environment | 无真实接管或 IPv6 时按任务书 BLOCKED_REAL_ENV，不伪造或改生产路由 |
| G6 性能与资源 | PASS：阈值自足 | NOT_RUN | 保留全部失败分母、两类延迟和隔离重复证据 |
| G7/G8 归档、回退、清理、终审 | PASS：身份闭环明确 | NOT_RUN | 同树打包解包校验、精确资源清理与双独立终审 |

未满足的设计修订条件：无。需要修改的产品取值：无。有依据继续汇总 G1/申请设计冻结，但不能据此宣称整个 G1 或 G0–G8 已完成。

## 5. 副作用与问题记录

本轮唯一新增交付文件为 `/opt/data/cache/scratch/ml-fakeip-next/review-r4-b/REVIEW.md`。没有改动任务书、快照、其他审核或技能文件，没有 commit/push/tag、清理实施成果或生产访问。

一次只读目录探查 Python 命令因多余括号报 SyntaxError；该调用中的 R4 哈希已输出，后续使用目录读取及独立哈希命令完成取证。此错误没有写入项目文件，不影响上述结论。未把任何未执行验收项记成 PASS。
