# G1 任务书 R0.8 独立只读审核报告 · Reviewer B

## 审核结论

**VERDICT = CHANGES_REQUIRED**

- **P0 = 0；P1 = 7；P2 = 5。**
- **所审文件：** `docs/3.5.36-unattended-delivery-R0.8.md`
- **所审 SHA-256：** `72789c8e3c7a5cf29868863c13f59cd848240631a680cf032348d24b7dbb0367`（1241 行）
- **仓库 HEAD：** `cfa0b365f4427251750543443798b4c87a401ebc`
- **R0.7 原稿核验：** `docs/3.5.36-unattended-delivery-R0.7.md` SHA-256 实测为 `42acb7dbd8a770057b240524caf2d13f10190833cf78ac9a0b48722fd47ed2d2`，与要求一致；R0.7/R0.8 均无工作树改动。
- **方法：** 只读 `sha256sum`、`diff`、`grep`、`git status`、`git log`、`sed`、`wc`；未运行 Go 测试/构建，未访问网络或生产，未修改除本报告外任何文件。

**总体判断：** R0.8 对“新增唯一用户可见开关 + G7 隔离 staging 实测”的方向与外部授权边界本身是清楚的，§3.2 对新增配置键也写了明确例外；但 R0.8 是“扩大范围”的修订，**若干 R0.7 的门禁路径、G4 命令、证据清单和旧文本没有同步**，且新增 G7 的判据存在可直接导致“证据不完整仍记 PASS”、无法从真实源池获得拒绝样本、以及把生产配置副本误指向生产可写路径等风险。冻结前应修正。

---

## 一、P1 阻断项（冻结前必须修订）

### P1-1｜§13.1 具名测试提取仍指向 R0.7，机械门禁必然与 137 项冲突

- **位置：** `docs/3.5.36-unattended-delivery-R0.8.md:903`
- **证据：** 该行命令实际为：

  ```text
  grep -oE '^- `Test[A-Za-z0-9_]+`' docs/3.5.36-unattended-delivery-R0.7.md ... > g4/named-expected.txt
  ```

  同一行却写“冻结时点 137 个（R0.8）”，§0.2:33、§10.3:580、§11.11:870-874 也明确 R0.8 为 137 个。只读实跑统计：

  ```text
  R0.7 命中去重后 = 135
  R0.8 命中去重后 = 137
  ```

  因此按现文执行会生成 135 行 `g4/named-expected.txt`，与“等于冻结记录数（137）”矛盾；或者操作者为了让门禁通过而修改计数/忽略 `wc -l`，从而不再验证 `TestMainWiresSeamlessSwitch`、`TestSeamlessSwitchConfigLoad` 两项新增测试。另该命令输出仍写顶层 `g4/`，与 §0.2:34 的 `g4/r08/` 也不一致（见 P1-3）。
- **修改建议：** 将命令中的文件名改为 `docs/3.5.36-unattended-delivery-R0.8.md`（或统一用版本变量并在冻结记录中绑定），并增加对新增两名的显式断言，例如：

  ```text
  grep -Fx 'TestMainWiresSeamlessSwitch' g4/r08/named-expected.txt
  grep -Fx 'TestSeamlessSwitchConfigLoad' g4/r08/named-expected.txt
  ```

  同时将所有 `g4/...` 输出路径改为 `g4/r08/...`（或在 §13.1 开头加“R0.8 全部产物路径以 §0.2 第 7 条为准，下文 `g4/` 均指 `g4/r08/`”；但显式路径更不易误读）。

### P1-2｜§13.3 “配置/模板/UI diff 必须为空”与 R0.8 授权的开关改动直接矛盾

- **位置：** `docs/3.5.36-unattended-delivery-R0.8.md:920`，对照 `:667`、`:671`、`:923`、`:1205`
- **证据：**
  - `:920` 要求：`git diff <base>..HEAD --stat -- internal/config config.example.yaml internal/api/web` **必须为空**。
  - `:667` 明确授权并列出要改的 `internal/config/config.go`、`config.example.yaml`、`internal/config/docs.go`、`internal/api/config.go`、`internal/api/config_test.go`、`main.go:448`；`:671` 还要求 `internal/config/config_test.go`、`main_wiring_r4_test.go` 新增具名测试；`:1205` 的 R0.8 例外白名单也包含这些文件。
  - 工作区实际提交 `631de32` 已修改 `config.example.yaml`、`internal/config/config.go`、`internal/config/docs.go`、`internal/api/config.go` 等文件（只读 `git show --stat 631de32` 可证）。
- **风险：** 按现文 G4 配置门禁必红；若操作者删除或豁免该 diff 门禁，等于把“除 `parallel.seamless_switch` 外不得改配置/Schema/UI”的约束一起取消，属于无意放宽。
- **修改建议：** 将 §13.3 改为**白名单 + 精确差异**，例如：
  - 保留 `internal/api/web` diff 为空、`go.mod/go.sum` 为空、Schema 目录为空；
  - 允许 `internal/config/{config.go,docs.go,config_test.go}`、`config.example.yaml`、`internal/api/{config.go,config_test.go}`、`main.go`、`main_wiring_r4_test.go` 的 R0.8 例外；
  - 断言 diff 中只新增 `parallel.seamless_switch` 一个用户可见键，且 `config.example.yaml` 的值为 `false`、`internal/config/config.go` 的 YAML tag 为 `seamless_switch`、`internal/api/config.go` 的 `Restart` 标记为 `true`；
  - 在 G4 命令/测试里同时验证“默认值 false”覆盖配置层而不只覆盖 `Gateway.Options{}`（见 P2-5）。

### P1-3｜§0.2 声明的 R0.8 证据目录未传播到 G4/G5/G6 正文；§17 又漏 `final/r08/`

- **位置：** `docs/3.5.36-unattended-delivery-R0.8.md:34`、`:903-904`、`:911-914`、`:933`、`:986-989`、`:1015`、`:1025`、`:1123-1131`
- **证据：**
  - §0.2:34 规定：R0.8 的 G4/G5/G6/G7 证据写入 `g4/r08/`、`g5/r08/`、`g6/r08/`、`g7/`，最终复核写入 `final/r08/`；不覆盖 R0.7 证据。
  - 但 §13.1 仍要求写 `g4/named-expected.txt`、`g4/test-names.txt`、`g4/named-tests.log`；§13.2 仍写 `g4/versions.txt`、`g4/check-version.log`、`g4/static-binary.log`；§14:933 仍写 `g5/runtime-summary.md`；§15.1/§15.3/§15.4 全部仍绑定 `g6/r07/...`。这些顶层 `g4/`、`g5/` 和 `g6/r07/` 已有 R0.7 产物，照字面执行会发生覆盖或混写，违反“不覆盖 R0.7 证据”。
  - §17:1125-1127 已列出 `g6/r08/`、`g4/r08/`、`g5/r08/`，但 §17:1130-1131 的 `final/` 只有 `candidate-manifest.txt / final-verdict.md / cleanup.txt / review-final-delivery.md`，没有 §0.2:34 要求的 `final/r08/`。
- **修改建议：** 在 §13.1/§13.2/§14/§15 的 R0.8 执行段统一改为 `r08` 路径，或在 §0.2/§13 开头明确“R0.8 所有门禁产物一律落 `r08/`，正文历史路径仅作方法说明”。§17 的 `final/` 增补 `r08/`（至少包含 `candidate-manifest.txt`、`final-verdict.md`、`review-final-delivery.md`、`cleanup.txt`），并写明与 R0.7 `final/` 文件的保留关系。

### P1-4｜G6 的 R0.8 重跑没有新的 G6 冻结记录与路径绑定

- **位置：** `docs/3.5.36-unattended-delivery-R0.8.md:986-989`、`:1015`、`:1025`、`:1125`、`:1241`
- **证据：**
  - R0.8 结论 `:1241` 要求“G4/G5/G6 在含该开关的最终候选 HEAD 上重跑”，§17:1125 也加入 `g6/r08/（R0.8 重跑：与 r07 同结构）`。
  - 但 §15.1/§15.3/§15.4 的冻结记录、fixture、A/A、诊断预算路径全部仍写 `g6/r07/PLAN-G6-FREEZE-R0.7.txt`、`g6/r07/...`；全文没有 `g6/r08/PLAN-G6-FREEZE-R0.8.txt` 的强制要求，也没有 R0.8 采样前必须重新冻结、不得复用 R0.7 样本/结论的文字。新增配置开关、接线测试和代码提交会改变最终候选 HEAD，直接沿用 R0.7 的二进制/冻结记录会失去 SHA 绑定。
- **修改建议：** 增加与 R0.7 §15.1 同等强度的 R0.8 条款：
  - 规定 `g6/r08/PLAN-G6-FREEZE-R0.8.txt` 必须在采样前写入，绑定 R0.8 任务书 SHA、最终候选 commit、fixture 文件 SHA、runner 的 `TMPDIR=/dev/shm`/`GOTOOLCHAIN`/`GOFLAGS` 回显与 `df` 峰值；
  - 明确 R0.8 必须从零跑满 7 轮 A/A（含允许一次重跑）和正式对照，不得复用 R0.7 样本；
  - 诊断绝对预算继续逐字沿用 `g6/PLAN-G6-FREEZE.txt`（R0.6）第 41–45 行三条上界，不因 R0.8 重跑重新标定；
  - §15.1/§15.4 的 R0.8 引用指 `g6/r08/...`，R0.7 文件只读保留。

### P1-5｜§16.3 提交/回滚清单缺少 R0.8 新增的开关与测试提交，实际 HEAD 已有独立提交

- **位置：** `docs/3.5.36-unattended-delivery-R0.8.md:1065-1075`、`:1076-1077`、`:667-671`，对照 `git log --oneline -4`
- **证据：**
  - 任务上下文与仓库只读 `git log` 显示，R0.8 实际引入了 `631de32 feat(config): 增加「无感换源」开关（parallel.seamless_switch）` 与 `f15df56 test(config): 无感换源开关装配接线与 YAML 解析具名测试`。
  - §10.8:667-671 要求把这些接线与测试纳入交付，但 §10.8:668 仍写“P4 是启用门禁阶段，不产生独立提交”，§16.3 的 7 个提交只列 `P0/P1a/P1b/P2/P3/G6F/bump`，没有上述两个提交。§13.1:907 的回滚演练要求“对 §16.3 列出的每个提交各自 revert”，因此这两个提交不会进入回滚演练、不会进入最终 manifest 的提交 SHA 绑定，且 §10.8 的“无独立提交”说法与实际分支历史直接矛盾。
- **修改建议：** 二选一并写清：
  - 若保留独立提交：在 §16.3 增加 `P4a 配置开关`（`631de32` 对应改动）与 `P4b 接线/配置具名测试`（`f15df56` 对应改动）两个回滚点，更新 §13.1 回滚演练与 `final/candidate-manifest.txt` 的提交 SHA 列表，并修正 §10.8“不产生独立提交”；
  - 若坚持并入现有提交：明确要求将这些改动 squash 进 `P3`（或指定提交）并更新提交清单/冻结记录，不能一边保留独立提交一边不在清单中出现。

### P1-6｜G7 隔离/凭据/生产保护缺少可执行约束，且“实测 base URL”与禁止泄露签名参数冲突

- **位置：** `docs/3.5.36-unattended-delivery-R0.8.md:958-961`、`:965`、`:971`、`:1138`、`:1141`、`:1200`
- **证据与风险：**
  1. `:958` 要求“仅从生产只读复制 DB、配置与密钥的副本”，`:959` 要求 staging 通过 `parallel.seamless_switch: true` 启动。复制来的配置可能仍包含生产数据目录、DB 路径、缓存/日志/恢复目录或监听地址；任务书只写了“隔离数据目录/端口/容器”和 G7-7 事后记录，**没有要求启动前重写所有可写路径并校验 staging 进程未引用生产路径**。按字面执行存在 staging 把缓存、DB、恢复文件写回生产目录的风险（即使数据库文件是副本，配置路径未重写仍可能写生产）。
  2. 对生产 SQLite 直接 `cp`（尤其带 WAL/SHM 时）可能拷贝不一致快照；任务书未指定一致性备份方法、完整性校验和副本销毁。
  3. `:965` G7-1 要求逐源记录“实测 base URL”，§11.7:813 要求“绑定实际地址”，而 `:960` 与 §17:1141 又禁止输出签名 query、凭据、认证头、真实签名 URL。若真实源 base URL 含 userinfo、token 或签名 query，照 G7-1 记录即泄露凭据，条款之间没有给出脱敏格式。
  4. `:971` G7-7 用生产 `docker inspect` 的 `StartedAt/镜像/挂载不变` 证明“生产 DB/配置/容器未被写入”。`StartedAt` 只能证明容器未重启，不能证明生产 DB 未被 staging 写入（生产自身流量也会写 DB）；该证明不足以替代“staging 未打开/写入生产路径”的直接证据。
- **修改建议：**
  - 明确 staging 使用独立容器/网络命名空间/端口，启动命令、配置路径、挂载表和 `/proc/<pid>/fd`/`mountinfo` 必须显示全部可写路径指向 staging；生产目录不得以读写方式挂载，建议先重写配置中的 DB/cache/log/recovery/data/listen 字段并记录脱敏 diff。
  - 生产 DB 副本须用只读一致性方式（如 SQLite online backup / `VACUUM INTO` 等）生成，记录命令与 `PRAGMA integrity_check`；副本、配置副本与密钥副本只放仓库外临时目录，权限 `0700/0600`，不进入 `docs/evidence/`、git 或 scratch 长期目录，并在 G7 结束后清理（`final/cleanup.txt` 记录）。
  - 将“实测 base URL”改为“脱敏地址”：至少移除 `userinfo`/query/fragment，只保留协议、主机、端口、去参数化的路径模板；对可能敏感路径用稳定哈希并在 `G7.md` 记录映射规则。写盘后做凭据/签名参数扫描，而不是只写一句“未泄露”。
  - 将 G7-7 改为“证明 staging 未打开/写入生产文件、DB、配置和容器（启动配置/挂载/打开文件/端口核对）+ 生产容器 `StartedAt`/镜像/挂载保持”，不要用 `StartedAt` 代替 DB 未被写入的证明。

### P1-7｜G7 判定谓词有空洞：未接管/无拒绝样本/未提速时仍可能“全部 PASS”，且不可机械复核

- **位置：** `docs/3.5.36-unattended-delivery-R0.8.md:963`、`:966-972`、`:1163`
- **证据：**
  - `:963` 写“G7-1..G7-8，全部 PASS 才记 G7 PASS”；但 `:966` G7-2 又允许“如实记录未发生接管及原因”，`:972` G7-8 允许记“实际提速 NOT_DEMONSTRATED”，§18:1163 又写“G7-1..G7-8 全部 PASS **或**按契约如实记录「实际提速 NOT_DEMONSTRATED」”。三处对“G7 PASS”的定义不一致。
  - 若真实源池没有合格目标或未发生任何接管，按 G7-2 的兜底仍可把“未发生接管”当作 G7-2 通过，从而在没有验证开关打开后的 A1 接管路径的情况下宣称 G7 PASS；这与 R0.8 要求“验证开关打开后的真实行为”冲突。
  - `:969` G7-5 要求对“RangeCap != 1、无/重复/不匹配 digest、低于速度门槛、目标取消/超时”等样本逐类确认；真实生产源池不保证同时存在所有这些样本，也没有写“允许 staging 本地受控故障 fixture 补足”或“未观测时不得判 PASS”的规则，操作者只能伪造样本或把缺失当通过。
  - `:972` G7-8 的“重复实测证明端到端下载耗时/速率较关闭开关或基线改善”没有规定重复次数、配对/交错方式、冷热缓存控制、耗时还是速率、改善阈值或不得退化的上界，单次偶然较快即可被写成 PASS。
  - `:967` G7-3 的“行为与 3.5.35 一致”也没有可观测判据（无 A1 探测/无 `KindHandover` 租约/无 handover 日志或指标、字节校验、旧源指标），单看客户端下载无法证明“未触发 A1”。
- **修改建议：** 把 G7 拆成两个独立结论并写明允许值：
  1. **G7-evidence/mechanism（staging 行为）**：G7-1..G7-7 每项列出可机械检查的 PASS 条件与所需证据文件名；G7-2 若未观测到接管，记 `NOT_TRIGGERED`（不能记 PASS），只能说明该 staging 样本未覆盖接管路径，不得替代 G5 的机制 PASS。
  2. **G7-speed（实际提速）**：`PASS` 仅当预先登记的 N 次配对/交错实测（同一公开 Blob、同一源、相同冷热状态、记录客户端总字节与耗时）满足预先写明的改善阈值且无显著退化；否则 `NOT_DEMONSTRATED`，不得写 PASS。
  3. G7-5 明确：真实源池中自然不存在的失败类可用**staging 内受控 fixture**构造并单独标记为 `fixture`，或记 `NOT_OBSERVED`；两类都不得伪装成真实源样本；G7 只有在声明“真实源矩阵 + 允许的 staging fixture 类”覆盖完整时才可记 PASS。
  4. §18:1163 同步改为“G7-evidence 全部满足且 G7-speed 为 PASS 或如实 NOT_DEMONSTRATED”，避免“全部 PASS”与 NOT_DEMONSTRATED 二义。

---

## 二、P2 修改项（不阻断但应同批收敛）

### P2-1｜残留与 R0.8 决定矛盾的旧文本

- **位置与证据：**
  - `:659`（§10.7 P3）仍写“不新增用户配置、数据库字段、指标高基数标签”，与 §3.2:166、§10.8:667 明确新增唯一用户配置 `parallel.seamless_switch` 矛盾。
  - `:8` 与 `:1190` 仍写“内部阶段（G0–G6）”，而 §0.3:50 已新增 G7；内部阶段应为 G0–G7（或明确 G7 属所有者有限授权的外部实测阶段，避免把 G7 当默认内部阶段）。
  - `:579` 仍写“本任务书 R0.7（前身 R0.6/R0.5…）由两名独立 Reviewer 审核”，R0.8 修订本身尚未说明需由独立 Reviewer 审核；`:544` 仍写“本 R0.7：`PLAN-FREEZE-R0.7.txt`”，R0.8 冻结记录应为 R0.8。
  - `:33` 冻结记录仍先写“R0.7 写 PLAN-FREEZE-R0.7.txt”再在 `:34` 插第 7 条写 R0.8，编号顺序与对象不稳定。
- **建议：** 将 `:659` 改为“不新增其他用户配置（R0.8 唯一例外为 `parallel.seamless_switch`，见 §10.8）”；`:8/:1190` 改为 G0–G7 并说明 G7 的授权边界；`:579` 补 R0.8 双复核要求；`:544`/`:33-34` 统一为 R0.8 记录路径并按 1–7 顺序编号。

### P2-2｜§17 证据树与最终 manifest 字段仍缺 R0.8 开关/G7 细节

- **位置：** `docs/3.5.36-unattended-delivery-R0.8.md:1126-1131`、`:1137-1138`
- **证据：**
  - `g7/` 清单列了 `source-matrix.jsonl`、`switch-on/off-timeline.jsonl`、`digest-cache.txt`、`runtime-d7.txt`、`isolation-proof.txt`、`rejection-cases.jsonl`、`G7.md`，但没有 G7-4 的配置路径/重启回读证据文件，也没有 secret 扫描/脱敏记录文件；G7-5 若允许 fixture 也没有 fixture 证据文件。若都塞入 `G7.md` 应明确要求其包含哪些小节。
  - `:1137` `final/candidate-manifest.txt` 必填字段只有 `ZeroStallBlobHandoverEnabled` 默认值，未记录 R0.8 用户配置 `parallel.seamless_switch` 默认值、配置/接线提交 SHA、以及 R0.8 任务书 SHA（仍应绑定新任务书 SHA）；与 §18 第 15 条要求回读 `parallel.seamless_switch` 默认 false 不对称。
- **建议：** 在 §17 增加 `g7/config-path.txt`（或规定 `G7.md` 的强制小节）与 `g7/redaction-check.txt`；`final/r08/candidate-manifest.txt`（或明确更新路径）增加 `parallel.seamless_switch` 默认 false、`631de32`/接线测试提交 SHA、G7 证据目录哈希、R0.8 任务书 SHA。

### P2-3｜G7 测量细节不足以复核数值

- **位置：** `:965`、`:970`、`:972`
- **证据：** G7-1 的“冷流速率（MiB/s）”没有定义测速对象大小、Range 起点、是否缓存命中、连接复用、TTFB/正文吞吐划分、单次还是中位数；G7-6 直接沿用 §14 D-7 的 185 MiB/4 并发探针 RSS 阈值到 staging 实机进程，而 staging 可能有后台调度/健康检查，未定义空载基线取样窗口；G7-8 的“重复实测”没有次数与配对规则。
- **建议：** 明确 G7-1 每个源使用固定大小（如 Range 前 N MiB）冷流 GET、记录 HTTP 状态、TTFB、总耗时、正文速率、是否复用连接及至少 3 次中位数；G7-8 采用与 G6 类似的预定 N 次配对/交错并给出改善阈值；G7-6 写明 staging 进程采样前 quiesce/稳定基线、采样点与阈值适用条件，不满足时记 `INCONCLUSIVE` 而非硬套 D-7。

### P2-4｜§10.3 与冻结记录内容未绑定 R0.8 开关和 G7 证据

- **位置：** `:580`
- **证据：** §10.3 冻结记录只列“任务书 SHA、基线 commit、版本常量、Go 工具链、关键文件 blob SHA、外部边界与 G7 授权范围、D-1 理由、具名测试 137、G6 环境”；未要求记录 R0.8 新增配置键的唯一性/默认 false/允许文件白名单及 631de32、f15df56 的绑定。后续 G7 证据还要绑定 staging 候选 commit，当前没有说明在哪个证据中记录。
- **建议：** 在冻结记录或 `g1/PLAN-FREEZE-R0.8.txt` 增加：R0.8 授权开关与文件范围、默认 false、唯一用户可见入口、配置/接线提交 SHA、G7 隔离授权与 staging 证据 SHA 绑定要求。

### P2-5｜G4 开关默认值命令只覆盖 Go 字面量，未覆盖配置层默认值

- **位置：** `:904`、`:923`
- **证据：** `:904` 只 grep `ZeroStallBlobHandoverEnabled ... true`（非 `_test.go`），`TestZeroStallBlobHandoverDisabledByDefault` 只断言零值 `Gateway.Options{}`；若 `config.example.yaml` 或配置默认生成器把 `parallel.seamless_switch` 默认设为 true、或 UI schema 的默认值被写成 true，该命令不会发现（虽然 `TestSeamlessSwitchConfigLoad` 和 G7-4 可能捕获，但 G4 静态门禁本身没有闭合）。§13.3:923 只有文字“不得默认 true”，没有命令/断言。
- **建议：** 在 §13.1/§13.3 增加机械检查：`config.Default()`（或实际默认加载）的 `Parallel.SeamlessSwitch == false`、`config.example.yaml` 中 `seamless_switch: false`、`internal/api/config.go` 的 cfgSchema 项 `Restart`/默认展示与 §10.8 一致、全局 grep `seamless_switch: true` 不出现在默认配置/模板；并保留新增两具名测试。

---

## 三、逐项核对结论（任务要求项）

| 核对项 | 结果 | 说明 |
|---|---|---|
| G7 验收判据可机械复核 | **不通过（P1-7、P2-3）** | 未接管仍可记 PASS；G7-5 拒绝样本不可保证；G7-8 无 N/配对/阈值；G7-3/G7-4 缺可观测判据 |
| G7 是否引导泄露凭据/写生产 | **存在风险（P1-6）** | 配置副本路径未要求重写并验证；base URL 与禁止签名 query 冲突；生产 DB 直接复制一致性与证明方式不足 |
| G4/G5/G6 门禁是否被无意放宽 | **是（P1-1/P1-2/P1-3/P1-4/P1-5）** | 具名测试命令仍取 R0.7；配置 diff 门禁与授权冲突；r08 路径未同步；G6 无 R0.8 冻结记录；新提交不在回滚清单 |
| §17 与 §0.2 是否一致 | **不一致（P1-3、P2-2）** | §0.2 要求 `final/r08/`、§17 未列；G7 配置路径证据、secret 脱敏证据未列；部分 G4/G5/G6 正文仍指顶层/`r07` |
| §3.2/§10.8/§13.3 开关例外是否严谨 | **部分不通过（P1-2、P2-1、P2-5）** | §3.2 例外明确；§10.8 与 §20 白名单基本齐全，但 §13.3 diff 门禁矛盾，§10.7 仍残留“不新增用户配置”，默认值 G4 命令不覆盖配置层 |
| 残留旧文本矛盾 | **有（P2-1、P1-4、P1-5）** | P3 不新增用户配置；G0–G6 漏 G7；R0.7 审核/冻结文本；G6 全节仍是 R0.7；§16.3 漏新提交 |
| R0.8 历史 NOT_VERIFIED 文本 | **基本已正确限定** | §2.5、§11.7、§19 的 69/54/88/638 及“开关打开后行为”均明确为 G0 历史/说明，G7 后以 `g7/` 为准；无需回改 R0.7/G0 证据 |

---

## 四、所审对象绑定与只读核验记录

```text
$ git rev-parse HEAD
cfa0b365f4427251750543443798b4c87a401ebc

$ sha256sum docs/3.5.36-unattended-delivery-R0.7.md docs/3.5.36-unattended-delivery-R0.8.md
42acb7dbd8a770057b240524caf2d13f10190833cf78ac9a0b48722fd47ed2d2  docs/3.5.36-unattended-delivery-R0.7.md
72789c8e3c7a5cf29868863c13f59cd848240631a680cf032348d24b7dbb0367  docs/3.5.36-unattended-delivery-R0.8.md

$ wc -l docs/3.5.36-unattended-delivery-R0.8.md
1241 docs/3.5.36-unattended-delivery-R0.8.md

$ diff -u R0.7 R0.8 | grep -c '^@@'
19

$ grep -oE '^- `Test[A-Za-z0-9_]+`' R0.7 | sed -E ... | sort -u | wc -l
135
$ grep -oE '^- `Test[A-Za-z0-9_]+`' R0.8 | sed -E ... | sort -u | wc -l
137

$ git status --porcelain -- R0.7.md R0.8.md
（空输出；两文件均已跟踪且字节稳定）
```

**特别说明：** 本报告未对 R0.8 的实现代码作质量判断，也未运行测试/构建；上表仅评价任务书文本、门禁与证据契约。若主控在修订 R0.8 时采纳 P1-1～P1-7，请另起 R0.9 或按 §0.2 冻结前修订流程更新 R0.8，保持 R0.7/R0.8 原稿字节与既有 R0.7 证据不覆盖。
