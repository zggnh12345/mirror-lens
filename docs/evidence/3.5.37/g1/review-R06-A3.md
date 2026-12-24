VERDICT=CHANGES_REQUIRED
SHA256=4408dae0f906e3a85cce1c414bac609b0eddd14f0de36873aa3f062e925a95b5 blob=876a919ca02d3d86eb249f827e098fa2d0105efe HEAD=b788e0248dd88a01e56ee682bdddc1a45b2926a8

# R0.6 A终线短回线核查（本轮新增：86400探针周期登记 + 场景起测前置）

- 对象：repo `docs/3.5.37-unattended-delivery-taskbook-R0.6.md`（648行）；前版 `4b783da:...` 实测 sha256=`2bc8f02cb733035ffdbbd945ad8b7d007619dab660d1bed42f3d99baa376c0a5`，与 A2 报告预期一致。
- 实测复算（终端）：`git rev-parse HEAD`=`b788e0248dd88a01e56ee682bdddc1a45b2926a8`；`sha256sum`=4408dae0…（上值一致）；`git hash-object`=876a919c…（上值一致）。无 P0 身份问题。
- 纪律：仅只读工具；未改仓库/scratch 脚本或证据、未提交、未起进程、未联网、未读 B 线报告。

## 逐项核查表

| 项 | 判定 | 证据（文件:行号） |
|---|---|---|
| 1a 前置三处数值一致（≥60s/连续两点相等/最长360s/INCONCLUSIVE） | 一致（数值面） | 文首 L3、§7.3 G7采样列 L353、§9.2-6 L431 三处均含 `≥60s`+`连续两点相等`+`360s`+`INCONCLUSIVE`，只紧不松，无第二套阈值 |
| 1b 前置自包含可判定 | 不达标（P2-1） | 仅 L353 给全操作定义（`间隔 ≤30s`、最长360s未满足记INCONCLUSIVE）；L3 与 L431 省略采样间隔，仅 L431 有「只引用§7.3…不另立数值」委托语，L3 无委托语；`最长360s` 起算点（冷启动起/≥60s后另计）三处均未明示 |
| 2a 86400 与 fixture 代码 | 一致 | 文档 L353/L431：三键/探针周期 `86400s`；`g7r05.py:79` `interval_sec: 86400`、`g7r05.py:81` `host_probe_interval_sec: 86400`、`host_probe_scan_sec: 86400`，逐值一致；生产默认不变（L431 明示） |
| 2b 根因代码回源 | 不达标（P1-1/P2-2） | 见下 |
| 3a diff 范围（vs 2bc8f02c 前版） | 仅四处 | `git diff 4b783da b788e02` = 4 hunks/4+/4−：L3 文首、L353 §7.3采样列、L431 §9.2-6、L648 文末；§14 L513 未触碰 |
| 3b 关键阈值数值逐值未变 | 未变 | diff 上下文逐值核对：`±2`、地板`+2`、`120s`、`≤64MiB/64 MiB`、`±4`、`180s`、`≤15s` 数值与方向均未改；计数增量（±2:8→9、地板+2:7→8、120s:11→12、64MiB:1→2、≤30s:3→4）全部来自 L3「全部不变」列举与 L353 新增前置间隔的提及，非阈值变更。无放宽 |
| 4 文末声明覆盖 | 覆盖（L648）但 §14 登记未同步（P2-3） | L648 已含「场景起测前置条件与探针周期隔离登记」；§14 F-R06-1（L513）原文仍只有 FD 拆分旧述，未登记前置与 86400 隔离 |

## 第2项回源细节（P1-1 / P2-2）

- 代码事实：`main.go:625` 注释「启动 45 秒后扫一轮」、`main.go:628` `discover.Scan(ctx, st)`、`main.go:638` `time.After(45 * time.Second)`、`main.go:640` `scan()`；`discover.Scan` 成功且 `n>0` 时调 `eng.Run(2)`（`main.go:632`，Engine.Run 见 `internal/runner/runner.go:299`）。`HostProbeRunner` 在 `main.go:563` 独立启动，`Run` 先 `Once` 后按 `ScanInterval` ticker 周期跑（`internal/runner/hostprobe.go:182-199`），其拨号在 `runOne`（`hostprobe.go:520,547`）。
- P2-2：文首 L3 与 §7.3 L353 均引 `main.go:623-635`，但 45s 定时器在 L638、执行点在 L640，不在所引区间内（L623 为 `go jan.Run`）；行号范围回源不准，应改引 `625-640`（或 `626-640`）。
- P1-1：L3 称「残留 socket 均为 `HostProbeRunner.runOne` 的 SYN_SENT 在途拨号…实测证据见 fd-row-recheck.json / fd-phase-verify.json」。实测两文件均无 `SYN_SENT`、无 `HostProbeRunner` 字样（fd-row-recheck 仅分项轨迹/地板，fd-phase-verify 仅 quiet 时序）；含 SYN_SENT 快照+goroutine 栈（`internal/runner/hostprobe.go:547` 经 `probe/registryhost.go:162` 拨号）的实测证据在 `evidence/leak-location.json`。且「discover.Scan 引发 HostProbeRunner 拨号」因果与代码不符：discover 触发的是 `eng.Run(2)`（Engine 探测），HostProbeRunner 为独立周期 ticker，discover 仅经新增源成为其后续 jobs；L353 并列表述（discover 与 HostProbeRunner 相位干扰）尚可，L3 因果句须订正并改引正确证据文件。

## 问题清单

- P0：0（SHA/blob/HEAD 与上值完全一致；±2、地板+2、120s、RSS 64MiB 逐值未变；无第二套操作性阈值；新增前置只紧不松）
- P1：1
  - P1-1 L3 根因回源错误：SYN_SENT/runOne 栈证据引错两文件（实为 leak-location.json），且 discover→HostProbeRunner 因果与 main.go/runner 代码不符。
- P2：3
  - P2-1 前置自包含不足：L3/L431 缺 ≤30s 采样间隔（仅 L353 完整），360s 起算点未明示。
  - P2-2 `main.go:623-635` 行号区间未含 45s 定时（638）与 scan 执行（640）。
  - P2-3 §14 F-R06-1（L513）未同步登记场景起测前置与 86400 探针隔离，与 L3「同步 §14」总述范围不一致（文末 L648 声明本身已覆盖新改动）。

结论：阈值一致性与「只紧不松」成立，但根因回源与登记完整性不达标 → CHANGES_REQUIRED（P0=0，P1=1，P2=3）。订正 P1-1 引用/因果、补 P2 三项后可短回线 PASS，不需动任何阈值数值。
