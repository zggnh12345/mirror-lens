# G1 独立复核 R0.2（只审不改稿）：review-A / review-B 全部 P0/P1 关闭复核

- 审核对象：`taskbook-R0.2.md` 定版（SHA-256 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`，630 行，2026-12-22 15:56:52 +0800，92098 字节；落盘期间增量写入，已等 SHA 连续 60s 不变后定版核验）。底稿 R0.1 SHA-256 `0809cd3525f4349ce8469afbf67dfaa481a7b5baa3f05712a7110d2b3acf17ba`（552 行），R0.2 与其 diff 138 行变更（含《R0.2 关闭表》:605-630）。
- 依据：`review-A.md`（P0=4、P1=5、P2=4）、`review-B.md`（P0=3、P1=6、P2=5）；仓库 `/opt/data/cache/scratch/ml-3.5.36/repo` 基线 `7fe8d62beb98496f0a3fee77350da617a151286d`（`git rev-parse HEAD` 实测一致，工作树干净，本审核未改仓库、未改 R0.2）；G0 证据 `g0-evidence/{test-default.txt,race.txt}`。
- 方法：逐条回 R0.2 原文核新判据是否可机械执行；关键命令对 R0.2 字节实跑（具名提取）；新增行号回源基线源码直读。

## 结论：PASS

review-A 与 review-B 全部 P0/P1 在 R0.2 真关：**P0 共 7 项编号（A 4 + B 3，含同题合并行）全 CLOSED，P1 共 11 项编号（A 5 + B 6）全 CLOSED**，无 OPEN 项。P2 顺手项亦逐条对齐（见 §3）。可进入 G1 冻结评审（冻结时按 R0.2 自身纪律回填任务书 commit/blob、以固定路径入仓，见 §4 注记）。

---

## 1. P0 逐项复核

### R-A-P0-1 + R-B-P2-2（DiskUsage 所有权三处互斥）— CLOSED
R0.2 `:254` P1-a 独占 `internal/cache/gc.go:17-33` 修复 + T24、独立提交；`:256` P1 允许写明 `gc.go`（仅 P1-a 修复）为唯一 cache 例外；`:268` P2-B 对 `gc.go` 只读。三处互斥消除，子门（`:257` T24 PASS + 4 调用方兼容）与所有权同向。此为 R0.1 已修、R0.2 关闭表 `:609` 确认项，本审核回源无残留矛盾句。

### R-A-P0-2 + R-B-P0-2（具名测试提取恒空匹配）— CLOSED
R0.2 `:295` G4-07 改为适配表格行第二列的提取式并双断言（计数 >0 且 ==24 任一不成立 FAIL、差集为空），冻结稿路径固定 `docs/3.5.37-unattended-delivery-taskbook.md`，要求 G2 前实跑冒烟。**命令实跑**：将 R0.2 字节以新式对自身表格执行 `grep -oE '^\| T[0-9]+ \| .Test[A-Za-z0-9_]+.' | sed -E 's/^.*(Test[A-Za-z0-9_]+).*/\1/' | sort -u`，命中 **24** 个互异测试名（T01–T24 各一，无重复）；旧式 `^- \`Test` 命中 0（已废弃）。§7.4 新增两用例行首非 `| Txx |` 格式，不污染计数（另验 `^\| T[0-9]+ \|` 仍为 24）。

### R-A-P0-3 + R-B-P0-3（定向 `-count=20` 超时不可行且漏 cache 包）— CLOSED
R0.2 `:294` G4-06：范围对齐基线六包 `./internal/gateway/... ./internal/scheduler/... ./internal/cache/... ./internal/store/... ./internal/adapter/... ./internal/safehttp/...`（含必改 `internal/cache`，与基线 `final_gates_r07.sh:59` 实测口径逐字一致）；超时冻结 `120m` 与实测绑定机械不等式 `7200s ≥ 20×ELAPSED_gateway + 600s`，回填 `test-default.txt:20` 单轮 240.222s 得 5404s ≤ 7200s（本审核直读该行一致），旧 60m 明确作废（3600s < 4804s）；单轮测时命令逐条带 `TMPDIR/GOTOOLCHAIN/GOFLAGS`，不等式不成立即 FAIL 不得私放宽。自检 P0-6 `:572` 已同步改 120m 口径，无残留 60m 冻结句（全文 60m 仅作废声明两处）。

### R-A-P0-4（P3 删谓词依赖 G7 结论的阶段循环）— CLOSED
R0.2 `:273` 明确删谓词子门只依赖已执行证据「T01–T22 + §8.4 开关关等价性预核」，不得依赖未执行的 G7 结论，G7 只作 G7/G8 输入不回写 P3。阶段序无环。

### R-B-P0-1（预算公式 GB 与字节直减）— CLOSED
R0.2 `:196-197` 两处改字节口径 `quotaBytes = cache.max_gb << 30`、`minFreeBytes = cache.min_free_gb << 30`（注锚 `main.go:433`、`main.go:434`，另注 `:607` 同式——本审核源码直读三处均实测命中：433 `CacheMaxBytes: cfg.Cache.MaxGB << 30`、434 `CacheMinFreeBytes: cfg.Cache.MinFreeGB << 30`、607 重复 `CacheMaxBytes` 同式）；`:203` 量纲纪律写明 `cacheUsed`/`FSFree()` 皆字节、禁直减并给反例算式，与修复版 `DiskUsage()`（`gc.go:17`，字节）口径闭合，T23 可据此断言。

## 2. P1 逐项复核

### R-A-P1-1（虚增 ordinary/special 双门）— CLOSED
R0.2 `:378` 删除该双门并声明无源不可执行，G6 仅 A/A 噪声门 + 正式对照 9 项 + 诊断 3 项三件套；裁决 M-8 `:537`、自检 P0-8 `:574` 同步。全文 `ordinary/special` 残留均为删除声明/历史记录，无一处再作正式门。

### R-A-P1-2 + R-B-P1-4（`acceptedFrontier` 双定义）— CLOSED
R0.2 `:122` 二选一冻结为删除该标识符：不再定义/使用、禁第二计数器，交接偏移统一取 `dataFrontier`，T01 仅 Recovery 路径断言 `deliveredFrontier ≤ dataFrontier == hashFrontier == recoveryFrontier`、普通路径明言无此序。全文 5 处残留均为删除声明/裁决史/自检勾选（M-13 `:542`、C-5 `:552`、P0-13 `:579` 已同步改写），无定义性或断言性使用，双概念并存消除。

### R-A-P1-3 + R-B-P1-2（HTTP/2·无 Hijack·tailHold 遗漏）— CLOSED
R0.2 新增 §3.11（`:223-227`）行为不变约束 + §7.4（`:357-365`）具名落点 `TestHTTP2NoHijackAbortAndOrdering`（真实 TCP h2 客户端、字节连续/SHA/无泄漏无死锁）与 `TestTailHoldDelaysLastBytesUntilVerify`（挂 T18，`flushUntil` 扣留断言）+ 既有 `parallel_tail_test.go:29` 回归，两项不占 T 编号、§7.1 机制谓词 `:310` 列为 G5 必查。新增行号回源（基线直读）：`stream.go:1231` 日志原文「HTTP/2 或不支持 Hijack」✓；`stream.go:1538` 为 ErrAbortHandler 注释锚行、函数本体 `abortconn.go:53` ✓；`parallel.go:241-245` `hold=tailHold(total); flushUntil=total−hold` ✓；`:577-586` `tailHold` 定义（total/8 封顶 1MiB）✓；`parallel_tail_test.go:29` `hold := tailHold(...)` ✓。

### R-A-P1-4（B 的账本骨架入 P1 与 P2-B 重复所有权）— CLOSED
R0.2 `:256` 明示「预算账本骨架不在 P1，移至 P2-B」，`:268` 账本以全路径 `internal/gateway/temp_budget.go` 归 P2-B 新增，P1 只剩 P1-a 前置 + P1-b 抽控制器，同一文件不双阶段新增。

### R-A-P1-5（race.txt 截断证据冒充完整）— CLOSED
R0.2 `:49` 登记早期 11 行/8 包截断不冒充 PASS 并回填主控补跑值；§4 G0 门 `:234` 增加日志完整性判据（两日志均 47 行、36 ok 包、0 FAIL、含 `RC=0` 且包数一致，截断不得 PASS）。本审核实测现行证据：`race.txt` 与 `test-default.txt` 均 47 行、36 个 `ok`、`RC=0` 收尾，gateway 分别 335.969s / 240.222s，与 R0.2 回填值逐字一致，判据可机械执行。

### R-B-P1-1（Drain 超时无数值）— CLOSED
R0.2 `:151` 冻结 `drainTimeout = 30s`，时钟起点 = FREEZE 关准入线性化点 `freezeAt`（非 `activeWrites` 变化时刻），进入 QUARANTINED 谓词 `now − freezeAt > 30s AND activeWrites > 0`；测试注入为可注入字段 + fake clock、禁 sleep 等满/无限等待冒充，生产构造强制 30s 并在 `g5/` 记录注入值。与 90s 看门狗关系写明且先于其介入。锚点回源：`lease.go:45`、`watch.go:621`、`stream.go:618` 三处 90s 实测命中 ✓。

### R-B-P1-3（G6 等价性未操作化）— CLOSED
R0.2 新增 §8.4（`:387-402`）开关关等价性八项逐项操作化：每项给采集口径（字段/来源）与 PASS 谓词（Worker 数峰值相等、任务分配序列逐项相等、错误码逐类相等、资源回收回阈值、命中与发布长度/SHA 相等、Range 头字段逐项相等、断连语义相等、恢复进度字节相等），原始字段归档 `g6/equivalence.jsonl`，任一项不满足即 FAIL，SHA 相等仅为第 5 项子条件；P3 预核 + G6 正式判定（`:612/:620` 关闭表、§5.4 `:273` 引用）。benchmark 绿不再冒充等价，判据可机械收集与比较。

### R-B-P1-5（生产 DB 副本自授权越界）— CLOSED
R0.2 `:410` 将只读复制 `mirror-lens.db/-wal/-shm`、`VACUUM INTO`/`.backup`、读生产配置/密钥副本列入 §12 外部授权、须任务所有者单独口令（范围含源/副本 SHA-256 与销毁记录），无口令改全新空 DB + 脱敏清单并登记取舍；§12 `:470` 同步列项。起草线自授权消除。

### R-B-P1-6（G5 资源阈值口径不齐/重复）— CLOSED
R0.2 `:347-355` 立全稿唯一资源阈值统一表（goroutine 请求后 2s 回基线 ±4 `NumGoroutine` 同进程基线 / FD 回基线 ±2 `/proc/<pid>/fd` / RSS 峰值增量 ≤64MiB 独立子进程 `VmHWM` 差），每项注采样方法与比较对象；G5 谓词 `:310` 与 G7 §9.2-6 `:419` 均只引用该表 FD/RSS 行、不另立数值，无双口径重复计算。

## 3. P2 顺手项复核（登记确认）

- R-A-P2-1 + R-B-P2-4（ldflags BuildDate / 逐条环境）：CLOSED。`:298` G4-10 双注 `Commit`+`BuildDate`（与 `version.go:15-22` 注入约定一致）；G4-04/05/06 命令逐条带 `TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false`。
- R-A-P2-2（开关默认 true 检测过窄）：CLOSED。G4-08 `:297` 在字面量 grep 外叠加 `git diff` 范围门（`main.go/internal/config/config.example.yaml` 不得翻默认 true）与双既有测试无条件 PASS。
- R-A-P2-3（行号小漂移）：CLOSED。`:46` 登记函数 `:1747`（源码直读 `savePartialOrDrop` 定义行 1747 ✓）、`:208` `gc.go:66-72`（直读 FSFree 66 起、72 行闭合 ✓）、`cache/recovery.go:978-979` 不变。
- R-A-P2-4 + R-B-P2-1（T02 双层计数）：CLOSED。§7.2 注 `:314` 定 T02 为父用例（自身 1 具名计入 24、PASS 依赖 T12+T13、重叠不重复计独立覆盖、计数恒 24），与 G4-07 双断言互锁。
- R-B-P2-3（透传 hasher 照抄）：CLOSED。`:128` 改为基线实际（提前返回不执行摘要上报、仅 `delivered` 推进、保留上报须单列行为变更），回源 `stream.go:1580-1589` 提前返回分支属实。
- R-B-P2-5 + R-B §8（拼写/既有测试直引/草案自述/配置键措辞）：CLOSED（实质）。「stagin」仅余 C-9 历史引用 `:556`；两既有开关测试在 G4-08/§9.2-4 无条件直引 PASS；§2.2 `:98` 已是「不新增键；该键语义不变默认 false」口径，不再含可误读为允许改键的表述。`:4` 保留合并线来源说明一行，属溯源陈述非草案自述，不构成门禁问题，冻结回填版本行时顺手即可。

## 4. 新增行号回源抽查与冻结注记

R0.2 新增引用已回源基线 `7fe8d62` 抽查（均命中）：`main.go:433-434,607` GB→字节换算三处；`lease.go:45`/`watch.go:621`/`stream.go:618` 90s 看门狗三处；`stream.go:1231,1538`、`abortconn.go:53`；`parallel.go:241-245,577-586`、`parallel_tail_test.go:29`；`stream.go:1747`、`gc.go:66-72`；`test-default.txt:20` 240.222s；`final_gates_r07.sh:59` 六包 120m 口径。未发现虚构行号。

冻结注记（不阻OPEN）：G4-07 固定路径 `docs/3.5.37-unattended-delivery-taskbook.md` 在仓库中尚不存在（实测），系 G1 冻结落位动作（R0.2 C-10 已登记为冻结前关闭条件）；本审核已在 scratch 字节上验证提取命令命中 24，冻结入仓后原样重跑冒烟留痕即可，与原 P0-2「路径未绑定」缺陷性质不同（路径已绑定，仅待落位）。

## 总评

**PASS** — review-A 与 review-B 的 P0/P1 共 18 个编号项在 R0.2 全部 CLOSED（每项新判据均可机械执行，关键命令与数值均经实跑/回源验证），P2 顺手项对齐。R0.2 可进入 G1 冻结（冻结字节以本报告所核 SHA-256 `0e270edc…` 为准；如后续修订线再改字节，须重新独立复核）。

（R0.2 独立复核完，未改仓库，未改 R0.2。）
