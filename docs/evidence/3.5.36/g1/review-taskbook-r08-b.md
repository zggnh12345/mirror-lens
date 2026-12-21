# G1 任务书 R0.8 独立复审报告（Reviewer B 最终轮）

## 审核结论

**VERDICT = PASS**

- **P0 = 0；P1 = 0；P2 = 0。**
- **所审文件：** `docs/3.5.36-unattended-delivery-R0.8.md`（1250 行）。
- **所审 R0.8 SHA-256：** `23d73326f9858abee84e1deefb4dbe87119696e7e8d77eb7911a20b9e591a960`（按任务上下文提供值；本轮未执行哈希命令）。
- **仓库 HEAD：** `b93de8099f5349f7259b9159696bfddb13543b98`（按任务上下文提供值）。
- **R0.7 原稿 SHA-256：** `42acb7dbd8a770057b240524caf2d13f10190833cf78ac9a0b48722fd47ed2d2`（按任务上下文，保持不变）。
- **复审范围：** 只读 R0.8、R0.7 与本轮上一份报告 `docs/evidence/3.5.36/g1/review-taskbook-r08-b-r2.md`；未运行测试、构建、网络或 git，未修改除本报告外任何文件。

**总体判断：** 上一轮报告中的 P1（G7-6 RSS 测量自相矛盾）与 P2-1～P2-5 均已实质闭合；未发现门槛降低、137 项具名测试减少、G7 授权/隔离/证据路径断链或新的阻断性矛盾。可以冻结。

---

## 一、上一轮 P1 / P2 逐条核验

### P1-1（上一轮 G7-6）｜RSS 测量方法自相矛盾 —— 已闭合

- **核验位置：** R0.8:971，对照 R0.8:933（§14 D-7）。
- **结果：** 当前文本已改为“RSS/FD 必须用**为单次场景全新启动的 staging 实例**测量……不得复用同一次长生命周期实例的 `VmHWM` 前后差值”。流程明确为：新实例冷启动、空载 60s 后读 `VmHWM` 作为 before，执行单个 185 MiB/真实 Blob 场景、结束 2s 后读 after，增量 = after − before；另用全新空载实例采样作为基线；实例非全新或后台健康探测/Janitor 干扰无法排除时记 `INCONCLUSIVE`。上一轮“同一 staging 进程前后差值”与“禁止同一长生命周期进程前后差值”的同句冲突已删除。
- **与 §14 D-7 一致性：** 均要求独立/全新进程、`VmHWM` 前后采样、不得用长生命周期进程差值代替；G7-6 另将采样点、pid、原值、增量与判定落盘到 `g7/runtime-d7.txt`，可机械复核。
- **结论：** 关闭。

### P2-1｜G7-8 提速配对缺少独立证据路径 —— 已闭合

- **核验位置：** R0.8:973、:1133-1136、:1147。
- **结果：** G7-8 已明确“预登记与逐轮结果写 `g7/speed-pairs.jsonl`，汇总写 `g7/G7.md` 的 G7-8 小节”；§17 的 `g7/` 清单已包含 `speed-pairs.jsonl` 与 `G7.md`，§17 G7 动作也要求归档 G7-8 预登记与逐轮结果。
- **结论：** 关闭。

### P2-2｜冻结记录与 staging 候选 commit 绑定不完整 —— 已闭合

- **核验位置：** R0.8:33（§0.2 第 3 条）、:580、:1071、:1146。
- **结果：** §10.3 冻结记录要求已增加：记录 `P4a`/`P4b` 提交 SHA 的登记位置（`MANIFEST.txt`/`final/r08/candidate-manifest.txt`），并记录 G7 证据必须绑定的 staging 候选 commit 与 R0.8 任务书 SHA（`g7/staging-build.txt`、`g7/G7.md`）。§0.2:33 同步规定提交 SHA 只登记在 `MANIFEST.txt` 与 `final/r08/candidate-manifest.txt`，`P4a`/`P4b` 与 G7 staging 候选 commit 按此登记，并在 `g7/staging-build.txt`、`g7/G7.md` 记录同一候选 commit 与任务书 SHA；`final/r08/candidate-manifest.txt` 必填字段包含 `P4a`/`P4b` 提交 SHA。
- **结论：** 关闭。

### P2-3｜“配置与密钥副本只读”与 G7-4 保存配置重启回读的张力 —— 已闭合

- **核验位置：** R0.8:959，对照 :960、:969。
- **结果：** 已明确区分：生产侧配置/密钥仅以只读方式取得且不得回写；staging 派生配置另存于 staging 独立目录、可写，修改前后脱敏 diff 写入 `g7/config-path.txt`；密钥副本不进入证据/git，并按 `final/r08/cleanup.txt` 销毁。G7-4 的“保存 `parallel.seamless_switch: true` 后重启生效、回读”现落在 staging 派生配置上，语义无冲突。
- **结论：** 关闭。

### P2-4｜live SQLite 文件级复制的一致性方法 —— 已闭合

- **核验位置：** R0.8:959。
- **结果：** 已要求记录源/副本 SHA-256、执行命令与 `PRAGMA integrity_check` 输出；`integrity_check` 非 `ok` 或 WAL 边界不一致时必须重新生成，不得继续 G7；并保留 `VACUUM INTO` 或 SQLite `.backup` 生成快照的方式。相比上一轮，已补上“源/副本哈希 + WAL 边界校验 + 失败重生成”的机械处置，符合上一轮建议的加固底线。
- **结论：** 关闭。

### P2-5｜§13.3 指定 diff 文件列表漏 `internal/gateway/gateway.go` —— 已闭合

- **核验位置：** R0.8:920，对照 :1214。
- **结果：** §13.3 的 `git diff ... --` 指定文件列表已包含 `internal/gateway/gateway.go`，与 §20:1214 白名单中的注释改动范围一致。
- **结论：** 关闭。

---

## 二、门槛未降与 137 项具名测试

### 1. 门槛未降

- **G6：** 与 R0.7 对照，§15.3 仍为 7 轮 A/A（仅允许一次重跑）、7 轮正式交错对照、`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`、ns/op P50 相对差 ≤5%、B/op 中位差 ≤1%、allocs/op 中位相同、Mann–Whitney 精确检验 + Holm α=0.05；9 项跨版本 benchmark 与 3 项候选专属诊断 benchmark 未变；R0.8 仅新增 `g6/r08/` 全量重跑要求，未复用 R0.7 样本或放宽阈值。
- **G5：** §14 D-7 的三项阈值（goroutine ±4、185 MiB RSS 增量 ≤64 MiB、FD ±2）与 R0.7 一致；§11.8 十项判据未降低。
- **G4：** 具名测试存在性门禁由“等于冻结记录数”改为明确 `wc -l` 必须等于 `137`，并新增对 `TestMainWiresSeamlessSwitch`、`TestSeamlessSwitchConfigLoad` 的显式命中检查，属于收紧而非放宽。
- **配置范围：** `internal/api/web` 仍要求 diff 为空；`internal/config`、`config.example.yaml` 仅允许 §20 白名单与 `parallel.seamless_switch` 相关改动，且要求唯一新增用户可见键、默认 false、`Restart=true`、YAML tag 为 `seamless_switch`；未扩大至白名单外。DB Schema 与 `go.mod`/`go.sum` 仍要求无变化。
- **G7：** 新增 G7-evidence/G7-speed 拆分、`NOT_TRIGGERED`/`NOT_OBSERVED`/`INCONCLUSIVE` 规则、真实源池覆盖与隔离证明，均为新增门禁，未替代或降低 G5/G6 门槛。

### 2. 137 项具名测试保持

逐节计数与上一轮一致：

| 节 | 数量 |
|---|---:|
| §11.1 | 19 |
| §11.2 | 20 |
| §11.3 | 37 |
| §11.4 | 17 |
| §11.5 | 8 |
| §11.6 | 13 |
| §11.9 | 12 |
| §11.10 | 9 |
| §11.11 | 2 |
| **合计** | **137** |

- §13.1:903 明确 `wc -l g4/r08/named-expected.txt` 必须等于 `137`。
- §0.2:33、§10.3:580 均记录 R0.8 冻结计数为 `137`（R0.7 的 135 + §11.11 的 2）。
- 未发现具名测试删除或改名导致计数下降。

---

## 三、G7 授权、隔离与证据路径

- **授权边界：** §14.1:956 记载所有者于 2026-12-21 授权“staging + 真实源站”方案；§20:1209 将 G7 限定为隔离 staging（只读生产 DB/配置/密钥副本），仅对真实生产源池执行只读 `GET`/`HEAD` Range 探测与公开 Blob 冷流下载测速，不写生产库/生产凭据/真实源配置，不污染生产。§20:1210 仍禁止把生产默认值改为 true，并禁止把 G7 staging 结果当作生产全量验证。
- **隔离：** §14.1:958-959 要求独立数据目录与监听端口、启动前重写 data/cache/log/recovery/listen 等全部可写路径、不得以读写方式挂载生产目录、生产 DB 使用一致性快照、副本目录 `0700`/文件 `0600`、仓库外 scratch、G7 结束按 `final/r08/cleanup.txt` 销毁；§14.1:972 要求用 `/proc/<pid>/fd` 与 mountinfo 证明所有可写路径指向 staging，并明确不得用生产 `StartedAt` 代替“生产 DB 未被写入”的直接证明。
- **证据路径：** §17:1133-1136 的 `g7/` 清单已包含 `source-matrix.jsonl`、`switch-on-timeline.jsonl`、`switch-off-timeline.jsonl`、`digest-cache.txt`、`runtime-d7.txt`、`isolation-proof.txt`、`config-path.txt`、`rejection-cases.jsonl`、`fixture-cases.jsonl`、`redaction-check.txt`、`staging-build.txt`、`speed-pairs.jsonl`、`G7.md`；§17:1147 要求归档 G7-8 预登记与逐轮结果，并刷新 `MANIFEST.txt`/`SHA256SUMS`；§18:1172 将 G7-1..7 PASS 与 G7-8 PASS/NOT_DEMONSTRATED 纳入最终交付条件，且明确 `NOT_TRIGGERED`/`NOT_OBSERVED` 不得伪装为 PASS。
- **冻结/候选绑定：** §0.2:33、§10.3:580、§16.3:1071、§18:1170 已一致要求 `P4a`/`P4b` 与 G7 staging 候选 commit、任务书 SHA 在 `MANIFEST.txt`、`final/r08/candidate-manifest.txt`、`g7/staging-build.txt`、`g7/G7.md` 中绑定。

---

## 四、新矛盾检查

- **G7-6 与 §14 D-7：** 已统一为“全新实例/独立进程 + `VmHWM` 前后采样 + 基线另行采样”，不再存在同句冲突；后台干扰无法排除时强制 `INCONCLUSIVE`，与 D-7 的高水位语义一致。
- **配置只读 vs 配置保存：** 生产源副本只读、staging 派生配置可写的边界已写清，G7-4 重启回读可执行。
- **提交顺序：** §10.7、§10.8、§13.2、§16.3 均将 `P4a`/`P4b` 定位在版本 bump 之后，作为“bump 为最后代码提交”的唯一例外，并规定最终 G4/G5/G6/G7 在 `P4b` 后 HEAD 执行；未发现相互矛盾的提交顺序。
- **旧文本残留：** 上一轮指出的“不新增任何用户配置”“G0-G6”“R0.7 证据路径”等旧文本已按 R0.8 范围修订；未发现新的旧文本冲突。
- **轻微观察（不计 P2）：** §14.1:959 的 SQLite 快照仍以文件级复制为起点，而非直接从生产库执行在线 `.backup`；但已要求源/副本 SHA、WAL 边界校验、`integrity_check` 与失败重生成，作为 staging 副本的可复核加固已足够，不构成冻结阻断。

---

## 五、只读核验记录

- 读取：`docs/3.5.36-unattended-delivery-R0.8.md`（1250 行；SHA 按任务上下文 `23d73326f9858abee84e1deefb4dbe87119696e7e8d77eb7911a20b9e591a960`）。
- 读取：`docs/3.5.36-unattended-delivery-R0.7.md`（1199 行；SHA 按任务上下文 `42acb7dbd8a770057b240524caf2d13f10190833cf78ac9a0b48722fd47ed2d2`）。
- 读取：`docs/evidence/3.5.36/g1/review-taskbook-r08-b-r2.md`（185 行）。
- 仓库 HEAD（按任务上下文）：`b93de8099f5349f7259b9159696bfddb13543b98`。
- 本轮仅调用 `read_file`/`write_file`，未执行 shell、搜索、网络、测试或 git，未独立计算文件 SHA；SHA/HEAD 以任务上下文为准。

**最终结论：** R0.8 已关闭上一轮全部 P1/P2，门槛未降，137 项具名测试保持，G7 授权、隔离与证据路径完整，未发现新的阻断性矛盾。**PASS，可冻结。**
