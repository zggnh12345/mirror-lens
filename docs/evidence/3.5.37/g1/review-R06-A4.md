VERDICT=PASS
SHA256=5ae2e17b8685fe4285119e403f991bc8df5631e8a2bdf22e2d22f13d1da336ca blob=f32b8fc1c4aca11d0c6914ce914a0432637889d1 HEAD=c5df2c0bc1fdab847896080f8eff39eef38d04c4

# R0.6 A短回线核查 A4（仅订正 P1-1/P2-1/P2-2/P2-3，不重开整门）

- 对象：`docs/3.5.37-unattended-delivery-taskbook-R0.6.md`（648行，repo `/opt/data/cache/scratch/ml-3.5.36/repo`）；前轮报告 `review-R06-A3.md`（P1=1、P2=3）。
- 实测复算（终端）：`git rev-parse HEAD`=`c5df2c0bc1fdab847896080f8eff39eef38d04c4`；`sha256sum`=5ae2e17b…da336ca；`git hash-object`=f32b8fc1…7889d1。三值与上值逐字一致，无身份问题。
- 纪律：仅只读工具；未改仓库/scratch（本报告除外）、未提交、未跑测试/起进程、未联网。
- 变更范围：`git diff b788e024 HEAD` = 1 file / 4+/4−（L3 文首、L353 §7.3 G7 采样列、L431 §9.2-6、L513 §14 F-R06-1），与订正范围一致；阈值数值 ±2、地板+2、120s、≤64MiB、±4、180s、≤15s 在 diff 上下文中逐值未变。

## 逐条状态表

| 项 | 状态 | 证据（回源） |
|---|---|---|
| P1-1 根因句订正 | **闭合** | L3、L353 均改述「两路独立后台活动」：`main.go:625-640` 启动 45s 硬编码 `discover.Scan` 自行发起 Engine 探测（`main.go:632 eng.Run(2)`）、与 `HostProbeRunner` 独立 30s 周期 ticker（`hostprobe.go:182-199`，L182-183 先 `Once`、L184 `NewTicker(ScanInterval)`、L192-193 ticker 驱动 `Once`）后续扫描的候选探针拨号并列，不再称 discover 引发 HostProbeRunner 拨号；残留 socket 归因 `HostProbeRunner.runOne`（`hostprobe.go:547` → `probe/registryhost.go:162`）SYN_SENT 在途拨号，证据改引 `evidence/leak-location.json`（L3、L353 各 1 处，该文件实存且含 SYN_SENT 快照与 `runOne`/`hostprobe.go` goroutine 栈）。残留扫描：`623-635`=0、`实测证据见 fd-row-recheck`=0、`实测证据见`=0；全文 `fd-row-recheck` 仅剩 1 处，为 L4 修订依据「分项轨迹」合法引用，不算残留。 |
| P2-1 前置自包含 | **闭合** | 三处前置均含「间隔 ≤30s」+「自冷启动起至多等 360s」：L3「连续两个间隔 ≤30s 采样点相等…自冷启动起至多等 360s 未满足记 INCONCLUSIVE」、L353 同（采样列）、L431「连续两个间隔 ≤30s 采样点相等方进入场景（自冷启动起至多等 360s）」；终端计数 `间隔 ≤30s`=3、`自冷启动起至多等 360s`=3。360s 起算点（自冷启动起）三处均已明示。 |
| P2-2 行号区间 | **闭合** | 文首与 §7.3 两处引用均改 `main.go:625-640`；实读 `main.go:625` 注释「启动 45 秒后扫一轮」、L628 `discover.Scan`、L632 `eng.Run(2)`、L638 `time.After(45 * time.Second)`、L640 `scan()`——45s 定时器与 scan 执行均落在 625-640 内。`623-635` 全文计数 0。 |
| P2-3 §14 登记 | **闭合** | §14 F-R06-1（L513）影响列补入「场景起测前置（冷启动空载 ≥60s + socket 连续两 ≤30s 采样相等、最长 360s 记 INCONCLUSIVE）与隔离 fixture 探针周期 86400s 的登记见 §7.3 G7 行采样列与 §9.2-6」；与 L3「同步 §14」总述一致，文末 L648 声明仍覆盖。注：§14 为登记性转述并显式委托 §7.3/§9.2-6 为规范出处（360s 写作「最长 360s」可接受），不另立操作数值。diff 四行中 ±2/地板+2/120s/≤64MiB 等数值逐值未变。 |

## 新增问题清单

- P0：0
- P1：0（本轮订正未引入新 P0/P1）
- P2：0（P1-1、P2-1、P2-2、P2-3 四项均闭合，无新增须报问题）

结论：四项订正全部回源一致、阈值数值未变、无第二套口径 → PASS（P0=0，P1=0，P2=0）。
