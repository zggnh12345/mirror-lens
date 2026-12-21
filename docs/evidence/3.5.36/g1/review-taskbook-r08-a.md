# G1 任务书 R0.8 独立审核报告（Reviewer A 最终轮）

## 审核结论

**VERDICT = PASS**

- **P0 = 0；P1 = 0；P2 = 0。**
- **所审文件：** `docs/3.5.36-unattended-delivery-R0.8.md`（1250 行）
- **所审 R0.8 SHA-256：** `23d73326f9858abee84e1deefb4dbe87119696e7e8d77eb7911a20b9e591a960`（按任务上下文提供值；本轮仅调用 `read_file`/`write_file`，未执行哈希命令）
- **仓库 HEAD：** `b93de8099f5349f7259b9159696bfddb13543b98`（按任务上下文提供值）
- **R0.7 原稿 SHA-256：** `42acb7dbd8a770057b240524caf2d13f10190833cf78ac9a0b48722fd47ed2d2`（按任务上下文，保持不变）
- **复核范围：** 只读 R0.8、R0.7 与 `docs/evidence/3.5.36/g1/review-taskbook-r08-b-r2.md`；未运行 Go 测试/构建，未执行网络、生产访问或修改本报告外任何文件。

**总体判断：** 上一轮 Reviewer B r2 指出的 1 项 P1（G7-6 RSS 测量自相矛盾）已实质修复，5 项 P2 均已闭合。修订未降低任何既有门槛、统计口径、benchmark 列表或验收范围；未发现新的自相矛盾或阻断项。G7 的授权、隔离、清理和证据路径完整，137 项具名测试保持不变。

---

## 一、上一轮 P1 / P2 逐条核验

### P1-1｜§14.1 G7-6 RSS 测量方法自相矛盾 —— 已闭合

- **位置：** R0.8:971，对照 §14:933。
- **核验结果：**
  - 已明确改为“RSS/FD 必须用**为单次场景全新启动的 staging 实例**测量（§14 D-7 口径），不得复用同一次长生命周期实例的 `VmHWM` 前后差值”，删除了此前“同一 staging 进程 before/after”与“禁止同一长生命周期进程差值”之间的冲突表述。
  - 流程固定为：新实例冷启动 → 空载 60s 读取 `/proc/<pid>/status` 的 `VmHWM` 为 before → 执行单个 185 MiB/真实 Blob 场景 → 结束 2s 后读取 after → 增量 = after − before；另用全新空载实例同法采样作为基线。
  - 保留 FD 在场景前后用 `/proc/<pid>/fd` 计数，阈值仍为 FD 回到基线 ±2、RSS 增量 ≤64 MiB；实例非全新或后台健康探测/Janitor 干扰无法排除时记 `INCONCLUSIVE`，不得硬套 PASS。
  - 明确 goroutine 以 G5 进程内 `runtime.NumGoroutine()` 为机制证据，G7 只记录 FD 与 RSS；命令、pid、before/after 原值、增量与判定写入 `g7/runtime-d7.txt`。
- **结论：** 关闭；测量方法现可机械复核，且与 §14 D-7 独立子进程口径一致。

### P2-1｜G7-8 提速配对缺少独立证据路径与预登记落盘要求 —— 已闭合

- **位置：** R0.8:973、:1133-1136、:1147。
- **核验结果：**
  - §14.1 G7-8 已明确“预登记与逐轮结果写 `g7/speed-pairs.jsonl`，汇总写 `g7/G7.md` 的 G7-8 小节”。
  - §17 `g7/` 清单已列入 `speed-pairs.jsonl` 与 `G7.md`。
  - §17 的 G7 动作已明确“G7-8 预登记与逐轮结果写 `g7/speed-pairs.jsonl`”。
- **结论：** 关闭；证据落点与预登记要求已完整。

### P2-2｜冻结记录与 staging 候选 commit / P4a、P4b 提交 SHA 绑定不完整 —— 已闭合

- **位置：** R0.8:33、:580、:1146。
- **核验结果：**
  - §0.2:33 已明确：提交 SHA 登记在 `docs/evidence/3.5.36/MANIFEST.txt` 与 `final/r08/candidate-manifest.txt`；`P4a`/`P4b` 提交 SHA 与 G7 staging 候选 commit 按此登记，并在 `g7/staging-build.txt`、`g7/G7.md` 记录同一候选 commit 与 R0.8 任务书 SHA。
  - §10.3:580 已把 `P4a`/`P4b` 提交 SHA 的登记位置，以及 G7 证据必须绑定的 staging 候选 commit、R0.8 任务书 SHA 写入冻结记录要求。
  - §17:1146 的 `final/r08/candidate-manifest.txt` 必填字段已包含候选 commit SHA（P4b 后最终 HEAD）、R0.8 任务书 SHA-256、`P4a`/`P4b` 提交 SHA 与 G7 证据目录摘要 SHA-256。
- **结论：** 关闭；冻结记录、最终 manifest 与 G7 证据之间的 SHA/commit 绑定链完整。

### P2-3｜“生产配置/密钥只读副本”与 G7-4 保存配置、重启回读的措辞张力 —— 已闭合

- **位置：** R0.8:959、:960、:969。
- **核验结果：**
  - §14.1:959 已区分“生产侧配置/密钥仅以只读方式取得且不得回写”与“staging 派生配置另存于 staging 独立目录、可写，修改前后脱敏 diff 写入 `g7/config-path.txt`”。
  - 保留“密钥副本不进入证据/git”“副本目录 0700、文件 0600、仓库外 scratch、不进入 docs/evidence 或 git、G7 结束按 `final/r08/cleanup.txt` 销毁”。
  - §14.1:960 的开关 true/false 两份配置及独立 DB 快照/冷缓存目录要求，与上述可写派生配置语义一致。
- **结论：** 关闭；不再存在只读副本无法执行 G7-4 保存/重启/回读的冲突。

### P2-4｜生产 SQLite 副本文件级复制的一致性方法 —— 已闭合

- **位置：** R0.8:959。
- **核验结果：**
  - 已保留“使用 SQLite 一致性快照”的目标，并补充记录源/副本 SHA-256、命令与 `PRAGMA integrity_check` 输出。
  - 已明确 `integrity_check` 非 `ok` 或 WAL 边界不一致时重新生成，不得继续 G7；仍允许只读复制后对副本执行 `VACUUM INTO`（或 SQLite `.backup`）生成快照。
  - 该写法落实了上一轮“复制方案至少校验源/副本哈希与 WAL 边界，不一致即重试/中止”的加固要求，同时保留 `integrity_check = ok` 硬门禁。
- **结论：** 关闭；P2 级一致性风险已收敛为可复核的哈希/WAL 边界/完整性检查门禁。

### P2-5｜§13.3 指定 diff 文件列表漏 `internal/gateway/gateway.go` —— 已闭合

- **位置：** R0.8:920，对照 :1214 白名单。
- **核验结果：** §13.3 的指定 diff 命令已包含 `internal/gateway/gateway.go`，与 §20 白名单中的该文件注释改动对应；结果写入 `g4/r08/diffs.log`。
- **结论：** 关闭。

---

## 二、门槛、范围与新增矛盾检查

1. **未降低既有门槛：**
   - R0.8 保留了 R0.7 的 G5 §11.8 十项判据、D-7 运行期阈值、G6 固定 benchmark 列表、7 轮交错 A/A、Mann–Whitney + Holm 统计口径及 §15.3 数值门槛。
   - `ZeroStallBlobHandoverEnabled` 与 `parallel.seamless_switch` 默认值仍为 false；生产部署、默认改 true、push/tag/Release/镜像发布/合并 main 仍属外部授权边界。
   - R0.8 仅按所有者决定新增唯一用户可见配置键与 §14.1 G7 隔离 staging 真实源池验收，属于增加验证要求而非放宽门槛。

2. **未发现新矛盾：**
   - G7-6 旧自相矛盾已清除，新文本前后一致，且与 §14 D-7 的独立子进程 RSS 采样口径一致。
   - 配置只读/可写、SQLite 快照、P4a/P4b 与 staging commit 的登记位置均有明确区分。
   - R0.7 原稿与历史证据保留不覆盖；R0.8 产物路径统一为 `g4/r08/`、`g5/r08/`、`g6/r08/`、`g7/`、`final/r08/`。

3. **具名测试保持 137 项：**
   - 逐节计数：§11.1=19、§11.2=20、§11.3=37、§11.4=17、§11.5=8、§11.6=13、§11.9=12、§11.10=9、§11.11=2，合计 `19+20+37+17+8+13+12+9+2 = 137`。
   - §11.11 两项 `TestMainWiresSeamlessSwitch`、`TestSeamlessSwitchConfigLoad` 均已列名；§13.1:903 的提取命令指向 R0.8 本文件，并要求 `wc -l` 等于 137，且对上述两项做 `grep -Fx` 命中校验。
   - §10.8、§13.1、§16.3 的 P4a/P4b 提交拆分、回滚配对与最终 HEAD 门禁要求一致。

4. **G7 授权、隔离与证据路径：**
   - **授权边界：** §14.1:958-962 与 §20:1209 明确仅限隔离 staging（只读生产 DB/配置/密钥副本），对真实生产源池做只读 GET/HEAD Range 探测与公开 Blob 冷流下载测速；不写生产库/凭据/真实源配置，不 push/tag/Release/部署生产/改默认 true。
   - **隔离：** 独立数据目录与监听端口、重写全部可写路径、脱敏 diff、不得以读写方式挂载生产目录、生产容器 `StartedAt`/镜像/挂载不变、`/proc/<pid>/fd` 与 mountinfo 核对、清理按 `final/r08/cleanup.txt` 执行。
   - **脱敏与清理：** 地址移除 userinfo/query/fragment，疑似签名路径稳定哈希并附映射规则；写入后做凭据/签名扫描并记 `g7/redaction-check.txt`；密钥副本不进入证据/git。
   - **证据路径：** §17 `g7/` 清单覆盖 `source-matrix.jsonl`、`switch-on-timeline.jsonl`、`switch-off-timeline.jsonl`、`digest-cache.txt`、`runtime-d7.txt`、`isolation-proof.txt`、`config-path.txt`、`rejection-cases.jsonl`、`fixture-cases.jsonl`、`redaction-check.txt`、`staging-build.txt`、`speed-pairs.jsonl`、`G7.md`；与 §14.1 的 G7-1..G7-8 及 §17:1147 动作相符。

---

## 三、核验限制

- 本轮受工具限制只调用 `read_file`/`write_file`，未执行 shell、搜索、网络、测试、构建或 git 命令；因此未独立计算文件 SHA，SHA/HEAD 以任务上下文提供值及所读文件内容为准。
- 未自行验证 `g7/`、`final/r08/` 实产文件（当前 scratch 仓库中尚未生成最终候选清单/交付证据）；本报告仅确认 R0.8 任务书对这些证据与路径的要求完整、自洽。

---

**最终结论：** R0.8 最终修订稿已闭合上一轮全部 1 项 P1 与 5 项 P2，137 项具名测试保持，门槛未降低，G7 授权/隔离/证据路径完整，未引入新矛盾。**VERDICT = PASS。**
