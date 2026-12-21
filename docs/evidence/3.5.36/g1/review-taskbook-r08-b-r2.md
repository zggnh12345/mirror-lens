# G1 任务书 R0.8 独立复审报告（Reviewer B r2）

## 审核结论

**VERDICT = CHANGES_REQUIRED**

- **P0 = 0；P1 = 1（本轮新发现）；P2 = 5（含 1 项上轮 P2 残余）。**
- **所审文件：** `docs/3.5.36-unattended-delivery-R0.8.md`
- **所审 R0.8 SHA-256：** `c530568421e517aa15bd47ec4cfcf927545c4e6752b287fba6dd1d78895bad84`（按任务上下文提供值；本轮仅使用 read_file/write_file，未执行哈希命令）
- **仓库 HEAD：** `712975c2d0089589eaf45c735d0c6f1d40904825`
- **R0.7 原稿 SHA-256：** `42acb7dbd8a770057b240524caf2d13f10190833cf78ac9a0b48722fd47ed2d2`（按任务上下文，保持不变）
- **复核范围：** 只读 R0.8、R0.7 与 `docs/evidence/3.5.36/g1/review-taskbook-r08-b-r1.md`；未运行 Go 测试/构建，未访问网络或生产，未修改除本报告外任何文件。

**总体判断：** 上一轮 P1-1～P1-7 的阻断项均已得到实质修订，P2-1、P2-2、P2-5 已闭合，P2-3、P2-4 大部分落实但仍有残余。修订稿新增/残留一处新的 P1：§14.1 G7-6 的 RSS 测量文字自相矛盾，既要求使用 staging 同一长生命周期进程的 VmHWM 前后差值，又禁止用同一长生命周期进程的前后差值代替独立子进程基线，导致 G7 资源阈值无法按文机械复核。另有证据路径、冻结记录绑定和隔离/快照措辞等 P2 问题。冻结前应修订 G7-6，并建议同批收敛 P2。

---

## 一、上一轮 P1 / P2 逐条核验

### P1-1｜§13.1 具名测试提取曾指向 R0.7 —— 已闭合

- **核验位置：** R0.8:903。
- **结果：** 命令已改为 `docs/3.5.36-unattended-delivery-R0.8.md`，输出改为 `g4/r08/named-expected.txt`、`g4/r08/test-names.txt`，明确 `wc -l` 必须等于 `137`，并增加 `grep -Fx 'TestMainWiresSeamlessSwitch'` 与 `grep -Fx 'TestSeamlessSwitchConfigLoad'` 命中断言。与 §0.2:33、§10.3:580、§11.11:870-873 一致。
- **结论：** 关闭。

### P1-2｜§13.3 配置/模板/UI diff 必须为空与 R0.8 开关改动矛盾 —— 已闭合

- **核验位置：** R0.8:920，对照 :667、:671、:1214。
- **结果：** 已改为白名单 + 精确差异门禁：`internal/api/web` 必须为空；`internal/config`、`config.example.yaml` 仅允许 §20 白名单内及 `parallel.seamless_switch` 相关改动；指定文件 diff 必须满足唯一新增用户可见键为 `parallel.seamless_switch`、`config.example.yaml` 为 `false`、YAML tag 为 `seamless_switch`、cfgSchema 项 `Restart=true`、不得出现第二个新增键或默认 true；结果写 `g4/r08/diffs.log`，不符即 FAIL。
- **结论：** 关闭。仅剩 P2-5（`gateway.go` 注释不在 §13.3 指定 diff 文件列表内）。

### P1-3｜R0.8 证据目录未传播到 G4/G5/G6 正文，§17 漏 `final/r08/` —— 已闭合

- **核验位置：** R0.8:34、:903-904、:907、:912-915、:920、:933、:987-992、:1018、:1131-1140。
- **结果：** G4/G5/G6/G7 正文与 §17 的 R0.8 产物路径均已改为 `g4/r08/`、`g5/r08/`、`g6/r08/`、`g7/`；§17:1139-1140 已列出 `final/r08/`（`candidate-manifest.txt`、`final-verdict.md`、`cleanup.txt`、`review-final-delivery.md`），并注明 R0.7 `final/` 只读保留。
- **结论：** 关闭。

### P1-4｜G6 的 R0.8 重跑缺少新冻结记录与路径绑定 —— 已闭合

- **核验位置：** R0.8:987-992、:1018、:1126-1130。
- **结果：** §15.1 已新增 R0.8 产物路径与冻结条款：`g6/r08/PLAN-G6-FREEZE-R0.8.txt` 采样前写入，绑定 R0.8 任务书 SHA、最终候选 commit（`P4b` 后 HEAD）、fixture 文件 SHA-256、`TMPDIR=/dev/shm`/`GOTOOLCHAIN=local`/`GOFLAGS=-buildvcs=false` 回显与 `df` 峰值；§15.1:989 要求从零跑满 7 轮 A/A（仅允许一次重跑）与正式对照，不得复用 R0.7 二进制、样本或结论；§15.1:990/992 明确诊断绝对预算逐字沿用 `g6/PLAN-G6-FREEZE.txt`（R0.6）第 41–45 行三条上界，不重新标定；§15.3.1:1018 同步要求 runner 写入 `g6/r08/`。
- **结论：** 关闭。

### P1-5｜§16.3 提交/回滚清单缺少 R0.8 开关与测试提交 —— 已闭合

- **核验位置：** R0.8:663、:667-671、:1079-1082、:911、:907。
- **结果：** §10.8 已明确拆为 `P4a`（用户开关接线，`631de32` 对应改动）与 `P4b`（接线/配置具名测试，`f15df56` 对应改动）两个独立提交，位于版本 bump 之后；§16.3:1079-1080 已列入两个回滚点，:1081 说明其为“bump 为最后代码提交”的唯一例外且最终 G4/G5/G6/G7 在 `P4b` 后 HEAD 执行；§16.3:1082 规定 `P4a`/`P4b` 成对逆序 revert；§13.1:907 回滚演练覆盖 §16.3 每个提交。
- **结论：** 关闭。另见 P2-2（冻结记录对两个提交 SHA 的绑定仍不完整）。

### P1-6｜G7 隔离/凭据/生产保护缺少可执行约束，base URL 与脱敏要求冲突 —— 已基本闭合

- **核验位置：** R0.8:958-962、:965-972、:1133-1136、:1209。
- **结果：**
  1. :958 已要求 staging 独立数据目录与监听端口、不加入生产网络、启动前重写 data/cache/log/recovery/listen 等全部可写路径、脱敏 diff 记录、不得以读写方式挂载生产目录；
  2. :959 已指定只读复制 `mirror-lens.db`、`-wal`、`-shm` 后 `VACUUM INTO`、`PRAGMA integrity_check` 必须为 `ok`，副本目录 `0700`/文件 `0600`、仓库外 scratch、不得进入 `docs/evidence/` 或 git，G7 结束按 `final/r08/cleanup.txt` 销毁；
  3. :960 要求通过真实 `parallel.seamless_switch: true` 配置路径打开并保留 false 对照，各自独立 DB 快照与冷缓存目录；
  4. :961/:966 已把“实测 base URL”改为脱敏地址：移除 userinfo/query/fragment，仅保留协议/主机/端口/去参数化路径；疑似签名路径用稳定哈希并附映射规则；写盘后做凭据/签名参数扫描，结果写 `g7/redaction-check.txt`；
  5. :972 G7-7 要求由 `/proc/<pid>/fd` 与 mountinfo 证明所有可写路径指向 staging，并明确“不得用 `StartedAt` 代替‘生产 DB 未被写入’的直接证明”。
- **结论：** 主要 P1 风险已闭合。残留 P2-3（“配置与密钥副本只读”与 G7-4 保存配置重启回读的措辞张力）与 P2-4（live DB + WAL/SHM 文件级复制的一致性方法可进一步加固）。

### P1-7｜G7 判定谓词存在空洞、不可机械复核 —— 已基本闭合（G7-6 残留新 P1）

- **核验位置：** R0.8:964-975、:1172。
- **结果：**
  1. :964 已把 G7 拆为 **G7-evidence**（G7-1..G7-7）与 **G7-speed**（G7-8）；只有 G7-evidence 全 PASS 且 G7-speed 为 PASS 才可记「G7 PASS」，G7-speed 为 `NOT_DEMONSTRATED` 时只能记「G7-evidence PASS / 实际提速 NOT_DEMONSTRATED」；
  2. :967 G7-2 明确未观测到接管记 `NOT_TRIGGERED`（不得记 PASS），允许 staging 专属真实源子集补做并单独标注；
  3. :970 G7-5 明确真实源自然缺失类记 `NOT_OBSERVED` 并引用 G5 具名测试 fixture 证据，staging 受控 fixture 补足必须单独标记 `fixture`，覆盖不完整 G7-evidence 不得 PASS；
  4. :973 G7-8 已规定 N=3 配对、交错顺序、同一公开 Blob/同源、每轮冷缓存、中位耗时改善 ≥10% 且无单轮劣化 >5% 才可 PASS，否则 `NOT_DEMONSTRATED`；§18:1172 已同步为 G7-1..7 PASS 且 G7-8 为 PASS 或如实 `NOT_DEMONSTRATED`。
- **结论：** 上轮 P1-7 的谓词空洞已闭合。但 G7-6 的 RSS 测量说明出现自相矛盾（见下文 P1-1）。

### P2-1｜残留与 R0.8 决定矛盾的旧文本 —— 已闭合

- **核验位置：** R0.8:659、:8、:1199、:579、:544、:33-34、:27。
- **结果：** §10.7:659 已改为“不新增其他用户配置（R0.8 唯一例外为 `parallel.seamless_switch`，见 §10.8）”；:8 与 :1199 已改为 G0–G7 并注明 G7 仅按 §20 有限授权执行；§10.3:579 已补 R0.8 双复核要求与“绑定本文件 SHA 与同一候选 HEAD”；§10.0 D-1:544 已改为 R0.8 冻结记录 `PLAN-FREEZE-R0.8.txt`、R0.7 历史记录；§0.2:33-34 已按 1–7 顺序重排并明确 R0.8 记录路径。
- **结论：** 关闭。

### P2-2｜§17 证据树与最终 manifest 字段缺 R0.8 开关/G7 细节 —— 已闭合

- **核验位置：** R0.8:1133-1140、:1146。
- **结果：** §17 `g7/` 已增补 `config-path.txt`、`redaction-check.txt`、`fixture-cases.jsonl`、`staging-build.txt`、`G7.md` 等；§17:1146 `final/r08/candidate-manifest.txt` 必填字段已包含 R0.8 任务书 SHA-256、`ZeroStallBlobHandoverEnabled` 默认值 false、`parallel.seamless_switch` 默认值 false、`P4a`/`P4b` 提交 SHA、G7 证据目录摘要 SHA-256 与镜像身份声明。
- **结论：** 关闭。

### P2-3｜G7 测量细节不足以复核数值 —— 部分闭合

- **核验位置：** R0.8:966、:971、:973。
- **结果：** G7-1 已定义 8 MiB Range GET 三次、TTFB 与正文速率中位数、连接复用与时间戳；G7-8 已定义 N=3 配对/交错/冷缓存与阈值；G7-6 已定义 staging 进程启动后 60s 空载基线、请求结束 2s 后采样、FD 路径与 `INCONCLUSIVE` 条件。**但 G7-6 的 VmHWM 测量文字自相矛盾（见 P1-1）；G7-8 未见独立证据文件路径（见 P2-1）。**
- **结论：** 部分闭合，残余转入本轮 P1-1、P2-1。

### P2-4｜§10.3 与冻结记录未绑定 R0.8 开关和 G7 证据 —— 部分闭合

- **核验位置：** R0.8:580、:1146、:0.2:33。
- **结果：** §10.3:580 已加入“外部边界与 G7 授权范围、R0.8 开关文件白名单与默认 false、D-1 裁定与理由、§11 具名测试冻结计数 137、G6 环境 TMPDIR=/dev/shm”；§0.2:33 已加入 R0.8 开关授权与文件白名单、唯一用户可见键、默认 false。**但冻结记录内容清单仍未要求记录 `P4a`/`P4b` 提交 SHA（或说明在 `MANIFEST.txt`/`final/r08/candidate-manifest.txt` 中的绑定路径），也未明确 G7 staging 候选 commit 的证据绑定字段。**
- **结论：** 部分闭合，转为 P2-2。

### P2-5｜G4 开关默认值命令只覆盖 Go 字面量，未覆盖配置层 —— 已闭合

- **核验位置：** R0.8:904、:920。
- **结果：** §13.1:904 已增加 `TestSeamlessSwitchConfigLoad` 对未写键默认 false、写 true 后读入为 true 的断言；并增加机械检查：`config.example.yaml` 中 `seamless_switch` 行为 false、`internal/api/config.go` 的 cfgSchema 项 `Restart=true`、`internal/config/config.go` 的 YAML tag 为 `seamless_switch`，任一不符即 FAIL；§13.3:920 同步断言。原 `ZeroStallBlobHandoverEnabled` 非测试 Go 文件 grep 门禁与 `TestZeroStallBlobHandoverDisabledByDefault` 保留。
- **结论：** 关闭。

---

## 二、本轮新发现与残余发现

### P1-1（新）｜§14.1 G7-6 的 RSS 测量方法自相矛盾，无法机械复核

- **位置：** R0.8:971，对照 §14:933。
- **原文：** “峰值 RSS 用同一 staging 进程 `/proc/<pid>/status` 的 `VmHWM`（请求前 before、请求后 after，增量 = after − before；`VmHWM` 是进程生命周期高水位，**禁止用同一长生命周期进程的前后差值代替独立子进程基线**）”。
- **问题：**
  1. 前半句明确要求使用 staging 同一长生命周期进程的 before/after 差值；后半句又禁止用同一长生命周期进程的前后差值代替独立子进程基线。两条指令在同一括号内直接冲突，执行者无法判断应当继续使用 staging 进程 `VmHWM` 差值，还是必须另建独立子进程基线。
  2. `VmHWM` 是进程生命周期高水位；staging 在 G7 期间会先跑源池矩阵、开关打开/关闭下载等多个场景。即使启动后静置 60s，`before` 也可能已被先前场景抬高，`after − before` 可能低估本次场景峰值、甚至为 0，不能独立证明“请求场景 RSS 增量 ≤64 MiB”。
  3. G7-6 是 G7-evidence 的必需项，阈值 `RSS 增量 ≤64 MiB` 的测量方法不可机械复核，属于验收判据本身不合格。
- **修改建议（二选一，写死一种）：**
  - **方案 A（推荐，沿用 §14 D-7 口径）：** 为 RSS 场景启动独立的 staging 子进程/一次性 staging 实例，先完成初始化与冷缓存预分配，再读取 `VmHWM` 作为 before，执行单个场景后读取 after；独立空载 staging 实例作为基线。删除“同一 staging 进程”的前后差值表述。
  - **方案 B（保留 staging 进程内测量）：** 删除“禁止用同一长生命周期进程的前后差值代替独立子进程基线”的矛盾句，明确 staging 每个 RSS 场景必须从全新进程开始（或在场景前重启 staging），并写明“若无法排除历史峰值/后台健康探测/Janitor 干扰，记 `INCONCLUSIVE`”；采样点与命令写入 `g7/runtime-d7.txt`。
- **严重性理由：** G7-6 是冻结后的机械验收门禁；当前文本自相矛盾，无法据此判断证据是否有效，应在冻结前修正。

### P2-1（新）｜G7-8 提速配对缺少独立证据路径与预登记落盘要求

- **位置：** R0.8:973、:1133-1136、:1147。
- **问题：** G7-8 要求“预先登记 N=3 配对、交错顺序……记录客户端总字节与总耗时”，但 §17 的 `g7/` 清单没有对应文件（如 `speed-pairs.jsonl` / `speed-summary.md` / `G7.md` 强制小节），§17 G7 动作也未列 G7-8 提速配对结果。虽然可塞入 `switch-on-timeline.jsonl`/`switch-off-timeline.jsonl`/`G7.md`，但未写明，证据完整性与 `final/r08/candidate-manifest.txt` 的 G7 目录哈希复核缺少机械落点。
- **修改建议：** 在 §17 `g7/` 增加明确文件（例如 `speed-pairs.jsonl` 或 `speed-summary.md`），或规定 `G7.md` 必须包含“G7-8 预登记方案 + 每轮 on/off 客户端总字节与总耗时 + 中位数与单轮劣化表”小节；§14.1:973 与 §17:1147 同步引用该路径。

### P2-2（上轮 P2-4 残余）｜冻结记录与 staging 候选 commit 绑定仍不完整

- **位置：** R0.8:580、:1146、:33。
- **问题：** §10.3:580 已记录开关白名单/默认 false/G7 授权范围，但未写入 `P4a`/`P4b` 提交 SHA（或明确其只在 `MANIFEST.txt`/`final/r08/candidate-manifest.txt` 登记），也未写明 G7 证据必须绑定 staging 候选 commit（当前仅有 `staging-build.txt` 文件名，没有字段要求）。§0.2:33 规定“提交 SHA 只登记在 MANIFEST 与 candidate-manifest”，与“冻结记录需绑定提交”存在口径差异。
- **修改建议：** 在 §10.3:580 增加“`P4a`/`P4b` 提交 SHA 及 G7 staging 候选 commit 按 §0.2:33 登记于 `MANIFEST.txt`/`final/r08/candidate-manifest.txt`，G7 证据在 `g7/staging-build.txt`/`G7.md` 记录同一候选 commit 与任务书 SHA”，或直接在冻结记录中列出（G1 冻结时点可用占位/后续补充规则）。避免 P1-4/P1-5 的 SHA 绑定在 G7 侧断链。

### P2-3（新/关联 P1-6）｜“配置与密钥副本只读”与 G7-4 保存配置重启回读的措辞张力

- **位置：** R0.8:959、:960、:969。
- **问题：** :959 写“配置与密钥副本只读”，但 :960/:969 要求 staging 配置保存 `parallel.seamless_switch: true` 后重启生效并回读。若把 staging 配置副本设为只读，G7-4 无法执行；若可写，则“只读”指向不明。
- **修改建议：** 明确“生产侧复制的原始配置/密钥文件以只读方式获取且不得回写；staging 使用的派生配置在 staging 独立目录内可写，修改前后 diff 脱敏记录并写 `g7/config-path.txt`；生产目录始终不得以读写方式挂载”。同时注明密钥文件即使复制到 staging 也不进入证据/git 且按 `final/r08/cleanup.txt` 销毁。

### P2-4（新/关联 P1-6）｜live SQLite 文件级复制的一致性方法可加固

- **位置：** R0.8:959。
- **问题：** “只读复制 `mirror-lens.db`、`-wal`、`-shm` 后执行 `VACUUM INTO`”在存在并发写入时，文件级逐个复制不保证是同一事务视图；虽然 `PRAGMA integrity_check = ok` 能拦截部分损坏，但可能得到缺少最新事务或 WAL/SHM 不匹配的副本。作为 staging 副本影响有限，但既然目标写的是“SQLite 一致性快照”，建议把方法写实。
- **修改建议：** 明确使用只读连接的 SQLite online backup（如 `sqlite3 'file:<prod>?mode=ro' ".backup '<scratch>/mirror-lens.db'"`）或先确认生产写入静默/受控 checkpoint 后再复制，并记录命令、源文件哈希、副本哈希与 `PRAGMA integrity_check` 输出；失败/不一致时重新生成，不得继续 G7。若坚持文件复制，至少写明“复制前后校验源/副本哈希与 WAL 帧边界，任何不一致即重试或中止”。

### P2-5（新/轻微）｜§13.3 指定 diff 文件列表漏 `internal/gateway/gateway.go` 注释白名单

- **位置：** R0.8:920，对照 :1214。
- **问题：** §20:1214 白名单包含 `internal/gateway/gateway.go` 注释改动，但 §13.3:920 的 `git diff --stat -- ...` 指定文件列表未包含 `internal/gateway/gateway.go`；若实施时按白名单改了该注释，`diffs.log` 不会覆盖该文件，配置/文件范围证据不完整。
- **修改建议：** 将 `internal/gateway/gateway.go` 加入 §13.3:920 的 diff 检查范围，或注明该文件仅允许注释改动、其 diff 摘要单独写入 `g4/r08/diffs.log`。

---

## 三、任务要求项汇总核对

| 核对项 | 结果 | 说明 |
|---|---|---|
| 上一轮 P1-1～P1-7 是否逐条闭合 | **7/7 已闭合** | P1-1～P1-7 均有对应修订；P1-6/P1-7 主要条款已落实，残余转入本轮 P2/P1。 |
| 上一轮 P2-1～P2-5 是否逐条闭合 | **3/5 闭合，2/5 部分闭合** | P2-1、P2-2、P2-5 关闭；P2-3、P2-4 部分闭合，残余见本轮 P1-1/P2-1/P2-2。 |
| 是否降低门槛 | **否** | G6 统计口径、数值门槛、benchmark 列表、7 轮 A/A 与诊断预算沿用不变；G4 具名测试 135→137 为新增 2 项；配置 diff 由“必须为空”改为“白名单 + 精确断言”，未扩展到白名单外；G5 §11.8 十项与 D-7 阈值未变；G7 仅新增门禁。 |
| 是否留下旧文本矛盾 | **大部分已清理，仍有 2 处措辞矛盾/张力** | P2-1 旧文本已修；仍存在 G7-6 RSS 测量自相矛盾（P1-1）与“配置副本只读”vs“保存配置”（P2-3）。 |
| G7 判据是否可机械复核 | **部分不通过** | G7-1/2/3/4/5/7/8 均已具备可检查字段或允许值；G7-6 的 VmHWM 测量方法自相矛盾，不能按文机械复核（P1-1）；G7-8 缺独立证据路径（P2-1）。 |
| G7 是否符合授权边界 | **是** | §20:1209 限定隔离 staging（只读生产 DB/配置/密钥副本）、真实源池只读 GET/HEAD Range 与公开 Blob 冷流下载测速、不写生产库/凭据/真实源配置、不污染生产；§14.1 的独立的 staging 目录/端口、脱敏、销毁、不部署生产/不改默认 true 与 §20 一致。 |
| 证据路径是否完整 | **基本完整，缺 G7-8 落点** | §0.2:34、G4/G5/G6 正文、§17 `g4/r08/`、`g5/r08/`、`g6/r08/`、`g7/`、`final/r08/` 路径一致；G7 `g7/` 清单覆盖 config-path、redaction、fixture、isolation、runtime、staging-build、G7.md；缺 G7-8 提速配对独立证据文件/强制小节（P2-1）。 |
| 具名测试是否为 137 | **是** | 逐节人工计数：§11.1=19、§11.2=20、§11.3=37、§11.4=17、§11.5=8、§11.6=13、§11.9=12、§11.10=9、§11.11=2，合计 137；§10.4 重复列出的 9 项被 §13.1 `sort -u` 去重，不增加唯一条数。 |
| 凭据/生产隔离约束是否充分 | **基本充分，建议加固 P2-3/P2-4** | 已有独立目录/端口、启动前重写可写路径、禁止读写挂载生产、脱敏 diff、只读副本+`0700/0600`+仓库外 scratch+清理、地址脱敏与扫描、直接隔离证明；需澄清配置副本读写语义与 SQLite 快照一致性方法。 |

---

## 四、修改建议（按优先级）

1. **修复 P1-1（G7-6）：** 删除/重写 VmHWM 自相矛盾句，二选一固定为“独立 staging 子进程/实例”或“每场景全新 staging 进程 + 历史峰值/后台干扰记 INCONCLUSIVE”；给出可直接执行的采样命令与写入 `g7/runtime-d7.txt` 的字段，避免用同一长生命周期进程差值证明 185 MiB 场景 RSS 增量。
2. **补 G7-8 证据落点（P2-1）：** 在 §17 增加 `g7/speed-pairs.jsonl`（或 `speed-summary.md`）或规定 `G7.md` 强制小节，并在 §17 G7 动作中列出。
3. **补冻结/候选 SHA 绑定（P2-2）：** 在 §10.3:580 或 §0.2:33 明确 `P4a`/`P4b` 提交 SHA 与 G7 staging 候选 commit 的登记位置和字段名（`MANIFEST.txt`、`final/r08/candidate-manifest.txt`、`g7/staging-build.txt` / `G7.md`）。
4. **澄清配置副本读写（P2-3）：** §14.1:959 区分“生产侧源副本只读”与“staging 派生配置在 staging 目录内可写”，并把改动写入 `g7/config-path.txt`。
5. **加固 SQLite 快照（P2-4）：** 采用只读 SQLite `.backup`/受控 checkpoint 或写明文件复制一致性校验步骤；保留 `PRAGMA integrity_check` 必须 `ok` 门禁。
6. **补 §13.3 diff 覆盖（P2-5）：** 将 `internal/gateway/gateway.go` 注释改动纳入 diff 记录或单独注明。

---

## 五、只读核验记录（本轮）

- 读取：`docs/3.5.36-unattended-delivery-R0.8.md`（1250 行，file_size 131625；SHA 按任务上下文 `c530568421e517aa15bd47ec4cfcf927545c4e6752b287fba6dd1d78895bad84`）
- 读取：`docs/3.5.36-unattended-delivery-R0.7.md`（1199 行；SHA 按任务上下文 `42acb7dbd8a770057b240524caf2d13f10190833cf78ac9a0b48722fd47ed2d2`）
- 读取：`docs/evidence/3.5.36/g1/review-taskbook-r08-b-r1.md`（200 行）
- 仓库 HEAD（按任务上下文）：`712975c2d0089589eaf45c735d0c6f1d40904825`
- 本轮受工具限制仅调用 read_file/write_file，未执行 shell、搜索、网络、测试或 git 命令；因此未独立计算文件 SHA，SHA/HEAD 以任务上下文提供为准。

**总体结论：** 上一轮 7 项 P1 已实质闭合，但修订稿新增 G7-6 测量方法自相矛盾，且 G7-8 证据落点、冻结/候选 SHA 绑定等仍有 P2 残余。建议先修复 P1-1 后再冻结；若主控认为 G7-6 矛盾不阻断，则至少在冻结记录中明确按方案 A 或 B 执行并同步 `g7/runtime-d7.txt` 字段。
