# G1 独立审核 R-B（只审不改稿，与 R-A 独立）

- 审核对象：`draft-A.md`（SHA-256 `c8bc1e1a836d8ef9497e41e1e942217d4107c48e8fea0aa21db27072aea66bd5`）、`draft-B.md`（SHA-256 `a6f4cd45bbb9398c99216fbb413f0b95a1cca1d88032a547ff73f1777474c2f0`），均以 `write_file` 落盘前实测 `sha256sum` 核对一致。
- 共同输入：需求原文 `docs/3.5.37-parallel-handover-remediation-plan.md`（283 行，SHA-256 `9ca9f5fdf37e859b6ffb30e79c5b97fbc18f569feef62f6377ff2fe8a665f70f`，实测一致）；仓库 `/opt/data/cache/scratch/ml-3.5.36/repo` 基线 `7fe8d62beb98496f0a3fee77350da617a151286d`（`git rev-parse HEAD` 实测，工作树干净）；G0 四报告 `g0-evidence/{A,B,C,D}-*.md` 逐份精读。本审核未参考 R-A，未改仓库、未改草案。
- 判定轴：门槛可机械判定 / T01–T24 与需求语义对应 / G4 与基线工具链一致 / DiskUsage·预算·状态机·三游标·终止态·短写四路径无遗漏 / 授权边界不越界 / 行号结论回源。

---

## 1. 结论

**CHANGES_REQUIRED**

两份草案在主干语义上高度覆盖需求（六态机、写入准入、三游标、缓冲区所有权、终止态、短写四路径、DiskUsage 前置、双重额度、T01–T24 编号齐备），行号回源抽查全部命中，授权边界主干守住。但存在 **3 项 P0** 使冻结稿现在不可机械执行（预算公式单位缺失、具名测试存在性命令与草案自身格式不匹配而恒真、G4 定向重复跑范围漏掉本次改动的 `internal/cache` 包且超时与基线不一致），以及多项 P1 缺口（Drain 超时无数值、HTTP/2·Hijack·尾部扣留遗漏、G6 等价性操作化缺失、`acceptedFrontier` 别名与计划禁令相抵、G7 生产 DB 副本授权超出计划文本）。须修订后复审，不得直接合并冻结。

计数：**P0=3，P1=6，P2=5**（同一问题同时命中两份草案时计 1 项并列两处证据）。

---

## 2. P0（阻断冻结）

### P0-1 预算公式量纲错误：`cache.max_gb`（GB 数值）与 `cacheUsed`（字节）直接相减，两稿均未给 `<<30` 换算，公式不可机械计算

- 证据：`draft-A.md:135`、`draft-B.md:189` 逐字为 `quotaHeadroom = (cache.max_gb == 0 ? ∞ : max(0, cache.max_gb − cacheUsed))`；`draft-A.md:136`/`draft-B.md:190` 的 `diskHeadroom = max(0, FSFree() − min_free_gb)` 同样把字节减 GB 数值。两稿 §4/§3.9 标题均自称「数值冻结」(`draft-A.md:130`、`draft-B.md:184`)。
- 基线事实：换算在 `main.go:433` `CacheMaxBytes: cfg.Cache.MaxGB << 30`、`main.go:434` `CacheMinFreeBytes: cfg.Cache.MinFreeGB << 30`（实测）；`cacheUsed` 基线为修复版 `DiskUsage()` 的字节数（`gc.go:17`，G0-D §1.1）。按现行写法，`max_gb=100`、`cacheUsed`130GB≈1.4e11` 时 `quotaHeadroom` 恒为 `max(0, 100−1.4e11)=0`，与配额语义无关，T23 无法按此公式断言。
- 需求原文 `docs/...:136` 同样省略换算，草案的职责是把它落成可计算冻结式而非照抄——两稿均未补 `cache.max_gb<<30`、`min_free_gb<<30` 或声明入参已是字节。**修订要求**：公式中两处统一写字节口径并注明换算锚点 `main.go:433-434`，否则 G4/实现期必然各自发明口径。

### P0-2 G4 具名测试存在性命令与草案表格格式不匹配，`comm -23` 恒为空 → 假 PASS

- 证据：`draft-A.md:209` 与 `draft-B.md:261` 的提取命令为 `grep -oE '^- \`Test[A-Za-z0-9_]+\`' docs/3.5.37-unattended-delivery-taskbook.md | sed …`，要求行首 `- \`Test…\``。但两稿 T01–T24 清单实际是表格行 `| T01 | \`Test…\` | …`（`draft-A.md:238-261`、`draft-B.md:282-305`），无一命中该模式，`named-expected.txt` 必为空，`comm -23` 必为空输出——门禁恒真，删光测试也 PASS。且被 grep 的路径 `docs/3.5.37-unattended-delivery-taskbook.md` 在仓库中不存在（实测 `docs/` 下只有需求计划与 3.5.28 任务书），冻结稿路径未在两稿中定义绑定。
- 基线对照：该命令移植自 `docs/evidence/3.5.36/scripts/final_gates_r07.sh`（对 R0.7 任务书属「行首 `- \`Test`」清单格式才成立）与 `scripts/g4_named_tests.sh:2` 的同源口径；移植时未对齐本版表格格式。
- **修订要求**：冻结稿改为从自身表格提取（如针对 `T01`–`T24` 行的第二列测试名），并先写死冻结稿仓库路径；同时命令须断言 `wc -l` 等于冻结计数且非 0（两稿虽提了 `wc -l` 计数，但空集计数与「漏测」不可区分——须同时断言与 24 不等时 FAIL）。

### P0-3 G4 定向 `-count=20` 范围与超时偏离基线工具链，且漏掉本次必改的 `internal/cache`

- 证据：`draft-A.md:208` 为 `go test -count=20 -timeout 60m ./internal/gateway`（仅 gateway 单包、60m）；`draft-B.md:260` 为 `go test -count=20 -timeout 60m ./internal/gateway/...`（60m）。基线实测口径 `docs/evidence/3.5.36/scripts/final_gates_r07.sh:59`（及同型 `final_gates_r08.sh:59`）为：
  `go test -count=20 -timeout 120m ./internal/gateway/... ./internal/scheduler/... ./internal/cache/... ./internal/store/... ./internal/adapter/... ./internal/safehttp/...`
- 本次 DiskUsage 修复落在 `internal/cache/gc.go`（两稿一致，`draft-A.md:178`、`draft-B.md:223`），其完整性回归恰恰需要 cache 包重复跑；两稿定向门都不含 cache，等于最高风险改动最少重复验证。60m 对 20 轮全量 gateway 的充足性两稿均只写「先测单轮」（`draft-A.md:208`、`draft-B.md:260`），未冻结单轮实测值与 60m 的算术绑定，执行者无法在事前机械判定该超时是否够用（默认 10m 超时误报的教训正是基线用 120m 的原因）。
- **修订要求**：定向门范围至少对齐基线六包或显式论证裁剪每个包的理由；超时与单轮实测绑定为机械不等式（如 `timeout ≥ 20×单轮+余量` 并回填实测单轮秒数），不得只写方向性说明。

---

## 3. P1（冻结前须关闭或显式登记为带闭合条件的 OPEN）

### P1-1 Drain 超时无数值：T07/T20/`QUARANTINED` 进入条件不可机械判定

- 证据：`draft-A.md:257,280`、`draft-B.md:126,301` 只写「Drain 超时进 `QUARANTINED`」，无时长、无时钟起点（FREEZE 时刻？最后一次 `activeWrites` 变化？）、无测试侧如何注入「超时」而不靠 sleep。需求原文 `docs/...:111` 同样只有定性表述，草案未冻结化。
- 影响：T20 断言「Worker 退出后才清理（时序用阻塞点证明）」无法区分「等满超时」与「无限等待」；实现者可选任意时长（1s 或 1h）均「合规」。须冻结数值或冻结注入点（如测试可控时钟/可注入阈值）并写明与 90s 看门狗（`parallel.go:211-235`，G0-B §3.3）及探测预算的关系。

### P1-2 HTTP/2·无 Hijack 路径与尾部扣留（`tailHold`）整段遗漏

- 证据：需求 `docs/...:158`「HTTP/2、无 Hijack 路径的行为不变」、`:215` 必需测试含「HTTP/2 客户端」；G0-B P1-1（`g0-evidence/B-parallel-engine.md:432`）指出 `tailHold=min(total/8,1MiB)`（基线实测 `parallel.go:241-245,575-586`）使校验前大部字节已交付、失败只能短响应。两稿全文 `HTTP/2` 出现次数为 0（实测）；`draft-A` 对 `tailHold` 零提及；`draft-B.md:531` 仅在自检 P2 一行勾选「保留语义」，正文无契约、无 T 编号、无 G5 用例。
- 影响：P2-A 把第 0 段直写改经交付循环时最易回归的恰是这两项（无 Hijack 时 `abortBlobResponse` 的断连方式不同；`flushUntil` 扣留与前沿交付的交互决定 T18 断言边界）。须各补一条约束+具名覆盖（可不新编 T 编号，挂 T18 或段存储故障组并写明入口），否则「行为不变」不可验。

### P1-3 G6「开关关等价性」未操作化：只剩 benchmark，丢了需求列明的调度/错误/Range/恢复对照

- 证据：需求 `docs/...:260-262` 要求与 `fb25614` 对比「Worker 数、任务分配、错误分类、资源回收、缓存命中与发布语义、Range 响应、失败/断连语义、恢复进度一致；不得只对比下载 SHA」。`draft-A.md:291-315` 与 `draft-B.md:317-348` 的 G6 全文为 A/A + benchmark 统计 + TTFB，无一处把上述八项落成对照用例或采集字段（仅 `draft-A.md:188` 一句「行为等价（G6）」、`draft-B.md:348` 一句单源零退化）。已拍板的 A/A 噪声门本身没问题（两稿数值一致：7 轮/Mann–Whitney+Holm α=0.05/P50≤5%·B/op≤1%·allocs 相同，`draft-A.md:302,310`、`draft-B.md:329-332`），但它量的是 benchmark 耗时/分配，不量调度与错误分类等价性。
- **修订要求**：在 G6（或 G5 尾部）列出八项对照的逐项采集口径与 PASS 谓词，或显式声明由哪个既有具名测试集承担并给出清单；不得默认 benchmark 绿即等价。

### P1-4 `acceptedFrontier` 别名与需求「禁止单一 accepted 横贯」相抵，两稿定义还不一致

- 证据：需求 `docs/...:45,51` 明令禁止混为一个 `accepted`、按后端分别陈述不变量；同时 T01 行 `docs/...:223` 残留旧写法 `delivered ≤ accepted`。`draft-A.md:269` 把 `acceptedFrontier` 定为 `dataFrontier` 别名并列回收/普通两种取值；`draft-B.md:88` 定为「权威已接受进度」且 T01 断言用它（`draft-B.md:282`），`draft-B.md:159` 又定义其推进点为 `deliveryCursor` 提交后——而普通路径顺序下 `dataFrontier` 可落后于 `deliveredFrontier`（需求 `:53`、G0-C §2），此时称其为「权威前沿」会与 G5 分后端不变量（`draft-B.md:90-96`）自相矛盾。两稿对同一概念给出不同语义，冻结后实现必然分叉。
- **修订要求**：冻结稿二选一：删除 `acceptedFrontier` 标识符（T01 改回 `dataFrontier==hashFrontier>deliveredFrontier` 的 Recovery 断言，两稿 T01 正文其实已写对）、或给出与三后端不变量逐项相容的唯一定义并声明 T01 仅 Recovery 适用。

### P1-5 G7 越界授权：生产 DB/配置只读副本被写成内部常规步，超出需求文本且未标单独口令

- 证据：需求 G7 仅言「隔离 staging」与原配置验收（`docs/...:263-267`），未授权复制生产 DB。`draft-A.md:324`、`draft-B.md:357-358` 要求只读复制 `mirror-lens.db/-wal/-shm` 到 scratch 并 `VACUUM INTO`/`.backup`、读生产配置/密钥副本；两稿的外部授权清单（`draft-A.md:425-437`、`draft-B.md:398-409`）只禁「连接/写入/清理生产 DB」，未把「读取生产 DB 副本做 staging」列为需单独口令项，等于在任务书内自授权了生产数据外带。
- 影响：副本含真实凭据/源配置面，与「真实隔离」拍板不冲突的前提是守「只读、不回写、脱敏、销毁」，但该前提须由任务所有者单独批准而非起草线自填。**修订要求**：把副本读取列入外部授权边界（需单独口令，口令范围含源/副本哈希与销毁记录），或改用全新空 DB + 脱敏源清单完成 G7 并登记取舍。

### P1-6 G5 机制 PASS 谓词中资源阈值口径不齐（B 缺数值、A 数值无来源且与 G7 口径重复计算风险）

- 证据：`draft-B.md:313` 机制 PASS 条件含「资源阈值达标」，但 G5 正文（`:309-312`）未给 goroutine/FD/RSS 数值，数值只在 G7 出现（`draft-B.md:372`：FD±2、RSS≤64MiB、全新实例 `VmHWM`），G5 执行者无法机械判定。`draft-A.md:229` 给了完整数值（goroutine 2s 回基线±4、FD±2、RSS≤64MiB、独立子进程 `VmHWM`），口径合格，但两稿 G7/D-7 条款（`draft-A.md:338`、`draft-B.md:372`）与之重复且互不引用，冻结稿合并时极易留两套阈值。
- **修订要求**：冻结稿统一为一套表（G5 进程内 goroutine / G7 全新实例 FD·RSS 分列），每项注明采样方法与基线比较对象，删除重复表述。

---

## 4. P2（登记即可，不阻断语义，但合并冻结稿时须顺手消除）

- **P2-1 T02 双层计数**：需求 T02（`docs/...:224`）本就是「分两种」指向 T12/T13；两稿都保留 T02 具名测试再拆 T12/T13（`draft-A.md:239`、`draft-B.md:283`），具名测试总数比 24 多 1，冻结计数须写明 T02 是父用例还是独立用例，否则 P0-2 的计数断言永远对不齐。需求语义本身 1–1 对应（见 §5），此为计数卫生问题。
- **P2-2 DiskUsage 修复归属重复（仅 A）**：`draft-A.md:164` 把修复放 P1 子门，`draft-A.md:178` 又把 `internal/cache/gc.go` 列入 P2-B 文件所有权「仅 §4.1 修复」，同一改动双归属；B 归属干净（`draft-B.md:223` P1）。合并时取 B 口径并删 A 的重复行。
- **P2-3 透传 hasher 表述自相矛盾（仅 A）**：`draft-A.md:270` 写「透传只有 `delivered`/`hash` 且无约束」照抄需求 `:54/:177`，与 G0-C §7.4 反证（实测 `stream.go:1580` 透传提前 return、`hasher.Write` 仅 `part!=nil` 时执行；`draft-A.md:474` 自己已登记该偏差）冲突；正文应加「基线不执行 hasher.Sum，保留须单列行为变更」的限定（B 已写对，`draft-B.md:96,178`）。
- **P2-4 G4 静态二进制 ldflags 与环境注记**：`draft-A.md:211` 只注入 `Commit` 未注入 `BuildDate`，`--version` 回读将显示 `built=unknown`（基线实测 `internal/version/version.go:22-24` 默认值），其回读判据比基线脚本弱一档（B 的 `draft-B.md:265` 双注入与 `final_gates_r07.sh` 一致，取 B）；`draft-B.md:258-259` 两条测试命令仅标题注 `TMPDIR=/tmp` 而正文依赖 §6 总注的 export（`:251`），单条复制执行时环境不机械才算完备，合并时逐条补齐 `TMPDIR/GOTOOLCHAIN/GOFLAGS`。
- **P2-5 文字/细节**：`draft-A.md:186`「G7 stagin」拼写；`draft-A.md:336` 对已实际存在的 `TestMainWiresSeamlessSwitch`/`TestSeamlessSwitchConfigLoad`（实测 `main_wiring_r4_test.go:124`、`internal/config/config_test.go:59`）写成条件句「若本版无该开关提交则…」，应直接引为既有用例；两稿 Draft 状态行均自称独立起草，合并冻结时须删去草案自述行并回填任务书 commit/blob（三 SHA 定义两稿一致，`draft-A.md:18-23`、`draft-B.md:15-19`，其中 `draft-A.md:48` 的任务书 commit/blob 标 `PENDING_FREEZE` 处理正确）。

---

## 5. T01–T24 与需求语义一一对应核查（总评：编号无遗漏、无虚增编号）

逐条对照需求表 `docs/...:223-246` 与两稿清单（`draft-A.md:238-261`、`draft-B.md:282-305`）：编号 24/24 到齐，场景与「必须证明」列无实质改写、无新增 T25+ 虚增条目。逐项语义要点：T01 两稿均改写为 Recovery 下 `data==hash>delivered`（较需求旧 `accepted` 写法更准，见 P1-4）；T02 均保留双分支禁笼统句；T09/T10 均要求可控阻塞点而非 sleep；T12 均补在 G0-C §6.4 标记无覆盖的 `b[rec.have-before:]` 偏移断言（`draft-A.md:249`、`draft-B.md:293`）；T19 均按四路径分别验结果；T22 两窗口+缓冲区单步转换、T23 双重额度+保守重叠+最终归零、T24 双注入点均与需求逐字对应。**唯一结构性问题**是 P2-1 的 T02/T12/T13 计数关系与 P0-2 的提取格式，其余无虚增、无偷换。

需求中无 T 编号但有验收义务的两处（HTTP/2、段存储故障组细项、tailHold）见 P1-2——故障组两稿在 G5 正文有列（`draft-A.md:285`、`draft-B.md:310`）但无具名测试名，存在性门禁覆盖不到，合并时应给故障组各子项具名或声明由哪个 T 集合承载。

## 6. G4 与基线工具链一致性（除 P0-3 外，其余命令合格）

合格项：gofmt 用同 GOROOT 二进制且判据为 stdout/stderr 空而非仅 RC（`draft-A.md:203`、`draft-B.md:255`，与基线 `final_gates_r07.sh:49` 的 `$(go env GOROOT)/bin/gofmt -l .` 一致）；`vet`/`build`/`test -count=1`/`-race` 的 RC 判据与日志头（HEAD/argv/cwd/起止/RC/环境白名单）齐备（`draft-A.md:199,204-207`、`draft-B.md:251-259`）；版本门 `check-version.sh --ref-type branch --tag main` 与实测脚本用法一致（实测 `scripts/check-version.sh` 头部用法）；范围 diff 对 Schema/`go.mod·go.sum` 要求为空（`draft-A.md:212`、`draft-B.md:266`）与「不改 Schema、不增依赖」拍板一致。须修项仅 P0-2（具名提取）、P0-3（定向范围/超时）、P2-4（ldflags BuildDate 与逐条环境注记）；旧版本号枚举两稿均正确限定「非测试 Go 代码」并要求测试命中逐个登记（`draft-A.md:210`、`draft-B.md:264`），不误伤历史 fixture。

## 7. DiskUsage / 预算 / 状态机 / 三游标 / 终止态 / 短写四路径覆盖总评

- **DiskUsage 前置**：两稿均列为 P1 独立前置且写明「修复前预算公式不成立」（`draft-A.md:124-128`、`draft-B.md:182`），缺陷行号（`gc.go:20-22,26-29` 静默跳过）与 G0-D §1.1 一致，4 个调用方适配面齐备。合格（归属重复见 P2-2）。
- **预算**：公式结构、双重额度、原子预留、块级转换、账本内互斥 vs 统计保守重叠、FSFree fail-closed、QUARANTINED 占用续记均在（`draft-A.md:140-148`、`draft-B.md:194-202`），与需求 `:135-141` 对齐；唯量纲问题 P0-1。
- **状态机**（六态交接 + 段 `Downloading→Complete→Eligible→Committed` 及失败旁路 + 缓冲区所有权）：两稿齐备（`draft-A.md:176-177,184,276`、`draft-B.md:102-109,136-146,169-170`），Freeze 后旧代不可进 Eligible、迟到通知不回退均写明。合格（Drain 超时值见 P1-1）。
- **三游标**：段内坐标、单一协调者、事件线性化、预取/直供/晋升过渡三段关系两稿齐备（`draft-A.md:272-274`、`draft-B.md:152-159`）。合格。
- **终止态**：FAILED/CLIENT_ABORTED 五步序、QUARANTINED 隔离、清理失败不进 RETIRED、不持锁等待均在（`draft-A.md:280`、`draft-B.md:120-128`）。合格（超时数值见 P1-1）。
- **短写四路径**：普通对账 / Recovery 会话 / 超长丢弃 / 断连屏障后收尾四分与现行代码锚点逐一对齐（`draft-A.md:278`、`draft-B.md:208-211`；`savePartial:1056`、`keepPartial:1789-1793`、`errOverrun:1139-1143` 均经本审核回源实测）。合格。

## 8. 授权边界总评（除 P1-5 外合格）

两稿外部清单逐项覆盖 push（任意分支含 force）/tag·Release/镜像发布/合并 main/生产部署与升级重启/生产 DB 与凭据/DNS/`.github/workflows`/对外 PR·Issue/依赖变更/扩大文件范围，并明示「需单独口令、不因无人值守自动获得」（`draft-A.md:423-437`、`draft-B.md:394-409`），终点均为本地候选、`seamless_switch` 默认 false，与已拍板一致。文件所有权白名单（P1–P4）两稿均有且互斥大体清晰（复核通过，细节重复见 P2-2）。唯一越界点是 P1-5 的生产 DB 只读副本自授权须上提为口令项。另 `draft-B.md:409`「本版唯一允许改的用户可见配置键为 `parallel.seamless_switch`」措辞易被读成允许改该键（含改默认），与同节 `:405` 禁改默认值相抵，合并时改为「不新增键；该键代码不变、默认 false」。

## 9. 行号回源抽查结果（全部命中，附本审核实测锚点）

本审核独立回读基线 `7fe8d62`，以下两稿引用行全部命中（含原文关键行核对）：
`stream.go:178,346,1056,1116,1139,1168,1176,1182-1185,1122,1313,1333,1580`；`parallel.go:56,67,74,398,471,490,1130` 及 `gateway.go:2636` `diskWriter`；`handover.go:338,378,389,550`；`blob_recovery.go:53,604,660,680,700`；`cache/gc.go:17,66`、`cache/recovery.go:978,1088`；`config.go:210,442`（默认 `ChunkMB: 4`，两稿对计划括注「8」的更正正确，`draft-A.md:45`、`draft-B.md:69`）；`diskguard.go:9,31`；`version.go:13`（`const Version = "3.5.36"`）；`main.go:433-434` 的 GB→字节换算（P0-1 依据）。
附带核实：`draft-A.md:29-37` 八个关键文件 blob SHA 与 `git rev-parse 7fe8d62:<path>` 逐个一致；G6 基线 `fb25614…` 与承接提交 `ec68d98…` 均为真实 commit（`git cat-file -t`）；行号漂移三项（saveProgress 602→604、SaveProgress 1085→1088、keepPartial 1788-1792→1789-1793）两稿登记无误（`draft-A.md:44,472`、`draft-B.md:70,484`）。行号维度无回源造假，问题只在 P0-2 的提取命令与 §5 表格格式错位、及 P2-3 的个别语义照抄。

## 10. 给合并冻结稿的修订清单（按优先级）

1. 修预算公式量纲（P0-1）：两处 GB→字节 `<<30`，锚点 `main.go:433-434`。
2. 修具名提取命令并绑定冻结稿路径（P0-2）：适配表格格式 + 计数非 0 且等于冻结数双断言。
3. 修 G4 定向门范围/超时（P0-3）：至少含 `internal/cache`，超时与单轮实测绑定，对齐基线 120m 口径或附裁剪论证。
4. 冻结 Drain 超时数值/注入点（P1-1）；补 HTTP/2·tailHold 约束与覆盖（P1-2）；G6 八项等价性操作化（P1-3）；删除或唯一定义 `acceptedFrontier`（P1-4）；生产 DB 副本上提口令（P1-5）；统一资源阈值表（P1-6）。
5. 顺手项 P2-1…P2-5（T02 计数定义、DiskUsage 归属去重、透传限定句、BuildDate 注入、拼写与既有测试直引）。

以上 P0 清零、P1 关闭或登记为带闭合条件 OPEN 并经复审确认后，方可进入 G1 冻结。

**VERDICT=CHANGES_REQUIRED**

（R-B 独立审核完，未改仓库，未改草案，未参考 R-A。）
