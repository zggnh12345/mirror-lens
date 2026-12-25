VERDICT=CHANGES_REQUIRED
P0: 5 项 / P1: 8 项 / P2: 11 项

审核对象：docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.3.md（commit 6f8cd50，sha256 fe906af251e314914d473bd28cb2714e58cfdf3235fab3c08d6fe43bcc7c8aa8，与同名 .sha256 一致）。
审核线：B（实施可行性 F03–F07 / 门禁与证据交付闭环 / 旧稿 R0.2 回归）。只读审核，未改代码、任务书或提交；未读取 review-taskbook-r0.3-a.md。

## P0（门禁不可执行 / 交付不可闭环 / 丢失旧稿硬约束）

- [P0-1] 707（G4-06，关联 91）— G4-06 的超时不等式在本机基线上不可能成立：实测 v3.5.37 干净树 `TMPDIR=/tmp /opt/data/tools/go/bin/go test ./internal/gateway ./internal/scheduler ./internal/store ./internal/metrics ./internal/api -count=1` 单轮 RC=0、ELAPSED=262s（gateway 261.2s），20×262+600=5840 > 3600；正式命令 `-count=20 -timeout 60m`（3600s）本身也会先超时（需 ≈5240s）。判据写明「不成立即 FAIL 并停，不得私自放宽」→ G4 必红。 — 修法：按实测绑定 `timeout ≥ 20×ELAPSED + 余量`（把实测 ELAPSED 写进 §6.5，正式 `-timeout` 提到 ≥120m，或把 -count=20 改为具名/单包子集并把实测值与公式一起冻结），不得保留 3600s 上限。
- [P0-2] 709（G4-08）vs 666 — G4-08 要求「非测试 Go 代码 0 命中」`3\.5\.37`，而 §6.3 明确 `internal/gateway/handover_controller.go:3` 注释里的旧版本不改。实测该行被 `grep -rn '3\.5\.37' --include='*.go' . | grep -v _test.go | grep -v '^./docs/evidence'` 命中（1 行）→ G4-08 必然 FAIL，改注释又违反 §6.3。 — 修法：G4-08 排除注释行（如再 `grep -vE ':[0-9]+:[[:space:]]*//'`）并把该注释登记为已知命中；或把判据改为「非测试非注释 0 命中」。
- [P0-3] 673 — 要求 `g7/candidate-identity.json` 的 `candidate_code_digest` 等于 §6.8 的代码摘要，但两者算法与文件集不同：生成器摘要 = sha256(逐行 `relpath mode sha256` 清单)，§6.8 摘要 = sha256(全树 `sha256sum` 输出)。当前基线实测分别为 `c472829e427bcb3e51ead2de2b0f14f621baad0d29415aabf9f8c31cd4f243b7` 与 `4a87a40390a164aad872a36417acf2516becabdc5a074bc09bfbfa51a1fd01f5`，永远不等 → 每次都被判「身份漂移」，G2/G7 无法闭环。 — 修法：只保留一种权威代码摘要定义（建议以生成器 manifest 摘要为准并在 §6.8 引用），或两者分别命名、删除「必须相等」断言。
- [P0-4] 758（关联 771、812）— §6.8 归属键命令 `find . -path ./docs/evidence -prune -o -type f -print0 | sort -z | xargs -0 sha256sum | sha256sum` 未排除 `./.git`（实测纳入 2368 个 .git 文件）。提交 docs/evidence 会改变 `.git/index`、`.git/logs/HEAD` 与 objects，导致「docs-only 提交不移动代码摘要」（771/812）恒不成立，T1/T2 摘要必然不同。 — 修法：命令加 `-path ./.git -prune` 并注明只对工作树计算；或改用生成器清单摘要。
- [P0-5] 570-574（§5.7，被 G4-07 708 引用）— 抽取命令 cwd 自相矛盾：`F=docs/...` 是仓库根相对，输出 `g4/named-38.tsv` 是证据根相对；仓库根无 `g4/`，证据根无 `docs/...`，原样执行必报 `g4/named-38.tsv: No such file or directory`。 — 修法：统一输出路径（如 `OUT=docs/evidence/3.5.38/g4`）或写清先 `cd docs/evidence/3.5.38` 并改 `F=../../../docs/...`。

## P1（事实错误 / 测试不可落地 / 闭环矛盾）

- [P1-1] 664 — 正例断言写成「`Version != \"3.5.38\"`」，与同句 `strings.HasPrefix(Info(), "mirror-lens 3.5.38 ")` 互斥；按字面实现该测试必红（基线写法是 `if Version != "3.5.37" { t.Fatal }`）。 — 修法：改为「断言 `Version == \"3.5.38\"`（即 `if Version != \"3.5.38\"` 时失败）」，负例保持「`Version != \"3.5.37\"` 且 `Info()` 不含 `3.5.37`」。
- [P1-2] 709-712 — G4-08/09/10/11 的命令全部硬编码 3.5.38 / v3.5.37（版本常量、`check-version.sh --tag release/3.5.38`、`--version` 回读、镜像 tag、`git diff v3.5.37..HEAD`），而 §6 要求两版本分别跑全部门禁；3.5.39 按字面执行必 FAIL，且 3.5.39 的基线应为 3.5.38 候选 commit 而非 v3.5.37。 — 修法：§6.5 增加每版参数表（VER/OLDVER/BASE/IMAGE_TAG；3.5.38→3.5.38/3.5.37/v3.5.37，3.5.39→3.5.39/3.5.38/v3.5.38-cand），命令改用变量。
- [P1-3] 739（关联 421、460、366）— §6.7 只列 4 个新 benchmark，其中 `BenchmarkSourceResultWithStageLabels`、`BenchmarkSourceCandidatesWithModeKind` 依赖 3.5.39 才新增的符号（§3.4 的 `SourceResultStage`、F07 新标签/新签名）；又要求「候选树内独立提交 + 基线 worktree cherry-pick 同字节文件」，基线树（v3.5.37 或 3.5.38 候选）无这些符号 → 基线无法编译，G6 对照起不来。且 3.5.38 的 C3 行（421）未给任何 benchmark 名，4 个全是 3.5.39 特性。 — 修法：按版本分别冻结 benchmark 清单；要求新 benchmark 只调用基线已存在的入口（如 ReportOutcome/SourceCandidates 旧签名）度量热路径，或明文规定新增项只在候选树构建/对照只跑存量项。
- [P1-4] 672/764/841 — 候选清单路径三处不一致：672、764 写 `g7/candidate-manifest.txt`，841 写 `g8/candidate-manifest.txt`；且生成器 `scripts/gen_candidate_identity.py` 已把 `candidate-manifest.txt` 定义为逐文件清单（`<relpath> <mode> <sha256>`，摘要即其内容哈希），672 要求在其头部追加 `tag=…/commit=…`、764 要求同文件含 10 个元数据字段，会破坏清单格式与摘要可复算性。 — 修法：固定一个路径（建议与 3.5.37 惯例一致的 `g8/candidate-manifest.txt`，或新建 `g7/candidate-meta.txt`），生成器文件保持只读格式，元数据单独成文并互相引用。
- [P1-5] 713（G4-12）— 「冲突记 `git revert --abort` 并登记不算阻断」与 §6.2 G2 判据「独立可 revert」（589）、§12 ③ 冲突：无法干净 revert 的提交就是不可独立回退，却仍可 PASS。 — 修法：冲突判该提交 FAIL（要求拆分提交或给出可重放的逆向 patch 并在 `g4/rollback.log` 记录 build/test），不要「不算阻断」。
- [P1-6] 416-421（§4.1 P3/P4）vs 590（G3）— 顺序表把 P3「测试、回归、独立审查」排在 P4「版本常量更新 C4」之前，而 G3 判据要求复核「报告绑定最终 SHA」；C4 之后 HEAD 改变（version.go 与测试文件），G3 报告无法绑定最终候选。 — 修法：把独立复核移到 C4 之后，或明文要求 C4 后重跑 G3 并另存报告（与 715「版本常量改动后重跑全门禁」一致）。
- [P1-7] 936（§12 ⑥）vs 732、938 — ⑥ 把 `REAL_ACCEPTANCE_BLOCKED` 写成 G5 项的替代分支（「G5 真机逐项 PASS（否则 `REAL_ACCEPTANCE_BLOCKED` 逐项登记）」），字面可读成 G5 阻塞也算满足合取门，与 §6.6「BLOCKED 不得写 PASS、不得据此宣称可发布」和 938 冲突。 — 修法：⑥ 改为「G5 真机逐项 PASS；若 BLOCKED 则 `CANDIDATE_READY=false` 并逐项登记原因」。
- [P1-8] 895（P1-07，关联 203、394）— §10 P1 清单标题为「冻结前应闭环」，P1-07 要求「F07 mode/kind 枚举全集已冻结」，但 §1.6/§3.6 明确枚举由 G0 枚举写入点、G1 冻结；G0 在 R0.3 冻结后才开始（§11 G0 NOT_STARTED），且 G1 入口判据是「P0/P1=0」（588）。冻结时 P1-01/02/06/07 均依赖 G0 证据，无法闭环。 — 修法：把 §10 P1 清单标明为「G1 计划冻结前闭环（可用 G0 证据）」，或把 P1-07 等改为「G0 已枚举、G1 计划冻结」。

## P2（措辞 / 改进）

- [P2-1] 旧稿回归（R0.2 → R0.3）— 丢失以下旧稿条款且未见替代：R0.2 §0.2「禁止在送审稿中臆造任务书 SHA、代码文件 Blob、测试结果和行号」；R0.2 工具链 tarball sha256 `65efbc80fdc1fa2cd2631cad5b481777a68e8725f34e89f50fc6ac714e379b40`；R0.2 §6.2「每条审查线必须使用只读 worktree」；R0.2 §5「冻结前可按 G0 证据调整测试但须登记原因与覆盖映射」。 — 修法：在 §0.4/§5 恢复对应硬约束（至少恢复「禁止臆造」与只读 worktree 要求）。
- [P2-2] 88 vs 754 — §0.5 说证据根「`g0..g8` 九目录（含 g5-controlled、g5-real）」，§6.8 实际列 10 个目录（g5 拆两份）。 — 改为「10 个目录」。
- [P2-3] 590 / §6.4 — G3 独立复核报告落盘路径未规定（evidence-layout 要求 `g3/review-*.md` + verdict），G3 判据只说「输出 VERDICT 与 RELEASE_READY」。 — 补 `g3/` 路径与文件名规则。
- [P2-4] 558-563、396-399 — T39-22/23/27 的「必须断言」依赖 G1 才冻结的 mode/kind 字面量或「§7.2 冻结方案」，而 §7.2 并无 F07 兼容方案；冻结时无法机械核对断言。 — 表内标注「枚举/方案由 G1 计划冻结后回填」，并把 §7.2 的 F07 兼容条目补上。
- [P2-5] 702（G4-01）— `out=$("$GOFMT" -l . | grep -v '^vendor/' || true)` 仍会吞掉 gofmt 自身运行失败（RC≠0、stderr 报错时 stdout 空 → `test -z` 通过）；skill 要求别用 `|| true` 吞失败。 — 先取 gofmt 输出与 RC、仅对 grep 无匹配（RC=1）放行。
- [P2-6] 692、707 — §6.5 说「串行（同一机不并发跑 go test）」，但 G4-04/G4-06 未加 `-p 1`（单次 `go test` 多包仍按包并行）；G4-06 判据要求日志头记「完整 `-run` 模式」，而该命令无 `-run`。 — 补 `-p 1` 或改写「串行」措辞；日志头记 argv 即可。
- [P2-7] 420-421、459-460 — §4.1/§4.4 表行顺序把 P4(C4)/P6(D7) 排在「G6 前置 C3/D6」之前，与约束「放版本 bump 之前」相反（编号 C3<C4、D6<D7 本身正确）。 — 调整表行顺序或注明按提交编号执行。
- [P2-8] 527（T39-06）— `internal/gateway/crossrun.go:88-98` 实际是 `recordCrossRun`（ring 在 44-85）；另 `CrossRunState.Outcome` 注释「ok / fallback / fail」在 crossrun.go:25 也需同步。 — 补准锚点并登记注释同步。
- [P2-9] 667 — 「把原件字节登记进 `g4/SHA256SUMS`」与 evidence-layout 的 `SHA256SUMS` 语义冲突：该文件只存哈希且供 `sha256sum -c` 校验证据树，混入代码文件哈希会让校验失败；「登记字节」也不等于归档原文件。 — 归档原件副本到 `g4/test-only-orig/` 并在 SHA256SUMS 登记副本。
- [P2-10] 680 — 3.5.39 的 p0_test 兼容写「保留测试名与其余断言」，但若 F07 改 `SourceCandidates` 签名（T39-22/23 需 mode/kind），p0_test 的调用参数也要改，不只是期望值；test-only 归档步骤也只写在 3.5.38 段。 — 明文「可改调用参数与期望值，保留测试名与断言结构」，并在 3.5.39 段引用归档步骤。
- [P2-11] 711（G4-10）— 「基础镜像拉取失败时按 `FROM <本地上版镜像>` 方案」需改 Dockerfile，但 Dockerfile 不在任何提交白名单（§4/§8），会触发 G4-11「每提交只含白名单」并改变代码摘要。 — 明确该替代只允许在临时 worktree/本地构建副本进行并登记，或预先把 Dockerfile 纳入白名单提交。

## 已核实（实跑/回源）

- 具名测试抽取（§5.7 awk 命令，仅输出目录改为 /tmp）：n38=24、n39=27、合计 51、无重名；51 个名字与仓库现有 `func Test*` 无碰撞。§0.5 计数 24（17+7）/27（6+8+7+6）与 §5.1–5.6 一致。
- R0.2 sha256 = 4cf8d447…93d4（与 R0.3 头部引用一致）；R0.3 sha256 = fe906af2…aa8（与 .sha256 文件一致）。
- 基线 `v3.5.37` = 55aa964bef6bdacef2730e6c18cabe5b4a387034；当前分支 release/3.5.38；origin 存在；go.mod 声明 go 1.27.3；`/opt/data/tools/go/bin/go` = go1.27.3 linux/amd64，gofmt 同目录可执行。
- TMPDIR 事实：`/opt/data` 为 btrfs，`TMPDIR=/opt/data/cache/scratch go test -run 'TestMigrateModePreserved$' ./internal/config` 实跑 FAIL，报错 `migrate_test.go:464: 迁移后权限 = 700，期望 640`（与 §0.2 描述一致）。
- `.github/workflows/test.yml`：gofmt / `go vet ./...` / `go test ./... -count=1 -timeout 10m` / `go test -race -p 1 ./... -count=1 -timeout 20m`；G4-01..05 与之一致（G4-04 多 `-json`，G4-01 用 `gofmt -l . | grep -v '^vendor/'`，语义等价）。
- 代码锚点逐条回源：sources.go:1178 `PruneSourceEvents()` 无返回值且 `_, _ = s.db.Exec`；runner.go:756-761 每日清理块（`_ =` 丢弃 Prune/PruneBlobFailures）；parallel.go:1124 `preflightStatusIsSourceFailure`、:1539 `ReportOutcome`；replica.go:857-862 配置错误 fail、:864 `len(targets)<2` 早退、:278 `registry:` 拼接；crossrun.go:88-98 recordCrossRun；metrics.go:353 SourceResult、:700 SourceCandidates、:1124-1127 旧指标导出、:426-434 outcomes 封闭集；scheduler.go:129-139 事件结构（Token 在 137）、:1401-1414 noteStaleOutcome（staleEventMax=256 在 1404）、:1363-1371 Hint（Mode single/stream/chunk）、:1424/:1575 SourceResult 调用点；api.go:278 `/api/cross-runs` guard、:145 metrics 挂载；crossregistry.go:118 crossRuns；index.html:1084/1086/2200 outcome 展示；config.go:493 Metrics 默认值；metrics_test.go:14 `TestMetricsEndpointPublic`；Dockerfile:26-29 labels；gen_candidate_identity.py:76/78 默认值、:126-141 identity JSON 无 commit；main_r4_test.go:9-13；p0_test.go:40-58 `TestSourceCandidatesHistogram`（无标签断言）；lease.go:29-43 LeaseKind→normal/handover；adapter.go:49 `registry:<host>` 注释。
- 调用点完整性：`metrics.SourceResult` 生产调用恰 2 处（scheduler.go:1424、1575）；`ReportOutcome` 外部生产调用 5 处（gateway.go:1443/1457/1935、parallel.go:1539、registryrace.go:488、fakeip_errors.go:44，其中 gateway 3 处与 §1.4 一致）；`metrics.SourceCandidates` 调用点 gateway.go:1159/1215 与 §6.7 一致；`StaleOutcomeEvents` 无生产消费者（仅测试）；`api.Server` 持有 `sch *scheduler.Scheduler`（F06 API 可直接取快照，无需新增依赖）；F04 的 `crossRegistryManifest` 在 `replicaEligible` 早退后才创建 rec，与「未进入 CrossRun 不补记 noop」相容。
- 既有测试冲突登记：release_target_test.go / main_r4_test.go 在 §6.3（664-665）登记；p0_test.go:40-58 TestSourceCandidatesHistogram 在 §6.3（680）登记。全仓检索未发现其他测试断言受影响面（无测试调用 PruneSourceEvents；无测试断言 replica outcome；metrics/crossrun_test.go 只断言未知 outcome→other，新增 noop 不破坏）。
- 存量 benchmark = 22（`grep -rn '^func Benchmark' --include='*_test.go' .` 实跑 22）。
- 证据目录/清单口径：g2 九列、g4 JSON 字段（含 code_digest/environment 白名单/files）、MANIFEST.txt、SHA256SUMS 覆盖嵌套清单排除自身、二进制不进 evidence —— 与 evidence-layout.md 一致；g5 拆 g5-controlled/g5-real 与 real-machine-acceptance.md 一致；G8 清理项覆盖容器/卷/镜像/网络/进程/端口/worktree/临时副本。

## NOT_VERIFIED

- 未跑全量 `go test ./... -count=1 -timeout 10m` 与 `-race -p 1 ./... -count=1 -timeout 20m` 的墙钟（只实测了 G4-06 的 5 包单轮 262s）；G4-04/05 是否在时限内未实测。
- 未验证 Docker 守护进程可用性、镜像构建、生产容器 `mirror-lens` 是否存在及其镜像身份（G4-10/G5-real/G8 相关事实）。
- 未验证 `docs/evidence/3.5.38/g1/review-taskbook-r0.3-a.md` 的内容（独立审核，不读取）。
- 未验证 G6 4 个新 benchmark 能否在基线已有 API 上实现（属设计选择，取决于 P1-3 的修法）。
- F02 状态机可行性、安全不变量与 anchor 真实性（A 线范围；仅核对了 §0.2/§0.3 所列与 F03–F07 相关锚点）。
- 未验证远端 `git ls-remote` 结果与 CI 实际 Go 版本安装（G0 项）。
