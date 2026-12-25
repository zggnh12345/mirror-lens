VERDICT=CHANGES_REQUIRED
P0: 1 项 / P1: 2 项 / P2: 12 项

审核对象：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.4.md`（commit `8a848c9`，sha256 `b06b0931b8b81f78db518baa032b43d0808a0c5e0f3136ac6a116745b0ed3162`，与 `docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.4.sha256` 一致）。
审核线：A（第二轮：逐条判首轮 P0/P1/P2 finding 关闭情况 + 安全不变量/自洽/锚点真实性/抽取命令实跑 + 新发现）。只读审核，未改代码、任务书或提交；未读取本轮另一位复审人的报告（`review-taskbook-r0.4-b.md`）。
基线：`v3.5.37` = `55aa964bef6bdacef2730e6c18cabe5b4a387034`；当前分支 `release/3.5.38`，HEAD `8a848c9`，工作树干净。

---

## 一、首轮 finding 关闭情况

### P0（首轮 5 条）

- [已关闭] ①(A-P0-1/B-P0-3) R0.4 L680-681、L785、L791、L964 — 两种摘要已分别命名并明确「不得要求二者相等」；`candidate-meta.txt` 的 `candidate_manifest_digest` 取生成器 `candidate_code_digest`，`code_digest` 取 §6.8 归属键，分别记录、分别复算。符合 R0.3 修法 (a)。
- [已关闭] ②(B-P0-1) R0.4 L618、L727、L95 — G0 实测单轮 `ELAPSED`（§6.1 第 12 项），G4-06 冻结 `T = ceil5(20×ELAPSED + 600)` 秒并断言 `T ≥ 20×ELAPSED + 600`；不再写死 3600s。超时不等式本身已关闭（剩余执行细节见新发现 P2-2；正式命令缺包列表见 P0-1）。
- [已关闭] ③(B-P0-2/A-P1-2) R0.4 L729、L674 — G4-08 命令增加 `grep -vE ':[0-9]+:[[:space:]]*//'`，判据改为「非测试非注释 Go 代码 0 命中（注释命中如 `handover_controller.go:3` 登记为已知）」。本机实测改常量后仅剩该注释行（见已核实清单）。
- [已关闭] ④(B-P0-4) R0.4 L780 — 归属键命令已加 `-path ./.git -prune`（并保留 `-path ./docs/evidence -prune`）。.git 问题关闭；仍有 gitignored 构建产物纳入问题，见 P2-1。
- [已关闭] ⑤(B-P0-5/A-P1-4) R0.4 L569-580 — 统一在仓库根执行、`TASK` 相对仓库根、`EVD=docs/evidence/3.5.38/g4` 且 `mkdir -p`；`test-names.txt`、`named-38.names.txt` 均先 `sort -u` 再 `comm -23`。本机实跑（仅把 `EVD` 换到 /tmp，避免写仓库）验证 `n38=24`、`n39=27`、合计 51，`comm` 无排序错误。cwd 与排序问题关闭；3.5.39 参数化问题见 P2-4。

### P1（首轮 11 条）

- [已关闭] ⑥(A-P1-1/B-P1-1) R0.4 L672 — 3.5.38 正例改为 `TestReleaseTarget`，断言 `Version == "3.5.38"`（即 `if Version != "3.5.38" { t.Fatal }`）且 `strings.HasPrefix(Info(), "mirror-lens 3.5.38 ")`；负例 `TestReleaseTargetRejectsBaseline` 断言 `Version != "3.5.37"` 且 `Info()` 不含 `3.5.37`。与基线 `release_target_test.go:9-24` 及 `Info()` 格式（`mirror-lens %s commit=...`）一致。
- [已关闭] ⑦(A-P1-3) R0.4 L618、L727 — G0 单轮 ELAPSED 与 G4-06 单轮命令均已补 `./internal/runner ./internal/version`，共 7 包。但 G4-06「正式」命令本身漏掉全部包参数，见新 P0-1。
- [已关闭] ⑧(A-P1-5/B-P1-2) R0.4 L702-710、L729-732 — 增加 `VER/OLDVER/BASE/IMAGE_TAG/EVD` 每版参数表，G4-08/09/10/11 改用 `$VER/$OLDVER/$BASE/$IMAGE_TAG/$EVD`；3.5.39 的 `BASE` 指向 3.5.38 候选 commit（L708）。硬编码版本字面量关闭。
- [已关闭] ⑨(A-P1-6/B-P1-7) R0.4 L598、L752、L964 — G5 PASS 判据不再把 `REAL_ACCEPTANCE_BLOCKED` 写成通过条件；失败处置明确 BLOCKED 置 `CANDIDATE_READY=false`、不得写 PASS；§12 ⑥ 改为「G5 真机逐项 PASS（若 BLOCKED 则 `CANDIDATE_READY=false` 并逐项登记原因）」。
- [已关闭] ⑩(A-P1-7) R0.4 L538、L544、L550、L820 — T39-14 增加「新指标 `kind` 标签为封闭协议族且不含 `:`（`registry:<host>` 已归一）」；T39-15 增加「`stale_outcomes_total` 若带标签其取值仅为封闭枚举」；T39-21 增加「计数指标序列数有界」；§7.2 第 7 条与测试对应。kind 不含 Host、stale 枚举有具名落点已关闭（未知值归 `other` 的 F05 断言仍不完整，见 P2-9）。
- [已关闭] ⑪(A-P1-8) R0.4 L113、L314、L489 — §1.1 明确现有 `negCache` 键为 `host|mode|CredGen`（`registryprivate.go:324`，仅 `LogicalHost`），§3.1 第 13 条硬约束必须收窄、不得保留 Host 维度负缓存，T38-04/T38-05/T38-16 覆盖。对 `:324` 的处置已关闭；但 `registryprivate.go:752` 的 `directBasic` 还有第二个 host-wide 键未点名，见新 P1-1。
- [已关闭] ⑫(B-P1-3) R0.4 L91、L759 — 两版均只跑存量 22 个 `Benchmark*`、不新增 benchmark，避免基线树缺 3.5.39 符号。新 benchmark 依赖问题关闭；但 L759 对 22 个存量 benchmark 的覆盖声明不实，见新 P1-2。
- [已关闭] ⑬(B-P1-4) R0.4 L680、L791 — 统一元数据落 `g7/candidate-meta.txt`；生成器 `candidate-manifest.txt` 保持只读逐文件清单格式、不追加元数据；`g8/candidate-manifest.txt` 路径已不存在（全文 grep 仅 `g7`）。
- [已关闭] ⑭(B-P1-5) R0.4 L733 — G4-12 明确「revert 冲突判该提交 FAIL（须拆分提交或给出可重放逆向 patch 并重测）」，不再「不算阻断」。
- [已关闭] ⑮(B-P1-6) R0.4 L417-418、L456-457、L841、L857 — 3.5.38 表 P4（C3 版本常量）后置 P3（G3 门禁），3.5.39 表 P6（D6）后置门禁行；明文「C1–C3 / D1–D6 完成后执行，报告绑定最终 HEAD」。版本提交前审查问题关闭（重复 P5 标签见 P2-6）。
- [已关闭] ⑯(B-P1-8) R0.4 L915 — §10 P1 标题改为「G1 计划冻结前闭环（可引用 G0 证据）」，与 G0 后于冻结启动、G1 入口判据一致。

### P2（首轮重点逐条）

- [已关闭] 基线三 SHA 未定义：R0.4 L38 定义为①代码基线 commit②任务书 SHA-256③任务书 Git Blob，并规定写入冻结记录不回填正文（按版本定义的残余歧义见 P2-8）。
- [已关闭] 证据目录 9 vs 10：R0.4 L92 改为「10 个证据目录 + `final/`：g0 g1 g2 g3 g4 g5-controlled g5-real g6 g7 g8 final」。
- [已关闭] 锚点：R0.4 L65 补 `config.go:357-360`、`:493`、`main.go:673`；本机核对全部存在（见已核实清单）。
- [已关闭] `Hint.Mode` 列表：R0.4 L201 列 10 个值；本机 grep 写入点确认 `single/stream/chunk/parallel/midparallel/head/race/hedge/handover_probe/pass` 全部存在（`auto/fixed` 属 `schedorder`/`crossconfig` 配置 Mode，非 `Hint.Mode`）。
- [已关闭] §2.5 停止条件冲突：R0.4 L273 改为「需要读取生产数据库或生产容器数据且无法用合成数据替代，或已开始读取但未获一次性书面许可」。
- [已关闭] `--tag/--baseline` 措辞：R0.4 L677 明确「调用必须显式传 `--tag`/`--baseline`，不得依赖脚本默认值；脚本默认值是否删除不在本任务书范围，如删须在 C3/D6 明列」。
- [已关闭] G4-01 `|| true`：R0.4 L722 改为先取 `gofmt` 输出与 RC（失败 `exit 1`），仅对 grep 无匹配分支 `|| true`。
- [已关闭] G4-11 白名单：R0.4 L732 改为「每提交只含 G1 计划冻结白名单 ∪ §8.1/§8.2 该提交允许写路径」。
- [已关闭] Dockerfile 替代：R0.4 L731 限定「只允许用临时 Dockerfile/构建副本（不入仓、不改 HEAD）构建并在证据写明替代原因」。
- [已关闭] `TestMetricsEndpointPublic` 措辞：R0.4 L268 与 L808 统一为「本任务书内禁止删除或改断言；若另有 DEC 批准改默认值，须另起任务书并显式授权测试变更」。
- [已关闭] D5 路径：R0.4 L455、L471、L853 明确 D5 落 `docs/3.5.39-metrics-compat.md`，§8.2 增允许写路径列。
- [已关闭] realm allowlist 信任边界：R0.4 L263（未提及清单）与 L278（停止条件 7）显式列入「修改 realm allowlist（代码默认值或生产配置）」属信任边界，本任务书不授权。
- [已关闭] R0.2 丢失条款：R0.4 L44 恢复「禁止在送审稿中臆造任务书 SHA、代码文件 Blob、测试结果和行号；未实测项标 NOT_VERIFIED」；L80、L660 恢复只读 worktree/只读访问；L81 恢复「G1 冻结前允许按 G0 证据调整测试矩阵但须登记原因与覆盖映射」。工具链 tarball sha256 常量未恢复，见 P2-12。
- [已关闭] G3 报告路径：R0.4 L596 要求报告落 `g3/review-*.md` 并绑定最终 SHA；L660 规定 g1 复审报告路径。
- [已关闭] T39-22/23/27 回填：R0.4 L480、L556/557/561、L655 均标注枚举/兼容方案在 G1 计划回填并登记；L392、L821 给出依据。
- [已关闭] `-p 1`：R0.4 L700 明文说明多包默认并行并要求 `-p 1`；G4-04/05/06（L725-727）均含 `-p 1`。
- [已关闭] crossrun 锚点：R0.4 L525 的 ring `crossrun.go:44-85`、`recordCrossRun :88-98`、`CrossRunState.Outcome` 注释 `:25` 本机核对存在（`recordCrossRun` 确在 88，`Outcome` 注释在 25）。
- [已关闭] test-only 归档：R0.4 L675、L688 改为归档原件副本到 `g4/test-only-orig/` 并登记进 `g4/SHA256SUMS`。
- [已关闭] `p0_test` 参数：R0.4 L688 明确 F07 可改 `TestSourceCandidatesHistogram` 调用参数与期望值、保留测试名与断言结构，原件归档。

---

## 二、R0.4 新发现

- [P0-1] L727（G4-06 正式命令）— **正式 `-count=20` 命令漏掉全部包参数，会退化为只在仓库根包跑、具名测试 0 命中仍 RC=0 的假绿门** — 单轮命令写 `"$GO" test -p 1 -run "$NAMED_RE" -count=1 ./internal/gateway ./internal/scheduler ./internal/store ./internal/metrics ./internal/api ./internal/runner ./internal/version`，而同一格「正式」命令只写 `"$GO" test -p 1 -run "$NAMED_RE" -count=20 -timeout <T>`，无任何 `./...` 或包列表。仓库根包只有 `main_r4_test.go`，`$NAMED_RE` 指向的 51 个新增具名测试都在 `internal/*`；按字面执行时根包无匹配测试，`go test` 输出 `[no tests to run]` 且 RC=0，满足「正式 RC=0」判据，G4-06 实际零覆盖。 — 修法：正式命令补上与单轮相同的 7 包列表（或抽成 `PKGS=...` 变量两处共用），并在判据增加「`-json`/`-v` 统计显示至少 N 个具名测试实际 RUN（非 `[no tests to run]`）」。

- [P1-1] L113、L314（并涉 L610、L900）— **`negCache` 有两个 host-wide 写入点，R0.4 只点名 `:324`，`directBasic` 的 `:752` 未纳入收窄范围，Host-wide 负缓存可能残留，P0-05 无法诚实勾选** — 本机 `grep -n 'negKey :=' internal/gateway/registryprivate.go` 实测两处：`:324` `fmt.Sprintf("%s|%s|%d", normalizeHostKey(policy.LogicalHost), mode, policy.CredGen)`（Bearer 路径）与 `:752` `fmt.Sprintf("%s|basic|%d", normalizeHostKey(policy.LogicalHost), policy.CredGen)`（`directBasic` 路径，`policy.LogicalHost` 同样不含 repository/realm/scope）。§1.1 L113 只以 `:324` 说明「现有 negCache 键」，§3.1 第 13 条也只要求收窄 `registryprivate.go:324` 的键；若实施者按字面只改 `:324`，`directBasic` 仍保留 host-wide 负缓存，直接违反 §2.1/§2.3 与 §10 P0-05。 — 修法：§1.1 L113、§3.1 第 13 条、§6.1 G0 第 4 项同时列出 `registryprivate.go:324` 与 `:752` 两个键（`host|mode|CredGen` 与 `host|basic|CredGen`）；T38-04/T38-05 的「必须断言」明确要求同时覆盖 Bearer 与 `directBasic` 两条路径的同 Host 不同 Repository/凭据隔离。

- [P1-2] L759（§6.7 G6 benchmark 覆盖声明）— **「现有 22 个已覆盖 `ReportOutcome`/`SourceResult`/`SourceCandidates`/registry 私有认证路径」不成立：22 个存量 benchmark 无一调用 `metrics.SourceResult`、`metrics.SourceCandidates` 或 `ReportOutcome`；F05/F07 热路径在 G6 无任何基准覆盖** — 本机逐文件 grep 8 个含 benchmark 的 `*_test.go`：无 `metrics.SourceResult`/`metrics.SourceCandidates`/`ReportOutcome` 调用；`BenchmarkRegistryCandidates300` 调的是 `st.SourceCandidates("docker")`（`internal/store` 的 Store 方法），不是 `metrics.SourceCandidates`。仅 `BenchmarkRegistryPrivateBypass`/`BenchmarkRegistryAnonymousCacheHit` 覆盖 F02 的 registry 私有认证路径。§3.4 L364「保留 `metrics.SourceResult` 现有签名不变（避免改动既有 benchmark 与调用点）」的理由也与事实不符（无既有 benchmark 调用它）。按现稿冻结，G6 可以 PASS 而 F05（`SourceResult` 加 stage/error_code 维度）与 F07（`SourceCandidates` 加 mode/kind 维度）的每请求热路径变化完全未被测量。 — 修法（二选一并冻结）：(a) 增加一个只调用基线已存在导出的 `metrics.SourceResult(kind,res,code,mode,d)`/`metrics.SourceCandidates(n)` 的 `_test.go` benchmark（§3.4 已保证签名不变，基线树可编译），作为候选树内独立 test-only 提交并在基线 worktree 放同字节文件，两树用 `sha256sum` 核对；(b) 不改 benchmark 清单，但删掉「已覆盖 ReportOutcome/SourceResult/SourceCandidates」的错误声明，并在 G1 计划与 G6 报告登记「F05/F07 热路径无基准覆盖」的残余风险及所有者裁决。同时修正 L364 的签名保留理由。

- [P2-1] L777-784、L789（§6.8 归属键）— **归属键 `find` 命令仍纳入 gitignored 构建产物，G4-09 产出的 `dist/mirror-lens` 含时间戳 `BuildDate`，同提交两次构建字节不同，`code_digest` 不可复算/可能漂移** — 本机 `.gitignore` 含 `dist/`、`mirror-lens`、`data/`、`*.db`；`find . -path ./.git -prune -o -path ./docs/evidence -prune -o -type f` 不读 `.gitignore`，会把 G4-09 的 `dist/mirror-lens`（`-X ...BuildDate=$(date -u ...)` 每次变化）、`data/`、`*.db` 等纳入。L784 声称「归档树 T2 与 T1 仅差 `docs/evidence`，代码摘要同为 Z」，但二进制重建/清理会改变摘要。L789 的二进制清理清单只列 `*.test`/`*.bin`，不含 `dist/mirror-lens`。 — 修法：归属键命令显式 prune 构建产物目录（至少 `-path ./dist -prune`、`-path ./data -prune` 及忽略文件），或改用 `git ls-files -z -- . ':(exclude)docs/evidence' | xargs -0 sha256sum | sha256sum`（G4 入口要求干净树，tracked 文件集稳定）；同时把 `dist/mirror-lens` 纳入 L789 的「登记 SHA 后精确删除」清单或明文保留策略。

- [P2-2] L727、L618（G4-06 超时细节）— `-timeout <T>` 写成裸数字/占位符：Go `flag.Duration` 需要单位（应写 `${T}s` 或 `${T}s` 换算后的 `Xm`）；`ceil5(...)` 未定义（是向上取整到 5 秒、5 分钟还是 5%？）；§6.1 第 12 项 G0 实测命令未带 `-run`，与 G4-06 单轮命令带 `-run "$NAMED_RE"` 不同，且 G0 时新增具名测试尚不存在，基线 ELAPSED 与候选实际 `-run` 子集不是同一工作负载。 — 修法：定义 `ceil5`（如「向上取整到 5 秒」），命令写 `-timeout "${T}s"`；在 §6.1 第 12 项与 G4-06 统一 ELAPSED 测量命令（是否带 `-run`、包集、基线还是候选测量；若用基线全包无 `-run` 作为上界需写明），并说明新增测试加入后 `T` 是否需在 G1 重新校验。

- [P2-3] L730（G4-09）— `-ldflags "-s -w -X …/internal/version.Commit=... -X …/internal/version.BuildDate=..."` 的 `…` 是未替换的占位符，不是合法 import path，按字面复制 `go build` 的 `-X` 会找不到符号；真实模块路径为 `github.com/zggnh12345/mirror-lens/internal/version`（`go.mod` 与 `version.go:18-20` 注释均给出）。 — 修法：把 `…` 替换为完整模块路径。

- [P2-4] L569-580（§5.7，被 L728 G4-07 引用）— `EVD=docs/evidence/3.5.38/g4` 写死 3.5.38；3.5.39 执行 G4-07 时产物会落进 3.5.38 证据根，且脚本只算 `missing-38`、没有 `missing-39` 与「3.5.39 仍保留 3.5.38 的 24 项」断言；`"$GO"` 在 §5.7 片段内未定义（依赖 §6.5 前置）。 — 修法：`EVD=${EVD:-docs/evidence/3.5.38/g4}` 或按 `VER` 取根；补 `named-39.names.txt`/`missing-39.txt` 与 3.5.39 下对 3.5.38 24 项的 `comm -23` 检查；写明须先执行 §6.5 公共前置。

- [P2-5] L821（§7.2 第 8 条）对 L906（§10 P0-11）、L74（§0.4 第 2 条）— §7.2 说 F07 兼容方案由「G1 计划必须冻结其一」，但同句又要求「若选改旧指标，须在 §7.2 登记迁移说明」；§7.2 属冻结任务书字节，冻结后回填违反 §0.4「冻结后字节不变」。§10 P0-11 又写「F07 兼容方案已冻结」，与 §7.2 仍留 G1 选择矛盾。 — 修法：把登记位置改为 `docs/3.5.39-plan.md`（G1 计划）并在 P0-11 改为「F07 兼容方案在 G1 计划冻结（§7.2 给选项与约束）」。

- [P2-6] L455-457（§4.4）与 L414-418（§4.1）— §4.4 出现两个「P5」：`P5 | 指标文档与兼容说明 | D5` 与 `P5（门禁） | 全量观测回归和独立审查（G3）`，阶段编号重复；§4.1 表行顺序为 P4(C3) 在 P3(门禁) 之前（L410 已写「按提交编号执行」，但行序仍易误读）。 — 修法：门禁行改称 `P7/G3（门禁）` 或并入 P6 说明；§4.1 把 P3 行放到 P4 前或显式标注「按提交编号 C1→C2→C3 执行，P3 为 C3 后门禁」。

- [P2-7] L759（§6.7 第 2 项）— 「两树同一份测试源码逐字节一致，无需 cherry-pick」表述不准确：候选树新增 51 个具名测试（`*_test.go`），两树测试源码整体不可能逐字节一致；若 F02/F05/F07 的新测试被加入已含 benchmark 的文件（如 `privateauth_test.go`、`parallel_test.go`），连 benchmark 所在文件也会不同。 — 修法：改为「benchmark 所在测试文件（清单由 G1 冻结）在两树逐字节一致；若新增测试写入这些文件须改为独立 `*_test.go` 并用 `sha256sum` 核对 benchmark 文件」。

- [P2-8] L38（§0.2 基线三 SHA）— 定义①写死「代码基线 commit（`v3.5.37^{commit}`）」；3.5.39 的冻结记录（L12、L73、L845）基线是 3.5.38 候选 commit，按字面会填错①。 — 修法：改为「①代码基线 commit（3.5.38 为 `v3.5.37^{commit}`；3.5.39 为 3.5.38 候选 commit）」。

- [P2-9] L538（T39-14）对 L374、L816（§3.4/§7.2）— §3.4 要求「标签只允许有限枚举；未知值归 `other`」，但 T39-14 只断言旧指标不变、新指标 `kind` 封闭且不含 `:`，未显式断言未知 `stage`/`error_code`/`kind` 落 `other`（F07 的未知 mode 由 T39-24 覆盖，F05 无对应断言）。 — 修法：在 T39-14 的「必须断言」补「未知 stage/error_code/kind 归一为 `other` 且不新建标签」，不改变 24/27/51 分母。

- [P2-10] L729（G4-08）— `scripts/check-version.sh --ref-type branch --tag release/$VER`：本机读脚本确认 `ref_type=branch` 分支完全不校验 `--tag`（只读 `const Version` 并输出），`--tag` 参数是 no-op；判据「脚本输出 `$VER` 且 RC=0」实际只验证常量可读，未验证分支名/tag 与版本一致。 — 修法：写明 branch 模式只验证常量；若需 tag 一致性校验，应在候选本地 tag `v$VER` 建立后用 `--ref-type tag --tag v$VER`，或删去误导性的 `--tag release/$VER`。

- [P2-11] L795-796（§6.9 G8 清理）对 L867-871（§8.4 回滚点）— G8 清理项要求「临时镜像（`docker rmi`）」但未区分候选镜像 `mirror-lens:<ver>-cand`；§8.4 又要求回滚点验证时 `docker image inspect` 可得。若把候选镜像当临时镜像删除，回滚点失效。 — 修法：§6.9 明确「候选镜像保留至回滚点验证/交付完成，只删中间构建镜像」或规定先验证回滚点再清理并记录顺序。

- [P2-12] L39、L616（对首轮 B-P2-1 的 R0.2 回归残余）— R0.2 的工具链 tarball sha256 常量 `65efbc80…` 未恢复到 §0.2/§0.5；R0.4 只保留「G0 核实工具链下载来源与 sha256 校验」的要求。若目的是固定工具链，G0 记录即可；若要冻结常量，应显式登记。 — 修法：在 §0.2 工具链行或 §0.5 冻结常量表补 tarball sha256（以 G0 实测为准），否则明文说明「由 G0 记录、不在任务书冻结」。

---

## 三、已核实（本机只读实跑/回源）

- 仓库：HEAD `8a848c905175037059776df90008ba06be101378`（`release/3.5.38`），`git status --short` 空；`v3.5.37` = `55aa964bef6bdacef2730e6c18cabe5b4a387034`；任务书 sha256 与同名 `.sha256` 一致（`b06b0931…`）。
- 工具链：`go.mod` 声明 `go 1.27.3`；`/opt/data/tools/go/bin/go version` = `go1.27.3 linux/amd64`，同目录 `gofmt` 可执行；系统 PATH 无 `go`/`gofmt`（`command -v` 无输出）。
- TMPDIR 实测：`/opt/data` 为 btrfs；`TMPDIR=/opt/data/cache/scratch go test -run 'TestMigrateModePreserved$' -count=1 ./internal/config` 复现 FAIL（`migrate_test.go:464: 迁移后权限 = 700，期望 640`，RC=1），`TMPDIR=/tmp` 同命令 ok（RC=0），与 §0.2 L41 一致。
- §5.7 抽取命令实跑（EVD 换 /tmp）：`n38=24`、`n39=27`、合计 51；TSV 24/27 行；ID 与测试名均无重复；51 个名字与仓库现有 `func Test*` 无碰撞；`go test -list '^Test' ./...` 输出 2543 个测试名（1.9s），`comm -23` 在 `sort -u` 后正常输出缺失集（当前基线缺全部 24 个，属预期）。
- 存量 benchmark：`grep -rn '^func Benchmark' --include='*_test.go' .` = 22；8 个含 benchmark 的文件均无 `metrics.SourceResult`/`metrics.SourceCandidates`/`ReportOutcome` 调用；`BenchmarkRegistryCandidates300` 调 `st.SourceCandidates`（Store）。
- 3.5.37 非测试 Go 命中当前 2 条：`internal/gateway/handover_controller.go:3`（注释）、`internal/version/version.go:13`（常量）；改常量后仅剩注释，G4-08 的注释过滤规则可覆盖。全仓 `--include='*.go'` 当前无 `3.5.38` 命中。
- 锚点核对（全部存在且语义相符）：`version.go:13` `const Version`、`Info()` `mirror-lens %s commit=...`；`release_target_test.go:9/19`（现名 `TestReleaseTarget3535`/`TestReleaseTargetRejectsBaseline3530`，正例 `Version != "3.5.37"`）；`main_r4_test.go:9-13`；`handover_controller.go:3`；`registryprivate.go:274` `policy.Allows`、`:324` 与 `:752` `negKey`、`negCache` base 30s/limit 5m 且 `blocked` 不清理过期条目；`config.go:357-360` `Metrics` 结构、`:493` 默认值；`main.go:673` `WithMetrics`；`api.go:1447` metrics handler、`:278` `guard(s.crossRuns)`；`metrics_test.go:14` `TestMetricsEndpointPublic`；`metrics.go:353` `SourceResult`、`:700` `SourceCandidates`、`:426-434` `CrossRun` 封闭 outcomes（`:428`）、`:1124-1127` 旧指标导出；`scheduler.go:129-139` 事件结构（`Token` 在 137）、`:1401-1414` `noteStaleOutcome`（`staleEventMax=256` 在 1404）、`:1424`/`:1575` `SourceResult`、`:1363-1371` `Hint`；`parallel.go:1124` `preflightStatusIsSourceFailure`、`:1539` `ReportOutcome`；`replica.go:847-866`（`:851` `Outcome:"fail"`、`:857-862` 配置错误、`:864` `len(targets)<2`）；`sources.go:1178` `PruneSourceEvents()` 无返回值且 `_, _ = s.db.Exec`；`runner.go:756-761` 每日清理块；`crossrun.go:88-98` `recordCrossRun`、`:25` `Outcome` 注释；`crossregistry.go:118`；`index.html:1084/1086/2200`；`Dockerfile:23-25` ARG、`:26-29` LABEL；`gen_candidate_identity.py:76/78` 默认值；`p0_test.go:40-57` `TestSourceCandidatesHistogram`；`lease.go:28-42` `LeaseKind`；`adapter.go:49` `registry:<host>` 注释；`auth.go:155-157` `auth_realm_denied_total`。
- `Hint.Mode` 写入点 grep 实测 10 值：`single`（gateway.go:1419/1443/1457）、`stream`（stream.go:694/954）、`chunk`（parallel.go:1370/1389）、`parallel`（parallel.go:1080/1085）、`midparallel`（midparallel.go:386/389）、`head`（registry.go:411-442）、`race`（registryrace.go:376）、`hedge`（gateway.go:1870）、`handover_probe`（handover.go:295）、`pass`（stream.go:1909/2033）；无 `mid`。
- 版本自指：全文 `R0.[0-9]` 均指向 R0.4（当前稿/取代关系）或 R0.5/下一版，无自指错误。
- 授权边界：§2.4 三张清单齐备，自决项覆盖受控验收/G6/回滚演练/证据归档/独立终审；realm allowlist 已列入未提及与停止条件。

## 四、NOT_VERIFIED

- 未执行全量 `go test ./... -p 1 -count=1 -timeout 10m`、`go test -race -p 1 ./... -count=1 -timeout 20m` 与 G4-06 7 包单轮，未实测其墙钟/ELAPSED 及是否满足 10m/20m。
- 未验证 Docker 守护进程、候选镜像构建、`docker image inspect` labels 与 G4-10/G5-real/G8 的容器事实。
- 未执行 `git ls-remote` 远端 tag/分支核验；未访问生产数据、生产容器、生产配置与线上 401 观测。
- 3.5.38 候选 commit 尚不存在，无法核验 3.5.39 实施基线绑定（L12/L708/L845）与 `v3.5.38-cand` 回滚点。
- 未验证未来 F02/F05/F07 新增测试会落在哪些 `*_test.go` 文件（影响 P2-7 的 benchmark 文件逐字节一致前提）。
- 未读取本轮另一位复审人报告 `review-taskbook-r0.4-b.md`（按独立复审要求）。
