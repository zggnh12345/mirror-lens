# G4 正式门禁报告 — Mirror Lens 3.5.28 冻结候选（独立 Reviewer）

- 报告版本：FORMAL-1（2026-12-09）
- 审查者身份：未参与实施的独立 Reviewer；全部结论以本人亲手命令、原始日志与代码/文档阅读为准。
- 被测树：`/opt/data/cache/scratch/ml3528-delivery-candidate-r2`
- G0 基线树：`/opt/data/cache/scratch/ml3528-g0-baseline`（detached worktree）
- 输出目录：`/opt/data/cache/scratch/ml3528-g4-formal-20261209/`（`candidate/`、`baseline/`）
- 边界：只读复核；未修改任何 git 跟踪文件；未 commit/push/tag/release/deploy；未接触生产容器/DB/DNS/路由；未读凭据。

## 0. 裁定

**G4 = `G4_PASS`（正式 G4，可重绑）。**

- 冻结候选在最终代码 SHA `3afcb2f` 上通过 §10.4 全部命令；与 G0 基线 `a5be2d4` 逐项对照无「基线没有的新失败」。
- 首次全仓 race 出现一次 `TestDockerCandidateLatency` 的 P99 计时门禁超阈（环境负载抖动），同环境单独重跑与全仓 race 重跑均 PASS；该失败非代码回归、非新增确定性失败（详见 §3.2）。
- 同意按 §26.7 将 G4 重绑到最终代码 SHA `3afcb2f`；G3 以本次独立全仓 test/race 作为全范围证据登记重绑后，可进入发布授权阶段。本报告不构成发布/合并/Tag 授权。

## 1. 身份与冻结核对

| 项 | 实测值 |
|---|---|
| 候选文档 HEAD | `c5bc4601228c08dc7150c4a9b9f8b324cbcfe774` |
| 候选代码 SHA（冻结目标） | `3afcb2ff3d60923297bfaa4103b4adad0ee48926` |
| `git diff 3afcb2f..HEAD` | 仅 3 个 docs 文件（endpoint/README.md、g2/G2-FINDINGS-MATRIX.md、g2/G2-LEDGER.md）；**非 docs 差异 0**，代码等价确认 |
| 候选工作树（入场 / 终检） | `git status --porcelain` 均为 0 项，干净 |
| G0 基线 HEAD | `a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8` |
| G0 基线工作树（入场 / 终检） | 0 项，干净 |
| 工具链 | `GOROOT=/opt/data/cache/scratch/ml3528-followup-20261209/toolchain/go`，`GOTOOLCHAIN=local`，`GOPATH=/opt/data/cache/scratch/g0-gopath`，`GOCACHE=/opt/data/cache/scratch/g0-gocache`，`TMPDIR=/tmp`，go1.27.3 linux/amd64；build/vet/test `CGO_ENABLED=0`，race `CGO_ENABLED=1` |

> 说明：候选 HEAD 是 docs-only 提交 `c5bc460`（修复 G1 事后终审的 DOC-01/DOC-02 并冻结），其代码树与 `3afcb2f` 逐字节等价；因此日志中 HEAD 记为 `c5bc460`，绑定代码 SHA 为 `3afcb2f`。

## 2. 命令、退出码与原始日志

统一 runner：`/opt/data/cache/scratch/ml3528-g4-formal-20261209/run_gate.sh`；每份 `.log` 内含 CMD/CWD/HEAD/工作树项数/起止时间/GO 版本/RC。

### 2.1 候选树（candidate/）

| # | 命令 | rc | 结果 | 日志（SHA-256 前缀） |
|---|---|---|---|---|
| 01 | `gofmt -l .` | 0 | 输出空 | `candidate/01-gofmt.log`（829c18c9…） |
| 02 | `CGO_ENABLED=0 go build ./...` | 0 | 通过 | `candidate/02-build.log`（241679ce…） |
| 03 | `CGO_ENABLED=0 go vet ./...` | 0 | 通过 | `candidate/03-vet.log`（689c13a1…） |
| 04 | `CGO_ENABLED=0 go test ./... -count=1 -timeout=90m` | 0 | 36 ok / 0 FAIL（120s） | `candidate/04-test.log`（6da28cfe…） |
| 05 | `CGO_ENABLED=1 go test -race ./... -count=1 -timeout=120m` | **1** | 35 ok / 1 FAIL：`TestDockerCandidateLatency` P99 263.79ms > 250ms 门禁（328s） | `candidate/05-race.log`（8ef5a55d…） |
| 06 | 6 项 UI 修复相关具名测试（见 §4） | 0 | 6 PASS / 0 FAIL | `candidate/06-ui-named-tests.log`（304a48c0…） |
| 07 | `TestDockerCandidateLatency` 单独 race 复跑 | 0 | PASS，P99 123.63ms | `candidate/07-perf-rerun.log`（eb97d10d…） |
| 08 | 全仓 race 重跑（同 05 命令） | **0** | 36 ok / 0 FAIL（318s） | `candidate/08-race-rerun.log`（4654e9f0…） |

退出码文件：`candidate/{01-gofmt,02-build,03-vet,04-test,05-race,06-ui-named-tests,07-perf-rerun,08-race-rerun}.rc`。

### 2.2 G0 基线树（baseline/）

| # | 命令 | rc | 结果 | 日志（SHA-256 前缀） |
|---|---|---|---|---|
| 01 | `gofmt -l .` | 0 | 输出空 | `baseline/01-gofmt.log`（8d1cd910…） |
| 02 | `CGO_ENABLED=0 go build ./...` | 0 | 通过 | `baseline/02-build.log`（5a285b4f…） |
| 03 | `CGO_ENABLED=0 go vet ./...` | 0 | 通过 | `baseline/03-vet.log`（63db01fb…） |
| 04 | `CGO_ENABLED=0 go test ./... -count=1 -timeout=90m` | 0 | 35 ok / 0 FAIL（109s） | `baseline/04-test.log`（170f5a16…） |
| 05 | `CGO_ENABLED=1 go test -race ./... -count=1 -timeout=120m` | 0 | 35 ok / 0 FAIL（255s） | `baseline/05-race.log`（ecf8066d…） |

> 基线 35 个可测包、候选 36 个；差额为候选新增包 `internal/redirecttrust`（官方跨 Origin CDN allowlist 修复），该包在候选 test/race 中均 ok。基线 race 按任务允许范围本可只跑相关包，本次实际跑了全仓，对照更强。

## 3. G0 逐项对照

| 门禁 | 候选 rc | 基线 rc | 结论 |
|---|---|---|---|
| gofmt | 0 | 0 | 同类，无新增问题 |
| build | 0 | 0 | 同类，无新增问题 |
| vet | 0 | 0 | 同类，无新增问题 |
| test（全仓） | 0（36 ok） | 0（35 ok） | 候选新增包/测试全 PASS；无基线没有的失败 |
| race（全仓） | 首跑 1 → 重跑 0（36 ok） | 0（35 ok） | 唯一失败为计时门禁抖动，非基线对照意义下的新缺陷 |

### 3.1 候选新增测试 / 新增覆盖

- 候选相对 G0 新增包 `internal/redirecttrust`；候选相对冻结前代码 `22c2205` 新增/更新 UI 具名测试 6 项（§4）。
- 全仓 test：候选 36/36 ok；race 重跑 36/36 ok；UI 具名测试 6/6 PASS。未见任何 FAIL。
- 基线全仓 test/race 均 0 FAIL，故不存在「基线已FAIL、候选同类」的既存失败需要豁免。

### 3.2 首次 race 失败的性质判定（FLAKE-01，非阻断）

- 事实：候选 05 中 `internal/store` 的 `TestDockerCandidateLatency` 报 `P99 263.789741ms 超过 250ms 门禁`，store 包 rc≠0；其余 35 包 ok，无 `WARNING: DATA RACE`、无 panic、无其它 FAIL。
- 对照事实：同一测试函数存在于 G0 基线 `internal/store/perf_test.go:123`，基线全仓 race PASS；G1 事后终审在代码 `22c2205` 的全仓 race 亦 PASS（store 129.951s）；此前实施方 G4-FULL race 亦 PASS（store 145.804s）。
- 变更事实：`3afcb2f` 相对 `22c2205` 仅改 `internal/api/web/index.html`、`app.css` 与 2 个 api 测试文件，**未改 `internal/store` 任何代码**。
- 复跑事实：同环境单独跑该测试 race PASS（P99 123.63ms，15.44s）；全仓 race 原样重跑 PASS（36 ok / 0 FAIL，318s）。
- 判定：这是高负载下 P99 计时阈值的偶发抖动（首次全仓 race 期间另有并发命令运行），不构成代码回归、不构成「基线没有的新失败」的确定性证据。以重跑 PASS 作为 G4 依据，原始失败日志完整保留，不删除、不改写。建议后续 CI 将该计时门禁与功能 race 分离或放宽阈值/独占运行，避免误报；不作为本次阻断项。

## 4. 81 项台账、P0/P1 与 UI 具名测试核对

### 4.1 81 项终态台账

- 文件：`/opt/data/cache/scratch/ml3528-g3-delivery-20261209/81-FINAL-LEDGER.csv`，81 数据行。
- 终态复算：63 行 disposition=`ACCEPTED`（note=`CLOSED`）+ 15 行 disposition=`CLOSED`（含 `FINAL_ACCEPTED`/`DELTA_ACCEPTED`/`new code+tests` 等说明）= **78 CLOSED**；3 行 `DEFERRED_BY_OWNER_SCOPE` = 3；合计 81。与发布授权申请所述「78 CLOSED + 3 DEFERRED_BY_OWNER_SCOPE」一致。
- P0：EP-P0-01、EP-P0-02、G0-REALM-P0-01 全部 CLOSED。
- P1：EP-P1-01…10、G0-REALM-P1-01…11、P1-1…6 全部 CLOSED（disposition 为 ACCEPTED 或 CLOSED，无一项 DEFERRED/OPEN）。**P0/P1 未关闭数 = 0。**
- DEFERRED 三项均有范围裁决依据：
  - `R-10`：`docs/evidence/3.5.28/g2/decisions/TOKEN-GEN-RULING.md` 的 A2/§5.9 排除项；`g3/G3-CLOSURE-PACKET.md` §3 统一改记。
  - `P2-4`、`P2-6`：A 链排除 FakeIP 生产实现/配置开关；同一 closure packet §3 明确「终态，不是 CLOSED」，守卫仍在。
  - 三项均 P2，发布说明须披露，不得写成已修复/CLOSED。

### 4.2 UI 修复相关 6 个具名测试（绑定最终 SHA）

在候选树（代码 `3afcb2f`）实跑 `go test ./internal/api -run ... -count=1 -v`，日志 `candidate/06-ui-named-tests.log`，rc=0，6/6 PASS：

| # | 测试 | 与最终 SHA 的关系 | 结果 |
|---|---|---|---|
| 1 | `TestEndpointUIEditAddressUsesBatchAPI` | `3afcb2f` 新增（`endpoint_ui_edit_batch_test.go:12`） | PASS |
| 2 | `TestMobileTouchTargetsAtLeast44` | `3afcb2f` 新增（同文件 :39） | PASS |
| 3 | `TestF5WebMessage` | `3afcb2f` 更新（`f5_endpoint_test.go:62`） | PASS |
| 4 | `TestEndpointChangedFlag` | `3afcb2f` 所在 `f5_endpoint_test.go` 更新文件内（:13） | PASS |
| 5 | `TestEndpointUIContract` | UI 编辑契约回归（`endpoint_ui_contract_test.go:11`） | PASS |
| 6 | `TestUIFormNoLegacyControls` | UI 表单旧控件回归（`add_source_test.go:113`） | PASS |

绑定结论：6 项均存在于 `3afcb2f` 代码树并在该树上实跑通过；候选 HEAD `c5bc460` 与 `3afcb2f` 非 docs 差异 0，故可重绑定到最终代码 SHA。注意：文档中目前**尚无**把这 6 项与 `3afcb2f` 逐字登记的绑定表，`RELEASE-AUTHORIZATION.md` 仍引用旧代码 SHA `22c2205`；按 §26.7 重绑时需补登记（见 §6）。

## 5. G5 证据核对（real-environment/ 与 ui/）

| 证据 | 结论核对 | 截图计数 |
|---|---|---|
| `real-environment/G5-BACKEND-REPORT.md` | A（SQLite/并发/回滚/完整性）PASS；B（Node/Endpoint/Realm 生命周期）PASS；C 真实 Registry 端到端明确写 **BLOCKED_BY_ENVIRONMENT（未通过，不冒充）**，原因为本机 fake-IP DNS 198.18.0.0/15 与产品保留网段守卫叠加；分项判定表如实记录。**未把 BLOCKED 写成 PASS。** | 无截图（后端日志证据 `backend-logs/*`） |
| `real-environment/ui/G5-UI-REPORT.md` | 总判定「条件通过」：B3 换址 **FAIL**、C1 移动端触控 **部分 FAIL**，均如实登记并给出失败截图；其余 A/B1/B2/B4/C2 PASS。未把失败写成 PASS。 | 自述 27 张 PNG（§8），逐一核对视口 |
| `real-environment/ui/G5-UI-FIX-REPORT.md` | 针对上述 2 项失败的修复与复验：换址改为 Endpoint 批量 API（新 ID + 退役旧 ID），移动端关键控件 21 项 0 个 <44px；真实浏览器点选三轮换址成功；静态契约测试 3 项（含 6 项具名中的 3 项）PASS；残余（星/开关视觉尺寸 <44px、非 Chromium、真机触摸、读屏、IPv6 明文源、多用户矩阵）仍列为**未覆盖**，不冒充通过。 | 新增 2 张 PNG |
| 合计 | 候选树 `docs/evidence/3.5.28/real-environment/` 实存 **29 张 PNG**（27 + 2），与两份 UI 报告一致 | 29 |

补充：`G5-UI-FIX-REPORT.md` 记录的修复后二进制 SHA-256 `4beeeb1a…` 与 G3 发布授权二进制 `06d6b198…` 不同（UI 修复后重建），重绑/发布说明应以修复后二进制为准并复核版本读回。

## 6. 未覆盖项与残留（不阻断 G4，须随发布披露）

1. G5 C 类真实公网 Registry 端到端：`BLOCKED_BY_ENVIRONMENT`，未验证成功，未用 mock 冒充。
2. UI 未覆盖：非 Chromium 浏览器、真实移动设备触摸事件、读屏/键盘导航、IPv6 明文源、多用户权限矩阵、竞速/跨镜像源/分组/凭据/审计完整交互。
3. UI 修复残余：行内星标/开关视觉尺寸仍 <44px（命中区已扩，满足 AA 24px，不满足 AAA 字面 44px），属设计取舍。
4. 3 项 P2 `DEFERRED_BY_OWNER_SCOPE`（R-10、P2-4、P2-6）：范围外延期，终态非 CLOSED。
5. §26.7 重绑登记尚未完成：现有 G3/G4 报告与 `RELEASE-AUTHORIZATION.md` 仍绑定旧代码 SHA（`06336f2`/`22c2205`/`50abec7`），未逐字登记 `3afcb2f` 等价与 docs delta；G3 独立报告为窄范围（9/36 包 + 4 包 race）。本次独立全仓 test/race 可作为全范围 G3 证据，但需正式登记。
6. `commit=unknown built=unknown`：构建未注入 VCS 元数据，发布流水线需注入并复核。
7. FLAKE-01：高负载下 P99 计时门禁偶发超阈，建议 CI 隔离/放宽；本次重跑 PASS，不阻断。
8. G1 事后终审列出的未裁决环境项（`TMPDIR=/opt/data` 权限 700/640、CI/branch protection）仍为 unverified，本报告不写成 PASS。

## 7. 对 §26.7 重绑与进入发布授权阶段的回答

- **G4**：同意重绑。本报告即绑定代码 SHA `3afcb2f`（HEAD `c5bc460`，非 docs 差异 0）的正式全仓 G4，取代旧 pre-gate G4（`G4-FULL-REPORT.md` 只作诊断证据）。
- **G3**：同意在补完 §26.7 登记后重绑。本次由独立 Reviewer 在 `3afcb2f` 上完成的全仓 `go test ./... -count=1`（36 ok）与 `-race`（重跑 36 ok）已满足「全范围独立覆盖」，可将窄范围 G3 报告升级登记为全范围证据（或另出全范围 G3 报告并引用本日志）。
- **进入发布授权阶段**：在上述重绑登记完成、`RELEASE-AUTHORIZATION.md` 更新为最终代码 SHA `3afcb2f`/修复后二进制并在发布说明披露 §6 全部残留后，可进入发布授权阶段。本报告**不授予**任何 push/tag/release/deploy 权限，发布执行仍需所有者按边界单独授权。

## 8. 审查边界声明

- 未修改被测仓库任何 tracked 文件；未 commit/push/tag/release；未启动生产服务、未改 DNS/路由/DB/容器；未读取任何凭据。
- 所有测试均在两个既有 worktree 内以只读方式执行；原始日志、退出码与本轮辅助脚本仅写入 `/opt/data/cache/scratch/ml3528-g4-formal-20261209/`。
- 未采信实施方自报结论；唯一失败（FLAKE-01）如实保留原始失败日志与重跑日志两份。

---

**最终结论：`G4_PASS`。G0 对照无确定性新增失败；81 项台账 78 CLOSED + 3 DEFERRED（P2 有裁决依据）、P0/P1 全 CLOSED；UI 修复 6 项具名测试绑定 `3afcb2f` 全 PASS；G5 证据未把 BLOCKED/FAIL 写成 PASS。同意按 §26.7 重绑 G3/G4 至 `3afcb2f` 后进入发布授权阶段。**
