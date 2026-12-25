VERDICT=CHANGES_REQUIRED
P0: 0 项 / P1: 0 项 / P2: 6 项

审核对象：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.6.md`（commit `a7134aa34ab16eff1f67086ab92f1a9ffc4faf74`，sha256 `1bcd945b88f04f65e8a578402009802f0189e533ec1591be29913ce0062ea034`，与同名 `.sha256` 一致，976 行；送审稿未冻结）。
审核线：B（第四轮独立复审：逐条判第三轮 finding 关闭情况 + §5.7 脚本两分支与 G4 命令实跑 + 提交表/阶段表/证据目录一致性 + 新发现）。只读审核，未改代码、任务书或提交；未读取本轮另一位复审人的报告（`review-taskbook-r0.6-a.md` 已在工作树中但未打开）。
基线：`v3.5.37` = `55aa964bef6bdacef2730e6c18cabe5b4a387034`；分支 `release/3.5.38`，HEAD `a7134aa`；commit `a7134aa` 仅新增 R0.6、R0.6.sha256 与 r0.5-a 报告（3 文件，无代码改动）。

---

## 一、第三轮 finding 关闭情况（逐条，带 R0.6 行号）

### P1

- [已关闭] P1-1 L581-585（§5.7，G4-07 引用）— `missing-39` 已改为仅在 `VER=3.5.39` 时执行（`if [ "$VER" = "3.5.39" ]; then … fi`），`missing-38` 保持无条件（3.5.38/3.5.39 两树都须保留 24 项），重复的 `missing-retain38` 已删除。本机按 L570-585 原样抽脚本、仅把 `EVD` 改到 scratch 实跑：`VER=3.5.38` 只产出 `missing-38.txt`（不生成 `missing-39.txt`），`VER=3.5.39` 产出 `missing-38.txt` + `missing-39.txt`；计数断言 `n38=24 n39=27 合计 51` 两遍均通过。3.5.38 的 G4-07 不再按字面必 FAIL。
- [已关闭] P1-2 L91、L767（§0.5 / §6.7）— 3.5.39 benchmark 清单已改为「23 存量（含 3.5.38 候选继承的 `BenchmarkReportOutcomeStalePath`）+ 2 新增 = 25」，并写明基线 worktree（3.5.38 候选）同为 23+2=25；L91 与 L767 一致。本机 `grep -rn '^func Benchmark' --include='*_test.go' .` 实测 v3.5.37 存量 = 22，与「22 存量 / 3.5.38 共 23」一致。

### P2（第三轮 13 条）

- [已关闭] L74（§0.4 第 2 条）— 自指已改为「实质性修改另起 R0.7」；全文 `R0.[0-9]` 扫描不再有指向自身的条款（L3/L74 均 R0.7）。
- [未关闭] L666（§6.2）— 仍写「逐条对应 R0.4 双审的 P0/P1/P2 finding」，只把上一轮的 R0.3 改成了 R0.4，本轮 R0.6 的上轮应为 **R0.5** 双审；按字面要求本轮复核对照 R0.4 的 finding 清单，与本轮派发口径（R0.5）不符。修法：改为 `R0.5`。
- [已关闭] L867（§8.2 表后说明）— 已改为「P0（G0 取证）、G3（门禁，全量回归与独立审查）不产生提交」，与 §4.4 L456 `P5 = 指标文档 D5`、L459 `G3（门禁）` 一致；全文仅 L456/L459/L862 三处 P5，不再有「P5 门禁」。
- [已关闭] L615（§6.1 G0 第 4 项）— 已写「核实 `negCache` 两处键结构（`host|mode|CredGen` 与 `directBasic` 的 `host|basic|CredGen`）」，与 L113/L314/L624 同步；本机 `grep -n 'negKey :=' internal/gateway/registryprivate.go` 恰为 `:324` 与 `:752`，键格式一致。
- [已关闭] L364（§3.4）— 签名保留理由已改为「避免改动既有调用点，并保证新增 benchmark 的基线可编译性」，不再声称改动既有 benchmark。
- [已关闭] L491-492（T38-04/T38-05）— T38-04 已写「Bearer 与 `directBasic` 两条路径均覆盖，现有 host-wide negCache 键已收窄」，T38-05 已写「Bearer 与 `directBasic` 两条路径均覆盖」；分母不变（实跑 24/27/51）。
- [已关闭] L828（§7.2 第 7 条）— 登记位置已改为 `docs/3.5.39-plan.md`（G1 计划）并注明「冻结任务书不改字节」，与 L829 第 8 条口径一致。
- [已关闭] L733（G4-06）— 已写明 `NAMED_RE` 由本版具名测试名去重后拼成正则、在 `g1/count20.cmd.txt` 冻结 `NAMED_RE` 与 `T = ceil5(20×ELAPSED + 600)`，G4 复制到 `$EVD/count20.cmd.txt`；G1 产物不再写 g4 目录。
- [已关闭] L570（§5.7 注释）— 重复注释已删为一行；`不脏工作树` 字面仍不精确，但 L706 已给出 `docs/evidence/` 排除判据（见下方新 P2-3 的残余）。
- [已关闭] L706（§6.5）— 已补「G4 期间 `docs/evidence/` 下的证据产物不计入脏树判据：干净判据用 `git status --porcelain -- . ':(exclude)docs/evidence'`（必须为空）」；G4 进入/执行判据的未跟踪证据问题在 G4 范围内关闭（G0/G8 残余另列新 P2-3）。
- [已关闭] L735（G4-08）— 测试树 grep 已加 `| grep -v '^./docs/evidence'`，与同格非测试 grep 过滤一致；本机实跑该 grep 在基线命中 `internal/version/release_target_test.go`、`main_r4_test.go` 两处（符合「逐个登记」预期）。
- [已关闭] L527（T39-06）— ring 锚点已改为 `internal/gateway/crossrun.go:37-86`；本机实测 `type crossRunRing` 起于 `:37`、`newCrossRunRing :45-50`、`snapshot :70-86`、`recordCrossRun :88-98`，锚点正确。
- [已关闭] L739（G4-12）— 已明确「对 §8 每个代码提交在其父提交上（或最终 HEAD 上按逆序）于独立分支 `git revert --no-edit <sha>`」，并保留「冲突判 FAIL」与「与只读审查串行」。

---

## 二、本轮新发现（均 P2）

- [P2] L676、L683、L693（§6.3）— **版本常量提交编号与提交表/阶段表错位**：L676 写「版本常量更新单独提交（C3）」，L693 写「版本常量更新（D6）」；但 §4.1 L418 `P4 = C4`、§8.1 L847 `C4 = 版本常量 + 身份断言与脚本对齐`、§4.4 L458 `P6 = D7`、§8.2 L864 `D7 = 版本常量…`，且 L676 实际列出的 `version.go`/`release_target_test.go`/`main_r4_test.go` 改动正属 C4/D7 允许写路径（C3/D6 允许路径仅 `新增 *_bench_test.go`，L846/L863）。L683「脚本默认值如删须在 C3/D6 明列」同错（`scripts/gen_candidate_identity.py` 在 C4/D7 白名单，L847/L864）。按字面执行会把版本 bump 与 benchmark 提交对调，破坏「阶段↔提交↔回滚」三点对齐。修法：L676 改 `（C4）`、L693 改 `（D7）`、L683 改 `C4/D7`。
- [P2] L598（§6 总览 G0 PASS）、L622/L637-645（§6.1 G0 交付）、L706（§6.5 排除条款范围）— **G0 的「`git status --short` 空」与 G0 自身写证据冲突**：G0 PASS 判据含「`git status --short` 空」，但 G0 同时要求把 `g0/{gofmt,vet,build,test-default,race}.txt`、`count20-baseline.txt` 等写入 `docs/evidence/3.5.38/g0/`（L622/L637-645），而排除未跟踪证据的条款 L706 明写只适用「G4 期间」，且 `docs/evidence` 的 docs-only 提交是 C5（L848，G7/G8）。按字面 G0 结束时树必脏、G0 判据不可满足；L570 的「不脏工作树」同样残留字面不实。修法：把 L706 的排除判据提升为全局（或至少覆盖 G0/G8），并在 G0 判据引用同一命令。
- [P2] L804 vs L806（§6.9 G8）— **清理核验顺序矛盾**：第 1 项把输出写入 `g8/cleanup.txt`，第 2 项要求「`git status --short` 空」，第 4 项才「提交 `docs/evidence` 为 docs-only 提交」；按顺序第 2 项执行时 `docs/evidence` 仍为未跟踪/已修改，判据必失败。修法：明确第 2 项用同一 `-- . ':(exclude)docs/evidence'` 判据，或把「提交 docs/evidence」移到第 2 项之前并说明第 4 项为复核提交后状态。
- [P2] L733、L734（G4-06/G4-07）— **执行细节两处缺口**：①G4-06 冻结的 `NAMED_RE` 与 `T` 存在 `g1/count20.cmd.txt`（G4 复制到 `$EVD/count20.cmd.txt`），但全文未写明如何把它们载入 shell（`source`/`eval`/`read` 或写成可直接执行的脚本）以及 `count20.cmd.txt` 的格式，命令块直接引用 `$NAMED_RE`/`${T}`；②G4-07 证据列写 `$EVD/named-tests.log`，但 §5.7 脚本（L569-586）没有任何命令产出该文件，G4-07 的「§5.7 抽取命令」也未给重定向。修法：G4-06 写明 `count20.cmd.txt` 为 `export NAMED_RE=…; T=…` 形式并 `source "$EVD/count20.cmd.txt"`；G4-07 补 `… 2>&1 | tee "$EVD/named-tests.log"` 或删去该证据名。
- [P2] L953（§11）— **证据目录与正文不一致**：正文称「R0.5 三轮双审 CHANGES_REQUIRED，报告已归档 `docs/evidence/3.5.38/g1/`」，但该目录下 R0.5 只有 `review-taskbook-r0.5-a.md`（无 `-b`；R0.3、R0.4 均有 a/b）。若第三轮实际只有一条线归档，应如实写「A 线报告已归档」；若有 B 线报告则需补档。

---

## 三、本机实跑与回源（只读）

- §5.7 抽取脚本实跑（把 `EVD` 改到 `/opt/data/cache/scratch/r06b/$VER/g4`，在仓库根执行）：
  - `VER=3.5.38`：RC=0，仅生成 `named-38.tsv`/`named-39.tsv`/`named-38.names.txt`/`named-39.names.txt`/`test-names.txt`/`missing-38.txt`（24 行，基线尚未实现故预期非空），**不生成 `missing-39.txt`**；`n38=24 n39=27 合计 51` 断言通过。
  - `VER=3.5.39`：RC=1（基线树预期，缺 24+27 项），生成 `missing-38.txt`(24)、`missing-39.txt`(27)，计数断言通过。
  - ID/测试名去重：`named-38.tsv`+`named-39.tsv` 的 ID 重复 0、测试名重复 0；51 个具名测试与 `go test -list '^Test' ./...`（2543 个名字）碰撞 0。表行计数 `^| T38-` = 24、`^| T39-` = 27，与 awk 抽取一致。
- G4 命令可执行性：`gofmt -l .` 输出空；`go vet ./...` RC=0；`go build ./...` RC=0；`scripts/check-version.sh --ref-type branch` 输出 `3.5.37` RC=0（branch 模式不校验 `--tag`，与 L735 说明一致）；G4-08 两条 grep 在基线可执行（测试树命中 2 文件，非测试非注释命中 `internal/version/version.go:13`，即待 C4 修改的常量）；G4-09 命令实跑（输出改到 scratch）：`CGO_ENABLED=0` 构建 RC=0，`readelf -l … | grep -i interpreter` 空，`ldd` 输出 `not a dynamic executable`，`--version` 输出 `mirror-lens 3.5.37 commit=a7134aa34ab16eff1f67086ab92f1a9ffc4faf74`（commit 回读 == HEAD）；工具链 `/opt/data/tools/go/bin/{go,gofmt}` 存在且 `go1.27.3 linux/amd64`。
- 归属键命令实跑：`git ls-files -z -- . ':(exclude)docs/evidence' | sort -z | xargs -0 sha256sum | sha256sum` 纳入 1046 个文件，摘要 `57a6df8b3c32035e72ba03dce9eed3c2534d26e90e375834fc067483ab60f710`（较第三轮 1044 文件/`cc876c52…` 的差异即 R0.6 新增的两个 docs 文件，属预期）。
- 锚点回源（本机 sed/grep 实测）：`crossrun.go:25`（Outcome 注释）、`:37-86`、`:88-98`；`registryprivate.go:324`、`:752`；`parallel.go:1124`（`preflightStatusIsSourceFailure`）、`:1539`（`ReportOutcome` 调用）；`sources.go:1178`（`PruneSourceEvents` 无返回值、`_, _ =` 丢弃）；`runner.go:756-761`（`_ = e.st.Prune…` 段）；`scheduler.go:129-139`（`StaleOutcomeEvent`，`Token` 在 `:137`）、`:1363-1371`（`Hint`）、`:1401-1414`（`noteStaleOutcome`，`staleEventMax = 256` 在 `:1404`）、`:1424`/`:1575`（`metrics.SourceResult`）；`replica.go:857-862`（配置错误 `fail`）、`:864`（`len(targets) < 2`）；`metrics.go:353`（`SourceResult` 旧签名）、`:426-434`（`CrossRun` outcomes 三值）、`:700`（`SourceCandidates`）、`:1124-1127`（`source_requests_total` 导出）；`crossregistry.go:118`（`crossRuns`）；`index.html:1084/1086/2200`；`api.go:278`（`guard`）、`:1447`（metrics handler）；`metrics_test.go:14`（`TestMetricsEndpointPublic`）；`config.go:357-360`/`:493`；`main.go:673`；`adapter.go:49`；`lease.go:29-42`；`gateway.go:1159/1215`；`Dockerfile:26-29`；`gen_candidate_identity.py:76`/`:78`（`--baseline` 占位、`--tag` 默认 3.5.30）；`version.go:13`；`release_target_test.go:9/19`；`main_r4_test.go:9-13`；`migrate_test.go:452` 与 `migrate_mode_test.go:8`（两个迁移测试名存在）；`internal/store/schema` 存在；存量 benchmark 22 个。
- 提交表/阶段表/证据目录一致性：§4.1 与 §8.1 逐行对齐（C1↔P1、C2↔P2、C3↔G6 前置、C4↔P4、C5↔G7/G8，P0/P3 明文门禁阶段不提交）；§4.4 与 §8.2 对齐（D1↔P1…D5↔P5、D6↔G6 前置、D7↔P6、D8↔G7/G8，P0/G3 明文不提交）；§0.5 L92「10 个证据目录 + `final/`」与 §6.8 L783 目录列表、P0-17 L922 一致。唯一不一致即新 P2-1（§6.3 L676/L683/L693 的 C3/D6 错位）。
- 版本历史 SHA：R0.4 `b06b0931…`、R0.5 `d0001f4e…` 与 L5 一致；R0.6 sha256 与 `.sha256` 文件一致。

## 四、已核实 / NOT_VERIFIED

**已核实**：上述全部行号锚点、§5.7 两分支实跑、G4-01/02/03/08/09 命令实跑、工具链、归属键、提交表/阶段表/证据目录一致性、R0.3/R0.4/R0.5 报告归档现状、工作树状态（仅未跟踪的 `review-taskbook-r0.6-a.md`，非本线产物，未读取）。

**NOT_VERIFIED**：未执行 G4-04/G4-05 全量 `go test ./... -p 1` 与 `-race`，未实测 G0 单轮 `ELAPSED` 与 `T` 不等式；未执行 G4-06 `-count=20`、G4-10 镜像构建、G4-11 diff、G4-12 revert 演练；未核验远端引用（`git ls-remote`）；未核验生产容器/数据库/配置/凭据事实；3.5.38 候选 commit 尚不存在，3.5.39 基线绑定与 `v3.5.38-cand` 回滚点无法核验；未验证新增 benchmark 在基线 worktree 的可编译/可运行性（仅静态确认调用入口签名存在）；未读取本轮另一线报告 `review-taskbook-r0.6-a.md`。
