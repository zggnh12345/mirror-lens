VERDICT=CHANGES_REQUIRED
P0: 0 项 / P1: 2 项 / P2: 13 项

审核对象：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.5.md`（commit `741bbb8ff73e7d76faed05a605b4b61ccf742e9f`，sha256 `d0001f4e2fedc82f11ca6b88ce2ce2d6740178376032b5a18a78169fb91e5a5c`，与同名 `.sha256` 一致，976 行；送审稿未冻结）。
审核线：A（第三轮：逐条判第二轮 P0/P1/P2 finding 关闭情况 + 安全不变量/自洽/锚点真实性/抽取命令实跑 + 新发现）。只读审核，未改代码、任务书或提交；未读取本轮另一位复审人的报告（`review-taskbook-r0.5-b.md` 不存在，且未读取任何本轮他线产物）。
基线：`v3.5.37` = `55aa964bef6bdacef2730e6c18cabe5b4a387034`；分支 `release/3.5.38`，HEAD `741bbb8`，工作树干净。

---

## 一、第二轮 finding 关闭情况

### P0（第二轮 1 条）

- [已关闭] ①(A-P0-1) L733 — G4-06「正式」命令已补全 7 个包（`./internal/gateway ./internal/scheduler ./internal/store ./internal/metrics ./internal/api ./internal/runner ./internal/version`），与同格单轮命令一致；判据新增「日志中 `=== RUN` 计数 > 0（禁止 0 命中假绿）」，并增加正式前候选单轮 `ELAPSED_C` 复核 `T ≥ 20×ELAPSED_C + 600`。按字面执行不再退化为根包 0 命中假绿。残余执行细节（`NAMED_RE` 无定义）见 P2-8。

### P1（第二轮 5 条）

- [已关闭] ②(A-P1-1) L113、L314、L624 — §1.1 已同时点名 `registryprivate.go:324`（`host|mode|CredGen`）与 `:752`（`directBasic` 的 `host|basic|CredGen`），并写明「必须把全部 Host 维度键收窄/替换」；§3.1 第 13 条同步为「现有全部 Host 维度负缓存键」并列出两处；G0 新增第 13 项「枚举全部 Host 维度负缓存键（含 `directBasic`）」。本机实测 `grep -n 'negKey :=' internal/gateway/registryprivate.go` 恰为 `:324` 与 `:752` 两处，行号与键格式一致。残余不同步与断言弱化见 P2-4、P2-6。
- [已关闭] ③(A-P1-2) L765-768 — §6.7 第 2 项已删除「22 个存量已覆盖 `ReportOutcome`/`SourceResult`/`SourceCandidates`」的不实声明，明确「不直接覆盖指标热路径」，并改为每版新增专用 benchmark（3.5.38 加 `BenchmarkReportOutcomeStalePath`，3.5.39 加 `BenchmarkSourceResultOldAPI`、`BenchmarkSourceCandidatesOldAPI`，均只调用基线已有导出入口，两树 `sha256sum`+`cmp` 核对）。本机核实基线导出签名存在：`metrics.go:353 SourceResult(kind string, res SourceResultKind, code int, mode string, d time.Duration)`、`metrics.go:700 SourceCandidates(n int)`、`scheduler.go:1432 (s *Scheduler) ReportOutcome(...)`，均不接收 `*testing.T`，benchmark 可调用。L364 的签名保留理由仍未同步，见 P2-5；新增 benchmark 对 3.5.39 清单的继承计数错误见新 P1-2。
- [已关闭] ④(B-P1-1) L786-792 — §6.8 归属键改为 `git ls-files -z -- . ':(exclude)docs/evidence' | sort -z | xargs -0 sha256sum | sha256sum`，基于已提交文件集，天然排除 `.git`、gitignored 的 `dist/`、`data/`、`*.db` 与未跟踪文件。本机实跑：纳入 1044 个文件，`docs/evidence` 命中 0，输出稳定摘要 `cc876c52…`；`.gitignore` 确认含 `dist/`、`data/`、`*.db`。
- [已关闭] ⑤(B-P1-2) L623、L733 — G0 第 12 项固定为「不带 `-run`、7 包、`-count=1`」并定义 `ceil5(x)` = 向上取整到 5 秒、记录完整 argv 到 `g0/count20-baseline.txt`；G4-06 改为 `-timeout "${T}s"`（带单位），并同时断言 `T ≥ 20×ELAPSED + 600` 与 `T ≥ 20×ELAPSED_C + 600`。T 的测量绑定与单位问题关闭。

### P2（第二轮 12 条）

- [已关闭] `file`/`ss`/`lsof` 不存在 — L736 G4-09 改为 `readelf -l … | grep -i interpreter` 空 + `ldd`（写明本机无 `file` 及替代原因）；L803 G8 端口改用 `ps -ef` + `cat /proc/net/tcp` 并登记替代原因。本机实测 `readelf`/`ldd`/`ps`/`docker` 可用，`file`/`ss`/`lsof` 缺失，与文本一致。
- [已关闭] §4.4 P5 重复 — L456 `P5` 为指标文档（D5），L459 门禁行改为 `G3（门禁）`，§4.4 内不再重号。残余：L867 仍写「P5 门禁」，见 P2-3。
- [已关闭] `check-version.sh` branch 不校验 `--tag` — L735 已删去误导性的 `--tag release/$VER`，写明「branch 模式只校验常量、不校验 `--tag`；本地 tag 一致性在 G8 验证」，与 `scripts/check-version.sh:47-57` 实际行为一致（本机复核：branch 分支只读常量并输出）。残余：未写明 3.5.39 需从 3.5.38 候选开 `release/3.5.39` 分支（§4.4/§8.2），不单独计项。
- [已关闭] 归属键纳入 gitignored 产物 — 同 B-P1-1，L789 已排除。
- [已关闭] `-ldflags …` 占位符 — L736 已写全 `github.com/zggnh12345/mirror-lens/internal/version.Commit/BuildDate`，与 `go.mod` 模块路径及 `version.go:18-20` 注释一致。
- [已关闭] §5.7 EVD 写死 3.5.38 / 缺 missing-39 / 缺保留 24 断言 / `$GO` 未定义 — L573 `VER=${VER:-3.5.38}; EVD=docs/evidence/$VER/g4`；L583 增 `missing-39`；L585 增 `VER=3.5.39` 下的 `missing-retain38`；L571 注明「需先完成 §6.5 公共前置（GO 已定义）」。本机实跑（EVD 改到 /tmp，VER=3.5.38/3.5.39 两遍）：`n38=24`、`n39=27`、合计 51；TSV 24/27 行；ID 与测试名均无重复；51 个名字与 `go test -list '^Test' ./...`（2543 个）无碰撞。但新增的 `missing-39` 为无条件断言，见新 P1-1。
- [已关闭] §7.2 回填与冻结字节冲突 — L829 改为在 `docs/3.5.39-plan.md`（G1 计划）登记，并明文「冻结任务书不改字节」；L916 P0-11 同步为「F07 兼容方案在 G1 计划冻结」。残余同类问题在 §7.2 第 7 条，见 P2-7。
- [已关闭] benchmark 文件逐字节一致表述 — L768 改为「两树对 benchmark 所在文件做 `sha256sum`+`cmp` 核对逐字节一致（新增具名测试不得与 benchmark 写在同一文件，须拆成独立 `*_test.go`）」。
- [已关闭] 基线三 SHA 按版本定义 — L38 已写明「3.5.38 为 `v3.5.37^{commit}`；3.5.39 为 3.5.38 候选 commit」，并保留「不在任务书正文回填」。
- [已关闭] T39-14 未知值归 `other` — L540 已补「未知 `stage`/`error_code`/`kind` 归一为 `other` 且不新建标签」，分母不变（24/27/51 实跑不变）。
- [已关闭] G8 清理候选镜像与回滚点冲突 — L803 明确「中间构建镜像 `docker rmi`；候选镜像 `mirror-lens:<ver>-cand` 保留至回滚点验证与交付完成后再按需清理」，与 L881 回滚点 `docker image inspect` 验证不再冲突。

---

## 二、R0.5 新发现

- [P1-1] L583（§5.7，被 L734 G4-07 引用）— **`missing-39` 断言无条件执行，3.5.38 的 G4-07 按字面必然 FAIL（假红，冻结命令不可执行）** — L582-583 对 `named-38` 与 `named-39` 都无条件 `comm -23 … > missing-XX.txt; test ! -s`。3.5.38 候选树按 §0.4 第 7 条（L79）与 §8.2 不得混入 3.5.39 的 27 个测试，G4-07 在 3.5.38 执行时 `missing-39.txt` 必含 27 个名字，`test ! -s` 失败，G4 阻断；本机在基线树实跑该脚本即得到 `missing39=27`。§5.7 正文 L567 也只要求「3.5.39 除 27 个新测试外另须断言 3.5.38 的 24 项仍存在」，即 39 侧检查本应只在 3.5.39 做。— 修法：把 L582-583 拆成按 `$VER` 条件执行（`VER=3.5.38` 只跑 `missing-38`；`VER=3.5.39` 跑 `missing-38`+`missing-39`，并删除与 `missing-38` 完全重复的 `missing-retain38` 或保留其一并注明冗余）。
- [P1-2] L91（§0.5 benchmark 清单）对 L765-767（§6.7 第 2 项）、L12/L854（3.5.39 基线）— **3.5.39 的 benchmark 计数漏掉从 3.5.38 候选继承的 `BenchmarkReportOutcomeStalePath`，声明 24 实为 25** — §0.5 L91 写 3.5.39「22 存量 + 2 新增 = 24」，§6.7 L767 写「3.5.39（共 24 个）：22 存量 + …」。但 3.5.39 的实施基线是 3.5.38 候选 commit（L12、L714、L854、L880），而 `BenchmarkReportOutcomeStalePath` 是 3.5.38 的 C3 提交（L417、L846），已包含在 3.5.38 候选内；因此 3.5.39 树应为 22（v3.5.37 存量）+ 1（继承 C3）+ 2（D6）= **25**，其基线 worktree（3.5.38 候选）也应是 23 存量 + 2 = 25。按现稿冻结，G6 冻结清单与 `grep -rn '^func Benchmark' --include='*_test.go' .` 实测数对不上，实施者若照「共 24 个」执行会漏跑继承的 `BenchmarkReportOutcomeStalePath`（它正测 F05 改动的 `reportStaleMetrics` 路径，漏跑等于 3.5.39 少一项热路径覆盖）。— 修法：3.5.39 改为「23 存量（含 3.5.38 C3 的 `BenchmarkReportOutcomeStalePath`）+ 2 新增 = 25」，§6.7 同步，并注明 G0/G1 冻结清单时对 3.5.38 候选树实测计数。

- [P2-1] L74（§0.4 第 2 条）— **版本自指**：现稿 R0.5 中仍写「实质性修改另起 R0.5 并重新独立审查」，按字面指向自身，冻结后无法执行「另起新版」条款（L3 已写「另起 R0.6」）。— 修法：改为 `R0.6`。
- [P2-2] L666（§6.2）— **残留引用上一轮编号**：「逐条对应 R0.3 双审的 P0/P1/P2 finding」，本轮应为 R0.4 双审（且 R0.4 稿中就已错）。— 修法：改为 `R0.4`。
- [P2-3] L867（§8.2 表后说明）— **残留「P5 门禁」**：§4.4 已把门禁行改为 `G3（门禁）`，但 L867 仍写「P0（G0 取证）、P5 门禁（全量回归与独立审查 G3）不产生提交」，与 L456 `P5 = 指标文档 D5`（有提交）直接矛盾。— 修法：改为「G3（门禁）」。
- [P2-4] L615（§6.1 3.5.38 第 4 项）— **G0 取证项未同步第二处键**：仍写「核实 `negCache` 键结构（当前 `host|mode|CredGen`）」，未提 `directBasic` 的 `host|basic|CredGen`（`:752`），与 L113、L314、L624 不同步。— 修法：改为「核实 `negCache` 两处键结构（`host|mode|CredGen` 与 `directBasic` 的 `host|basic|CredGen`）…」。
- [P2-5] L364（§3.4）— **签名保留理由仍不实**：「保留 `metrics.SourceResult` 现有签名不变（避免改动既有 benchmark 与调用点）」；本机复核 22 个存量 benchmark 无一调用 `metrics.SourceResult`（改由本轮新增 `BenchmarkSourceResultOldAPI` 调用）。— 修法：改为「避免改动既有调用点与新增 benchmark 的基线可编译性」。
- [P2-6] L491-492（T38-04/T38-05）— **具名测试未点名两条认证路径**：第二轮 A-P1-1 修法要求 T38-04/T38-05 明确同时覆盖 Bearer 与 `directBasic` 两条路径；现 T38-04 仅括注「同时覆盖现有 host-wide negCache 键已收窄」，T38-05 未提路径。— 修法：在 T38-04/T38-05 的必须断言补「Bearer 与 `directBasic` 两条路径均覆盖（同 Host 不同 Repository / 不同凭据上下文）」，不改变 24/27/51 分母。
- [P2-7] L828（§7.2 第 7 条）— **同类冻结字节冲突未清**：「`stale_outcomes_total`（若导出带标签…否则无标签）须在 §7.2 与测试中登记（T39-15/T39-21）」；带标签与否由 G1 冻结（L383），无法回填冻结的 §7.2 正文，与 §0.4 第 2 条冲突（L829 第 8 条已按此改，第 7 条漏改）。— 修法：把登记位置改为 `docs/3.5.39-plan.md`（G1 计划）。
- [P2-8] L733（G4-06）— **`NAMED_RE` 无定义/无冻结步骤，且 G1 产物写到 g4**：全文仅 L733 出现 `$NAMED_RE`，未说明它如何由 §5.7 具名清单构造、在哪个文件冻结；同句「G1 写入 `$EVD/count20.cmd.txt`」的 `$EVD` 是 `docs/evidence/$VER/g4`，G1 冻结物落 g4 目录与 §6.8 目录语义不符。— 修法：写明 `NAMED_RE` 由本版具名测试名（去重后）拼接 `^(T…)$` 或等价正则、写入 `g1/count20.cmd.txt`（G4 复制/引用），并说明覆盖范围。
- [P2-9] L570-571（§5.7 注释）— **重复注释且「不脏工作树」不实**：L570 与 L571 两行注释重复；`$EVD` 写入 `docs/evidence/<ver>/g4/` 会产生未跟踪文件，使 `git status --short` 非空，与「不脏工作树」及 L602/L706「工作树干净 / 提交后干净候选 HEAD」判据冲突（第二轮 B 线已提示同类问题，R0.5 未加排除条款）。— 修法：删重复行；在 §6.5 增加「`docs/evidence/` 下未跟踪证据文件不计入脏树判据（`git status --porcelain -- . ':(exclude)docs/evidence'`）」或规定日志先写 scratch 再归档。
- [P2-10] L602、L706（§6 总览、§6.5）— **干净树判据未排除未跟踪证据**：G4 进入条件写「工作树干净」、执行条件写「提交后干净候选 HEAD」，但 G4-07/G4-08 等按字面把日志/TSV 写入 `docs/evidence`，每跑一条都留下未跟踪文件。— 修法：同 P2-9 的 exclude 条款。
- [P2-11] L735（G4-08）— **测试树 grep 未排除归档证据**：`grep -rln "$OLDVER" --include='*_test.go' .` 未加 `grep -v '^./docs/evidence'`；同格下一条非测试 grep 已加该过滤。归档到 `g4/test-only-orig/` 的原件若保留 `_test.go` 后缀会被重复命中。— 修法：该 grep 同样排除 `./docs/evidence`，或归档副本统一加 `.orig` 后缀并在判据写明。
- [P2-12] L527（T39-06）— **ring 锚点仍不精确**：写 `internal/gateway/crossrun.go:44-85`；本机实测 `crossRunRing` 结构 `:37-43`、`newCrossRunRing :45-50`、`add :52-68`、`snapshot :70-86`（`recordCrossRun :88-98` 正确）。— 修法：改为 `:37-86` 或 `:45-86`。
- [P2-13] L739（G4-12）— **revert 演练对象未明确**：写「对 §8 每个代码提交在独立分支 `git revert --no-edit <sha>`」，未说明是在最终 HEAD 上逐提交 revert 还是各提交在其父提交上演练；D1–D4 均改 `internal/metrics/metrics.go`（L858-861），在最终 HEAD 上 revert 早期提交可能因后续改动同文件产生文本冲突，按同格「冲突判 FAIL」会误伤。— 修法：明确「每个提交在其父提交上（或按逆序）演练」并写入 `rollback.log`。

---

## 三、已核实（本机只读实跑/回源）

- 仓库：HEAD `741bbb8ff73e7d76faed05a605b4b61ccf742e9f`（`release/3.5.38`），`git status --short` 空；`v3.5.37` = `55aa964bef6bdacef2730e6c18cabe5b4a387034`；R0.5 sha256 `d0001f4e…5a5c` 与 `docs/…R0.5.sha256` 一致；commit 741bbb8 仅新增 R0.5、R0.5.sha256 与 r0.4 双审报告（4 文件、1185 行，无代码改动）。
- §5.7 抽取命令实跑（EVD 改 /tmp，VER=3.5.38 与 3.5.39 各一遍）：`n38=24`、`n39=27`、合计 51；TSV 24/27 行；ID/测试名无重复；`go test -list '^Test' ./...` 得 2543 个测试名，51 个具名测试 0 碰撞；`missing-38`/`missing-39` 在基线均为 24/27（预期）。发现 `missing-39` 无条件执行问题（P1-1）。
- 工具链：`/opt/data/tools/go/bin/go` = `go1.27.3 linux/amd64`；`go.mod` 声明 `go 1.27.3`、模块 `github.com/zggnh12345/mirror-lens`。
- 归属键命令实跑：`git ls-files -z -- . ':(exclude)docs/evidence'` 1044 个文件，`docs/evidence` 命中 0，摘要 `cc876c52a18328fc37cc6c0495e23fcd5eec6cbf2a88df40a5664127c56deb03`。
- 存量 benchmark：`grep -rn '^func Benchmark' --include='*_test.go' .` = 22（HEAD/v3.5.37）；新增 benchmark 所调用的 `metrics.SourceResult`（`metrics.go:353`）、`metrics.SourceCandidates`（`:700`）、`(s *Scheduler) ReportOutcome`（`scheduler.go:1432`，stale 分支 `:1502-1510` 调 `noteStaleOutcome`/`reportStaleMetrics`）均存在且不接收 `*testing.T`。
- 锚点核对：`registryprivate.go:324`（`host|mode|CredGen`）与 `:752`（`host|basic|CredGen`）两处 `negKey`；`crossrun.go:37/45/52/70/88`；`scheduler.go:1363-1371` Hint、`:1404` `staleEventMax=256`、`:1424`/`:1575` `metrics.SourceResult`；`gateway.go:1159/1215` `metrics.SourceCandidates`；`metrics.go:1124-1127` 旧指标导出；`version.go:13` `const Version = "3.5.37"`；`release_target_test.go` 现名 `TestReleaseTarget3535`/`TestReleaseTargetRejectsBaseline3530`；`main_r4_test.go:9-13`；`go.mod` 模块路径与 ldflags 一致。
- 工具可用性：`readelf`/`ldd`/`ps`/`docker` 可用；`file`/`ss`/`lsof` 缺失（与 L736/L803 的替代说明一致）。
- `scripts/check-version.sh` 实测：`ref_type=branch` 分支只读 `const Version` 并输出，不校验 `--tag`（与 L735 说明一致）。
- 版本自指/引用扫描：全文 `R0.[0-9]` 逐条核对，发现 L74（自指 R0.5）与 L666（R0.3）两处异常（P2-1、P2-2）。
- 安全不变量：§2.3 禁止项、§2.4 三张授权清单（realm allowlist 列入未提及、生产副本/凭据需口令、G5-real 仅公共端点只读）、§2.5 停止条件与 R0.4 逐字节一致，未放宽；F02 收窄范围扩大到两处键（更严）；F01 默认值与 `TestMetricsEndpointPublic` 保护条款未变。
- diff 检查：`diff R0.4 R0.5` 共 289 行差异（删 43/增 55 行），改动仅限版本号/历史行、基线三 SHA 按版本定义、negCache 两处键、F05 未知值归 other、T39-14、§4.1/§4.4 提交表、§5.7、G0 第 12/13 项、G4-06/08/09、§6.7 benchmark、§6.8 归属键、G8 清理、§7.2 第 8 条、§8 提交表、P0-11、§11 状态行，无门槛放宽或安全条款删除。

## 四、NOT_VERIFIED

- 未执行全量 `go test ./... -p 1 -count=1 -timeout 10m`、`-race` 与 G0 7 包单轮，未实测 ELAPSED 是否 < 10m、`T` 数值是否满足不等式。
- 未验证 `BenchmarkReportOutcomeStalePath` 在基线 worktree 实际构造 `Scheduler` 并进入 stale 分支的可编译/可运行性（仅静态确认 `ReportOutcome` 签名与 stale 分支存在）。
- 未执行 G4-10 镜像构建、G4-12 revert 演练、G5-real/G6/G7/G8 任何步骤。
- 未核验远端引用（`git ls-remote`）、生产容器/数据库/配置/凭据相关事实。
- 3.5.38 候选 commit 尚不存在，无法核验 3.5.39 基线绑定（L12/L714/L854/L880）与 `v3.5.38-cand` 回滚点。
- 未读取本轮另一位复审人报告（`review-taskbook-r0.5-b.md` 不存在，且按独立复审要求不读取）。
