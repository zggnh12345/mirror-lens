VERDICT=CHANGES_REQUIRED
P0: 1 项 / P1: 8 项 / P2: 13 项

审核对象：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.3.md`（commit `6f8cd50`，sha256 `fe906af251e314914d473bd28cb2714e58cfdf3235fab3c08d6fe43bcc7c8aa8`，与 `R0.3.sha256` 一致；送审稿未冻结）。
审核线：A（安全不变量 + 锚点真实性 + 冻结自洽清单），只读。基线 `v3.5.37` = `55aa964bef6bdacef2730e6c18cabe5b4a387034`（本机实测），当前分支 `release/3.5.38`。
对照旧稿：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.2.md`。

---

## P0（1 项）

[P0-1] 位置 L673 与 L758（并涉 L126-143 脚本事实、L671） — **候选身份摘要与证据归属键被写成同一个值，但两者算法不同、恒不相等，G7 身份绑定门在冻结后必然无解**。L673 要求 `g7/candidate-identity.json` 的 `candidate_code_digest`「必须等于 §6.8 的代码摘要（排除 docs/evidence 的全树 sha256 聚合）」；而 L758 的 §6.8 代码摘要是 `find . -path ./docs/evidence -prune -o -type f -print0 | sort -z | xargs -0 sha256sum | sha256sum`（除 `docs/evidence` 外**全树所有文件**，在仓库内运行时含 `.git/` 与 `dist/` 等产物，单行聚合）。实测 `scripts/gen_candidate_identity.py` 的 `digest`（L108-119）是 `SHA256(每行 "relpath mode file_sha256" + "\n" 拼接)`，只收录 L21-48 白名单后缀/基名，显式排除 `.git`（L18、L53）、`.tar/.bin/.test` 等（L20、L57-58），且每行带 mode 列。两者输入集合、编码格式、聚合层级均不同，同一棵树永远算出两个不同值；按字面执行 G7 的「代码摘要归属键成立」与 §12 ⑧ 永远 FAIL，或迫使实现者伪造 JSON 字段/私自改脚本（C4 允许写该脚本但未定义改法，见 P2-7）。属于冻结自洽无法成立。
修法（二选一，冻结前定死）：(a) 承认两种键并在 L673 改写为「`candidate_code_digest` 按 `gen_candidate_identity.py` 的 manifest 算法复算，与 §6.8 归属键 `code_digest` 分别登记、互不换算」，§6.8/§12 ⑧ 同步加列；或 (b) 统一为 §6.8 的 `find` 聚合命令，在 §6.3 C4/D7 明确 `scripts/gen_candidate_identity.py` 的改造范围（并说明候选树无 `.git` 时 `find` 口径）与重算流程。无论哪种，把两个值在 `g7/candidate-manifest.txt` 分字段命名，禁止同名同值。

---

## P1（8 项）

[P1-1] 位置 L664（§6.3 C4） — **3.5.38 正例版本身份断言写反**：要求正例 `TestReleaseTarget`「断言 `Version != "3.5.38"` 且 `strings.HasPrefix(Info(), "mirror-lens 3.5.38 ")`」。两个断言互斥——`Info()` 前缀含 `3.5.38` 时 `Version == "3.5.38"`，`Version != "3.5.38"` 必假，按字面落地该测试在 3.5.38 树上必红（G4-08/全仓 test 必 FAIL）。基线现测 `internal/version/release_target_test.go:11-18` 正例是 `Version != "3.5.37"`（等价于要求等于 3.5.37）。3.5.39 段 L679 只写「正例 3.5.39」未复述该错句，进一步说明是 3.5.38 段笔误。
修法：L664 改为「断言 `Version == "3.5.38"`（或沿用基线 `!= "3.5.37"`）且 `strings.HasPrefix(Info(), "mirror-lens 3.5.38 ")`」，并与 L679 统一措辞。

[P1-2] 位置 L709（G4-08）与 L666（§6.3） — **版本门机械判据与同稿保留注释直接冲突，门必红**：L666 明确「注释里引用的旧版本（`internal/gateway/handover_controller.go:3`）不改」；实测该行内容为 `// 3.5.37 P1-b 整改：单流 A1 前沿交接控制器。`，而 L709 G4-08 命令 `grep -rn '3\.5\.37' --include='*.go' . | grep -v _test.go | grep -v '^./docs/evidence'` 的判据是「非测试 Go 代码 0 命中」。C4 把 `internal/version/version.go:13` 改成 3.5.38 后，该 grep 仍剩 `handover_controller.go:3` 1 条命中（本机实测：当前 2 条，改常量后 1 条），「0 命中」永不成立。
修法：G4-08 判据改为「非测试 Go 代码命中仅允许 `internal/gateway/handover_controller.go:3` 注释行（白名单显式列出，`comm -23` 差集为空）」或命令加 `grep -v '^./internal/gateway/handover_controller.go:3:'`，并在 §6.3/§6.5 两处同步同一白名单。

[P1-3] 位置 L707（G4-06） — **`-count=20` 定向范围漏掉本轮必改包**：G4-06 单轮与正式命令只跑 `./internal/gateway ./internal/scheduler ./internal/store ./internal/metrics ./internal/api`。3.5.38 的改动包按 §4.3/§4.1 还含 `internal/runner`（F03 接线，`runner.go:756-761`）与 `internal/version`（C4 版本常量与改名测试）。skill `references/taskbook-freeze-checklist.md` 第 6 条要求「定向范围必须包含本轮所有改动包，漏掉必改包等于最高风险改动最少重复验证」。
修法：命令与判据改为按版本取包集（3.5.38 增 `./internal/runner ./internal/version`；3.5.39 保持现五包并核对 D1–D7 写路径），或在 §6.5 写明「包集 = 本轮 §8 提交表全部触及包，G4 前用 `git diff --name-only <base>..HEAD` 生成并归档」。

[P1-4] 位置 L708（G4-07）与 L570-575（§5.7） — **具名集差集命令按字面不可执行**：§5.7 产出的是**未排序的两列** TSV（`ID<TAB>TestName`，按 ID 序，实测 `named-38.tsv` 前 3 行不是字典序），G4-07 却写「`comm -23` 对比两版具名集」且未给 `cut -f2 | sort -u` 的中间步骤。实测 `comm -23 named-38.tsv <sorted-test-names>` 输出 `comm: file 1 is not in sorted order` / `input is not in sorted order`、RC=1；即使排序，两列 vs 单列也不匹配。另 §5.7 把产物写到仓库根 `g4/named-38.tsv`（证据目录是 `docs/evidence/<ver>/g4/`），在仓库根生成未跟踪文件会弄脏工作树并改变 §6.8 代码摘要，与 G4「提交后干净 HEAD」「日志绑定 HEAD」冲突。
修法：G4-07 给出完整可执行序列，例如
`cut -f2 g4/named-38.tsv | sort -u > g4/expected-38.txt; cut -f2 g4/named-39.tsv | sort -u > g4/expected-39.txt; comm -23 g4/expected-38.txt g4/test-names.txt`（及 39 对应行、3.5.39 保留 38 的 `comm -23 g4/expected-38.txt g4/test-names.txt` 显式成行），并把 §5.7 的 `g4/` 改成 `docs/evidence/<ver>/g4/` 或临时目录 + 复制归档，明示不得在仓库根留文件。

[P1-5] 位置 L709-L712（G4-08/09/10/11）与 L583、L818 — **共享门禁矩阵把 3.5.38 字面量写死，3.5.39 按字面执行必败**：L583 要求「两个版本分别执行全部门禁」，但 G4-08 写死 `grep -n 'const Version = "3.5.38"'` 与 `--tag release/3.5.38`，G4-09 要求 `--version` 回读 `3.5.38`，G4-10 写死 `--build-arg VERSION=3.5.38 -t mirror-lens:3.5.38-cand`，G4-11 写死 `git diff v3.5.37..HEAD`。3.5.39 的常量是 `3.5.39`、基线是 **3.5.38 候选 commit**（L818 明示，不是 `v3.5.37`）：G4-08 的 grep 会 0 命中直接 FAIL，G4-09/10 断言与镜像 tag 错，G4-11 的 diff 区间错（会把 3.5.38 全量改动混进「本版改动面」）。
修法：把 §6.5 的版本相关字面量参数化（如 `VER=3.5.38`、`BASE=$(git rev-parse v3.5.37)`；3.5.39 用 `VER=3.5.39`、`BASE=<3.5.38 候选 commit>`，取值来自 `g1/PLAN-FREEZE-R0.3.txt`），或在 §6.5 前置表逐版本列出替换表，并让 G4-11 的 base 用 `$BASE`。

[P1-6] 位置 L592（G5 行 PASS 判据）与 L936 ⑥ 对 L732（§6.6 BLOCKED 定义） — **G5 的 PASS 判据把 `REAL_ACCEPTANCE_BLOCKED` 并列为通过条件，与同格失败处置及 §6.6 自相矛盾**：L592 PASS 判据末尾写「不可得时登记 `REAL_ACCEPTANCE_BLOCKED` 逐项原因」，同一格失败处置却写「`REAL_ACCEPTANCE_BLOCKED` 不得写 PASS」；L732 明确 BLOCKED「不得写 PASS、不得据此宣称可发布」。L936 ⑥ 又写「G5 真机逐项 PASS（否则 `REAL_ACCEPTANCE_BLOCKED` 逐项登记）」，等于允许 BLOCKED 满足 `CANDIDATE_READY` 合取门，而 skill §4 硬门是「只有完成全量实机验收且其余门通过才允许宣称可发布；环境或授权不具备时登记 `REAL_ACCEPTANCE_BLOCKED`，不得写成 PASS/RELEASE_READY」。
修法：L592 PASS 判据删去 BLOCKED 分句（只保留「全部用例 PASS + 身份绑定」），把 BLOCKED 写入失败处置为独立终态；L936 ⑥ 改为「G5 真机逐项 PASS；若登记 `REAL_ACCEPTANCE_BLOCKED`，`CANDIDATE_READY=false`（可另报 `G5_BLOCKED` 状态，不得计作可发布候选）」。若确实想在无生产副本口令时仍能本地出候选，须显式区分「合成数据全量实机 PASS」与「生产副本项 BLOCKED」两个字段，且 `CANDIDATE_READY` 只认前者，不得把 BLOCKED 写进 PASS 判据。

[P1-7] 位置 L362-364、L376（§3.4 基数约束）、L385（§3.5 stale 指标）、L793（§7.2 第 7 条）对 §5.4/§5.5/§5.7 — **两条安全/基数不变量没有具名测试落点，且 §7.2 自称「须在测试中登记」与 27 项冻结清单矛盾**：
- F05：§3.4 要求 `kind` 为封闭协议族枚举、`plan.Sched()` 的 `registry:<host>` 必须归一为 `registry`，并要求「标签只允许有限枚举；未知值归 `other`」（L376）；但 §5.4 的 8 个测试（T39-07..14）逐条核对后无任何一条断言 `kind` 归一/不含 Host，也无任何一条断言未知 stage/error_code/kind 归 `other`。这是 A 线最关心的标签基数封闭性，冻结清单里无判别性测试，G4-07 的存在性门也抓不到。
- F06：§3.5 要求新增 `stale_outcomes_total{outcome}`（封闭枚举）或退化无标签计数，L793 明写「须在 §7.2 与测试中登记」；但 §5.5 的 7 个测试（T39-15..21）只测事件账/API/DTO/并发，无一条测该指标的存在、标签集封闭或有界。且 `Outcome` 当前只有 int 枚举（`scheduler.go:1375-1388`，5 个值、无 `String()`），新增标签必须先定义封闭映射，无测试即无约束。
修法：在不改变 24/27/51 冻结分母的前提下二选一：(a) 把「kind 归一/未知归 other」并入 T39-14 或 T39-08 的必须断言，把 `stale_outcomes_total` 封闭标签并入 T39-15 的必须断言，并在 §5.4/§5.5 断言列写死；(b) 若坚持独立用例，则改冻结分母并全文同步 24/27/51、§0.5、§5.7、G4-07、P0-15、§12 ⑤。同时删除/修正 L793「须在测试中登记」与现状不符的表述。

[P1-8] 位置 L109、L223、L244、L305、L309、L872（P0-05） — **现有 `negCache` 本身就是 host 维度负缓存，taskbook 声明禁止却未给处置，冻结时 P0-05 无法诚实勾选**：基线 `internal/gateway/registryprivate.go:324` 的 `negKey = host|mode|CredGen`（`policy.LogicalHost`，不含 repository/realm/scope，本机核实），命中后直接返回 401（`:325-329`），即同 Host 不同仓库共用失败状态——正是 §1.1 L124「不把某个仓库的权限失败扩散为同 Host 所有仓库的失败」和 §2.1 L223「抑制范围不得跨越不相关仓库」要禁止的；§2.3 L244 与 §10 P0-05 L872 又写「不使用 Host-wide 认证失败负缓存」。但 §3.1 L305 只约束「新抑制键」，L309 又写「复用 `negCache` 语义」并只提「补齐容量上限与过期条目清理」，全稿没有任何一句说现有 `negCache` 的 `host|mode|CredGen` 键必须收窄/替换（§4.2 白名单含 `registryprivate.go`，改是可行的，但没写成条款）。按字面冻结，实施者若保留旧键给有凭据路径、另建新键给 realm 拒绝路径，则 3.5.38 交付仍带 host-wide 认证失败负缓存，P0-05 与 §2.3 被违反；若收窄旧键，又是未在契约里声明的行为变化（T38-04 会被这条打红）。
修法：在 §3.1 增一条硬约束：「现有 `negCache`（`registryprivate.go:324`）的 `host|mode|CredGen` 键违反 §2.1/§2.3，必须替换为含 `(source_id/repository 或 realm, scope, PolicyGen, CredGen)` 的键（或把旧键降级为仅限同一 realm+scope 内），并在 T38-04/T38-05 断言有凭据 401 路径的同 Host 不同 Repository 隔离；`复用 negCache 语义` 仅指 30s→5m 退避与 singleflight，不含键结构」。同时把 §1.1 第 2 条「经过 negCache（键 host|mode|CredGen）」标注为「现状，待 F02 收窄」。

---

## P2（13 项）

[P2-1] 位置 L3、L71、L587 — 「基线三 SHA」全文未定义是哪三个（tag commit / taskbook sha / git blob？还是本地 tag、远端 tag、远端分支？），L587 G0 又重复该词。修法：在 §0.2 或 §0.4 定义三个字段名与取值命令。

[P2-2] 位置 L88 — 写「`g0..g8` 九目录存在（含 `g5-controlled/`、`g5-real/`）」，但 §6.8 L754 实列 `g0 g1 g2 g3 g4 g5-controlled g5-real g6 g7 g8 final`（g5 拆成两个 = 10 个证据目录 + final）。修法：改成「g0–g4、g5-controlled、g5-real、g6–g8 共 10 个证据目录 + final」。

[P2-3] 位置 L726 — `internal/config/config.go:493` 实际是 `Metrics: Metrics{Enabled: true}`（`RequireToken` 省略=零值 false），字段定义在 `:357-360`，真正接线在 `main.go:673`（`api.WithMetrics(cfg.Metrics.Enabled, cfg.Metrics.RequireToken)`），`api.go:145` 只是注释、handler 在 `:1447`。修法：锚点补 `config.go:357-360` 与 `main.go:673`，避免复核误判锚点错。

[P2-4] 位置 L203、L394 — 「`mid` 无代码依据」按字面成立，但 `Hint.Mode` 实际写入值至少 10 个：`single`（gateway.go:1419/1443/1457）、`stream`（stream.go:694/954）、`chunk`（parallel.go:1370/1389）、`parallel`（parallel.go:1080/1085）、`midparallel`（midparallel.go:386/389）、`head`（registry.go:411-442）、`race`（registryrace.go:376）、`hedge`（gateway.go:1870）、`handover_probe`（handover.go:295）、`pass`（stream.go:1909/2033）。§1.6 只举 `single/stream/chunk` 易被读成全集；`mid` 也可能是 `midparallel` 的截断。修法：改为「现有写入点实测至少含上述 10 值（G0 复核），`mid` 非既有字面量；全集以 G0 枚举为准」。

[P2-5] 位置 L273-275（§2.5 第 2 条）对 L262/L724 — §2.5 写「需要读取生产数据库或生产容器数据，且未获一次性书面许可 → 停下、写 HANDOFF.md、不继续」，但 §2.4 L262 与 §6.6 L724 规定无口令时「用合成数据完成可做项，涉生产副本项登记 `REAL_ACCEPTANCE_BLOCKED`」并继续其余门。字面冲突，执行者可能在 G5 直接停工。修法：§2.5 第 2 条改为「需要读取生产数据且**无法用合成数据替代**、或已开始读取但未获许可」。

[P2-6] 位置 L672 对 L764 — L672 允许「在 `g7/candidate-manifest.txt` 头部追加 commit 或**另存** `g7/candidate-commit.txt`」，L764 又规定 `g7/candidate-manifest.txt` **必填** `commit`。修法：统一为「`candidate-manifest.txt` 必填 `commit`；`candidate-commit.txt` 可另存作冗余」。

[P2-7] 位置 L671 — 「`--tag` 默认 3.5.30 见 `:78`，`--baseline` 默认占位见 `:76`，均不得留默认」语义歧义：是「调用不得依赖默认值」还是「必须删掉脚本里的默认值」？后者属脚本改动且会影响 `C4/D7` 写路径与身份摘要。修法：写明「调用必须显式传 `--tag/--baseline`；脚本默认值是否删除不在本任务书范围（如删须在 C4/D7 明列）」。

[P2-8] 位置 L702（G4-01） — 命令含 `|| true`，注释又说「禁 `|| true` 吞掉命令缺失」。若 `$GOFMT -l .` 自身失败（非 grep 无匹配），`out` 为空、`test -z` 仍通过，门假绿。修法：改为 `out=$("$GOFMT" -l .) || { echo GOFMT_FAIL; exit 1; }; out=$(printf '%s\n' "$out" | grep -v '^vendor/' || true); test -z "$out"`，把 `|| true` 只放在 grep 分支。

[P2-9] 位置 L712（G4-11） — 判据「每提交只含 §4 白名单文件」与 §4.2/§4.3/§4.5「预计重点」「G0 之后冻结白名单」「不得在 G0 前视为完整修改清单」冲突，且 C4/D7 的 `internal/version/version.go`、`release_target_test.go`、`main_r4_test.go`、`scripts/gen_candidate_identity.py` 只在 §8.1/§8.2 允许写路径里出现。修法：改为「每提交只含 G1 计划冻结的白名单 ∪ §8.1/§8.2 该提交允许写路径」。

[P2-10] 位置 L711（G4-10） — 「基础镜像拉取失败时按 `FROM <本地上版镜像>` 方案」若改 Dockerfile 会改变 HEAD 与代码摘要，令已跑 G4/G5/G6 证据全部过期（skill §7 身份漂移）。修法：写明替代方案只能通过构建参数/临时 Dockerfile 且不改入仓文件，或必须新提交并重跑全部门禁。

[P2-11] 位置 L269（§2.4 明确禁止）对 L781（§7.1） — L269 无条件禁止「删除 `TestMetricsEndpointPublic` 或改其断言（违反即 FAIL）」，L781/L213 则写「未经批准不得直接修改默认值或删除公开访问测试」（含「经批准可动」的暗示）。修法：统一为「本任务书内禁止；若另有 DEC 批准改默认值，须另起任务书并显式授权测试变更」。

[P2-12] 位置 L826（§8.2 D5）与 L463-476（§4.5） — D5「指标文档与兼容说明」未写允许写路径（§8.1 有「允许写路径」列，§8.2 没有该列）；D5 的文档落点（`docs/3.5.39-plan.md`？release notes？）也未定。修法：§8.2 补允许写路径列，D5 明确到具体文档文件（并列入 G4-11 范围检查之外的白名单）。

[P2-13] 位置 L114-116（§1.1）与 L254-269（§2.4） — §1.1 提出「评估是否纳入 allowlist（策略/运维决策）」，但 §2.4 的「未提及（不得自行假定允许）」与「明确禁止」都没有点名「Realm allowlist 增删（代码默认或生产配置）」这一信任边界项。按 skill §11 信任边界条目属「越过授权」，需逐项所有者批准。修法：在 §2.4 明确禁止/未提及中显式列入「修改 realm allowlist（代码默认值或生产配置）」，并写明评估结论交所有者拍板、本任务书不授权。

---

## 已核实事实清单（本机实测，只读）

仓库与版本：
- HEAD = `6f8cd50e17d2fa54a47b4f2cf32bb89396836759`（`release/3.5.38`），工作树干净；`git rev-parse v3.5.37^{commit}` = `55aa964bef6bdacef2730e6c18cabe5b4a387034`，本地 tag `v3.5.37` 存在。
- 任务书 sha256 = `fe906af251e314914d473bd28cb2714e58cfdf3235fab3c08d6fe43bcc7c8aa8`，与 `docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.3.sha256` 一致。
- `go.mod` 声明 `go 1.27.3`；`/opt/data/tools/go/bin/go` = `go1.27.3 linux/amd64`、同目录 `gofmt` 存在且可执行；系统 PATH 无 `go`/`gofmt`（与 §0.2 一致）；`.github/workflows/test.yml:17` 使用 `go-version-file: go.mod`。
- TMPDIR 实测：`TMPDIR=/opt/data/cache/scratch go test -run 'TestMigrateModePreserved$' -count=1 ./internal/config` 复现 FAIL（`migrate_test.go:464: 迁移后权限 = 700，期望 640`）；`/opt/data` 为 btrfs（`df -T` 实测）；`TestMigrateModePreservedDeterministic` 存在于 `internal/config/migrate_mode_test.go:8`。

锚点（逐条核对，全部存在且语义相符，除注明的 P2 精度问题）：
- `internal/metrics/metrics.go:353` `func SourceResult(kind string, res SourceResultKind, code int, mode string, d time.Duration)`；`:426-434` `CrossRun` 的 `outcomes = {ok,fallback,fail}`（`:428`）；`:700` `func SourceCandidates(n int)`；`:1124-1127` `source_requests_total{kind,result}` 导出。`SourceResultKind.label()`（`:341-350`）= ok/neutral/fail 封闭。
- `internal/scheduler/scheduler.go:129-139` `StaleOutcomeEvent`（字段 SourceID/Kind/Epoch/Gen/Outcome/Code/Rev/Token/At，无 reason；`Token` 在 `:137`）；`:1401-1414` `noteStaleOutcome`，`staleEventMax = 256` 在 `:1404`；`:1416-1425` `reportStaleMetrics` 调 `metrics.SourceResult` 在 `:1424`；`:1575` `ReportOutcome` 内 `metrics.SourceResult`；`:1363-1371` `Hint{Code,Mode,RetryAfter}`；`StaleOutcomeEvents()` 在 `:142-151`（加 `staleMu`），全仓非测试代码无其他调用者（§1.5 属实）。
- `internal/gateway/parallel.go:1124` `preflightStatusIsSourceFailure`（408/429 true；501/505/506/508/510/511 false；其余 500-599 true；401/403 不在此路径）；`:1539` `g.sched.ReportOutcome(...)`。全仓 `metrics.SourceResult(` 仅 `scheduler.go:1424`、`:1575` 两处；`ReportOutcome` 调用点含 `gateway.go:1443/1457/1935`、`parallel.go:1539`、`registryrace.go:488`、`fakeip_errors.go:44`、`scheduler.go:1396`（与 §1.4 描述一致）。
- `internal/gateway/replica.go:846-866` `crossRegistryManifest`：`CrossRunState{Outcome:"fail"}`（`:851`）、`defer recordCrossRun`（`:854`）、配置错 `rec.Outcome="fail"` 并返回（`:857-862`）、`len(targets)<2` 直接返回（`:864-866`）；`:278` 使用 `"registry:"+rep.ReplicaRegistry`。
- `internal/gateway/registryprivate.go:70-145` `negCache`：`newNegCache` base 30s/limit 5m（`:86`），`fail` 指数退避（`:105-124`），map 无容量上限、`blocked` 不删除过期条目（`:89-103`），仅 `clear`/`clearHost` 删除；`negKey` 在 `:324` 为 `host|mode|CredGen`；`policy.Allows(ru)` 在 `:274` 早于 `negCache` 检查（`:325`）；匿名路径（`!hasCred`，`:296-320`）不经 `negCache`。
- `internal/api/api.go:278` `/api/cross-runs` 注册 `guard(s.crossRuns)`；`guard` 定义在 `:194`；`:145` 为 `/metrics` 默认公开注释、handler 在 `:1447`，鉴权由 `metricsToken`（`main.go:673` 接线 `cfg.Metrics.RequireToken`）。`internal/config/config.go:357-360` `Metrics.RequireToken` 字段、`:493` `Metrics: Metrics{Enabled: true}`（零值 false）；`:489` `Auth.RequireToken: false`。
- `main_r4_test.go:9-13` `TestR4ProductionVersion` 期望 `3.5.37`；`internal/version/version.go:13` `const Version = "3.5.37"`；`internal/version/release_target_test.go` 现函数名 `TestReleaseTarget3535` / `TestReleaseTargetRejectsBaseline3530`（正例 `Version != "3.5.37"`，负例拒 `3.5.30`）。
- `scripts/gen_candidate_identity.py:76` `--baseline` 默认占位 `<workdir>/ml3529`，`:78` `--tag` 默认 `3.5.30`，`:126-143` 写 `candidate-identity.json`，字段含 tag/tree/baseline/baseline_commit/candidate_code_digest/files_in_manifest/deleted_entries/deleted，**无 commit**；`candidate_code_digest` = SHA256(manifest 行 `relpath mode sha256`，排除 `.git`、`docs/evidence/`、`.tar/.bin/.test` 等，`:18-62`、`:108-119`)。
- `Dockerfile:23-25` ARG VERSION/COMMIT/BUILD_DATE，`:26-29` LABEL `org.opencontainers.image.{title,version,revision,created}`。
- `internal/store/sources.go:1177-1181` `PruneSourceEvents()` 无返回值、`_, _ = s.db.Exec(...)`、7 天 cutoff；`internal/runner/runner.go:756-761` 每日 prune 块，`_ = e.st.Prune(...)`（`:758`），未调 `PruneSourceEvents`。
- `internal/gateway/crossrun.go:88-98` `recordCrossRun`；`internal/api/crossregistry.go:118` `crossRuns`；`internal/api/web/index.html:1084/1086/2200` 含 `outcome` 展示；`internal/metrics/p0_test.go:40-57` `TestSourceCandidatesHistogram`；`internal/gateway/gateway.go:1159/1215` 调 `metrics.SourceCandidates`，`parallelTargetsN` 在 `:1193`。
- `internal/adapter/adapter.go:47-51` `SchedKey` 注释（`registry:<host>`）；`internal/scheduler/lease.go:27-42` `KindNormal`/`KindHandover` 与 `String()` 返回 `normal`/`handover`；`internal/gateway/handover_controller.go:3` 注释含 `3.5.37`；`internal/api/metrics_test.go:14` `TestMetricsEndpointPublic`。
- 存量 benchmark：`grep -rn '^func Benchmark' --include='*_test.go' .` = 22 个（与 §0.5/§6.7 一致）。
- §5.7 抽取脚本实跑：`n38=24`、`n39=27`、合计 51，去重后仍 24/27，跨版本无重名；51 个名字与现有测试无冲突（`func <name>(` 0 命中）。但见 P1-4 的 `comm` 与路径问题。
- 当前非测试 Go 代码 `3.5.37` 命中 2 条：`handover_controller.go:3`（注释）与 `version.go:13`（常量）；改常量后剩 1 条（见 P1-2）。
- 版本自指（checklist 1）：全文 `R0.[0-9]` 命中 11 处，均正确指向当前稿/取代关系/下一版 R0.4，无自指错误。
- 阶段↔提交↔回滚（checklist 4）：3.5.38 P0/P3 声明无提交，P1→C1、P2→C2、P4→C4、G6前置→C3、G7/G8→C5；3.5.39 P0 无提交，P1→D1…P6→D7、G6前置→D6、G7/G8→D8，§8.1/§8.2 与 §4.1/§4.4 双向一致（仅 D5 写路径缺失，见 P2-12）。
- 授权三张清单（checklist 7）：§2.4 存在「明确允许/未提及/明确禁止」三张清单，无「均由主控自定」式兜底句；自决项覆盖受控验收、G6、回退演练、证据归档、独立终审（与 skill §4 一致）；仅 allowlist 信任边界未点名（P2-13）。
- 安全不变量（除 P1-8/P1-7）：F02 表格明确 401+Challenge 不判最终失败、403 不等同凭据无效、Realm 拒绝可抑制但不绕过、401/403 不当源故障；§2.3 禁止 RangeCap 复用与 Host-wide 负缓存；§3.4 kind 封闭枚举且 `registry:<host>` 归一为 `registry`；§7.3 禁止 URL/Host/Repository/SourceID/错误文本/Token 作标签；F06 API 复用 `guard()`、DTO 排除 `Token`（T39-16/T39-21）；F06 事件账有界 256、无 TTL（`staleEventMax` 属实）。

## NOT_VERIFIED

- 远端引用（`git ls-remote` 本地/远端 tag 与分支）未实跑（只读审核未发起网络查询）。
- §1.7「本机容器列表中没有 Prometheus 或其他抓取器」未核实（无生产/容器环境访问，按任务书标 G0/运维确认）。
- §1.1「线上同一源一次拉取反复 401」观测无生产数据可核（原文已标 NOT_VERIFIED）。
- 3.5.39 实施基线（3.5.38 候选 commit）尚不存在，无法核验 L12/L818 的绑定。
- 未执行全量基线门禁（gofmt/vet/build/test/race）；仅执行了 TMPDIR 定向复现与锚点 grep/read 核实。
- §6.6 的 `X-Ml-Cache`/`X-Ml-Source` 响应头在代码中存在（`gateway.go:2394/471`、`stream.go:1967-1987`、`git.go:96/146` 等），但真实 Docker 实机验收未跑。
