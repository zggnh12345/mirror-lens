VERDICT=CHANGES_REQUIRED
P0: 0 项 / P1: 0 项 / P2: 4 项

审核对象：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.7.md`（commit `950dc01`，sha256 `2edf77f878f875e9d88b93a1474ec51e863d879909e2e756ead9f3c699ad62d1`，与同名 `.sha256` 实跑 `sha256sum -c` = OK，978 行；送审稿未冻结）。
审核线：A（第五轮独立复审：逐条判第四轮 R0.6-B 六条 P2 的关闭情况 + 抽查新问题）。只读审核，未改代码/任务书/提交；未读取本轮另一线报告（`review-taskbook-r0.7-b.md` 尚不存在）。基线 `v3.5.37` = `55aa964`；`950dc01` 仅新增 R0.7、R0.7.sha256 与 r0.6 双审报告（4 文件，无代码改动）。

---

## 一、第四轮六条 finding 逐条裁定

- [已关闭][P2] L676、L683、L693（§6.3）— 提交编号已改为 C4/D7：L676「版本常量更新单独提交（C4）」、L683「如删须在 C4/D7 明列」、L693「版本常量更新（D7）」。全文 grep 无 `C3/D6` 残留；§6.3 列出的 `version.go`/`release_target_test.go`/`main_r4_test.go` 正属 L849 C4、L866 D7 允许写路径，与 §4.1 L418/L457、§8.1 L848-849、§8.2 L865-866 一致。
- [已关闭][P2] L36、L598、L706、L806、L808、L606、L976（§0.2/§6/§6.5/§6.9）— 脏树判据已统一为 `git status --porcelain -- . ':(exclude)docs/evidence'`：G0 进入/工作树条目（L36）、G0 门 PASS 判据（L598）、§6.5 全局条款（L706）、G8 第 2 步只读核验（L806）一致；G8 第 4 步改为「提交 docs/evidence 为 docs-only 提交；随后断言全量 `git status --short` 空」（L808），G8 门与 §12 ⑨ 同步（L606、L976）。G0 写 `g0/*` 日志与自身判据不再冲突，G8 顺序矛盾消除。
- [已关闭][P2] L708、L735（§6.5 载入约定 + G4-06）— 已补 `NAMED_RE='^(Test...|...)$'` 与 `T=<整数秒>` 两行格式、G1 冻结位置 `g1/count20.cmd.txt`、G4 复制到 `$EVD/count20.cmd.txt` 后 `source "$EVD/count20.cmd.txt"`，G4-06 行首改为 `source "$EVD/count20.cmd.txt"`。载入方式已机械可执行（复制动作以文字给出，未给 `cp` 单行命令，不阻断）。
- [已关闭][P2] L736（G4-07）— 证据列 `$EVD/named-tests.log` 现在有产出路径：「§5.7 抽取命令（产物在 `$EVD`，整段 `2>&1 | tee "$EVD/named-tests.log"`）」；§5.7 块自身未内嵌 tee，但 G4-07 明写整段包裹，产出命令成立。
- [未关闭][P2] L666（§6.2）— 同一条只改了一版又错一版：R0.6 写「对应 R0.4 双审」，R0.7 改为「逐条对应 R0.5 双审的 P0/P1/P2 finding」；但 R0.7 的上一轮是 **R0.6**（第四轮，L5/L955 自述「R0.6 四轮双审 A PASS / B 仅余 P2」），按字面要求本轮复核对照 R0.5 finding 清单，与本轮派发口径（R0.6）不符。修法：L666 改 `R0.6`，或改为「逐条对应上一轮双审」，避免每版手工递增再错位。
- [未关闭][P2] L708（§6.5 载入约定）— 只关闭了一半：①「既有相关测试」集合已从纯文字改为 4 个具名测试，本机实测均存在：`TestPrivateAuthWrongPasswordNegativeCache`（`internal/gateway/privateauth_test.go:355`）、`TestCrossRunClosedLabels`（`internal/metrics/crossrun_test.go:9`）、`TestStaleEventLedgerBounded`（`internal/scheduler/g3_fix_test.go:243`）、`TestSourceCandidatesHistogram`（`internal/metrics/p0_test.go:40`），覆盖 F02/F04/F06/F07；②但 `NAMED_RE` 构造仍只有文字（「由本版 §5.7 `named-XX.tsv` 的测试名去重拼接」），无生成命令；且 `XX` 占位对 3.5.39 歧义——3.5.39 树同时产出 `named-38.tsv` 与 `named-39.tsv`，而 §5.7 L582-585 要求 3.5.39 保留 3.5.38 的 24 项，若 G1 只取 `named-39.tsv` 则 24 项保留测试不进 `-count=20` 门。修法：写明 `NAMED_RE` 的生成命令（对 `$EVD/named-*.tsv` 按版本取集，3.5.39 取 `named-38.tsv`+`named-39.tsv`）并给出拼接正则的 sed/awk 一行命令，冻结到 `g1/count20.cmd.txt` 时附该命令输出。

## 二、本轮新发现（均 P2）

- [P2] L708 与 L599、L653-668（§6.2 G1）— **G4-06 的输入产物不在 G1 判据里**：L708 要求「G1 在 `g1/count20.cmd.txt` 冻结两行 NAMED_RE 与 T」，但 §6.2 十项清单（L655-664）与 G1 门 PASS 判据（L599：「两份计划 §6.2 十项齐备；PLAN-FREEZE-R0.7.txt 写基线三 SHA 与取代关系」）均未列入该文件；G1 可按字面合法 PASS 而缺 `count20.cmd.txt`，G4-06 `source` 随即失败且 G4 无补产路径。修法：在 §6.2 交付/十项（或 G1 PASS 判据 L599）增列 `g1/count20.cmd.txt`（含 `NAMED_RE`、`T`、`ELAPSED` 来源与生成命令输出）。
- [P2] L706（§6.5 脏树条款）— **排除判据的阶段枚举不完整**：原文「G0/G2/G3/G4/G8 全程 `docs/evidence/` 下的证据产物不计入脏树判据：干净判据统一用 …」漏列 G1（写 `g1/PLAN-FREEZE-R0.7.txt`、`g1/count20.cmd.txt`）、G5（写 `g5-controlled/`、`g5-real/`）、G6（写 `g6/`）、G7（写 `g7/`）；这些阶段同样在 `docs/evidence/` 下写产物，而 G6 又要求核对基线 worktree 的 `git status`。按字面排除只覆盖枚举的五道门，其余阶段的脏树判定无统一口径。修法：删去枚举，写「全程（G0–G8）`docs/evidence/` 下的证据产物不计入脏树判据」，并保留「G8 docs-only 提交后断言全量 `git status --short` 空」的收尾例外。

## 三、本机实跑与回源（只读）

- 文件身份：`sha256sum` = `2edf77f8…ad62d1`（与任务给定及 `R0.7.sha256` 一致，`sha256sum -c` OK）；`git show --stat 950dc01` = 4 文件（R0.7、R0.7.sha256、r0.6-a/b 报告），无代码改动。
- 全文 `R0\.[0-9]` 扫描：L3/L74/L599/L666/L666 报告名/L716/L856 均为 R0.7 或 R0.8 取代关系，唯 L666 上轮指针仍为 R0.5（见一-5）。
- 全文 `C[0-9]`/`D[0-9]` 扫描：§4.1（C3 benchmark、C4 版本）、§4.4（D6 benchmark、D7 版本、D8 证据）、§6.3（C1/C2/C4/D7）、§8.1（C1-C5）、§8.2（D1-D8）互相对齐，无 C3/D6 错位残留。
- 全文 `git status` 扫描：6 处（L36、L598、L606、L706、L806、L808、L976），除 L606/L808/L976 的「docs-only 提交后全量 `git status --short` 空」外均为 `-- . ':(exclude)docs/evidence'` 判据。
- 4 个既有相关测试名实测存在（file:line 见一-6）；本仓当前无 `PruneSourceEvents`/`DailyMaintenance` 既有测试（grep `*_test.go` 0 命中），F03 侧 7 项均为新增具名测试，NAMED_RE 既有集无遗漏项可指。
- 锚点抽查（沿用上轮已核事实）：`registryprivate.go:324`/`:752`、`sources.go:1178`、`runner.go:756-761`、`scheduler.go:137`/`:1404`、`replica.go:864`、`metrics.go:353`/`:1124-1127`、`p0_test.go:40-57`、`check-version.sh` 支持 `--ref-type branch`（branch 模式只读常量，与 G4-08 说明一致）。

## 四、已核实 / NOT_VERIFIED

**已核实**：R0.7 文件 SHA-256 与 `.sha256` 一致、commit 950dc01 内容范围（docs-only）、六条第四轮 finding 的逐条落点（行号见上）、全文 R0.x / C-D 提交号 / `git status` 判据扫描、4 个既有相关测试存在性及 file:line、`NAMED_RE` 载入约定与 G4-06/G4-07 命令文本、G1 判据与 §6.2 十项清单文本。

**NOT_VERIFIED**：未执行任何 `go test`/`go vet`/`go build`/`-count=20`/`-race`（只读静态审核）；未实测 G0 单轮 `ELAPSED` 与 `T` 不等式；未实跑 §5.7 抽取脚本（本轮未改动该块，沿用 r0.6-b 实跑结论）；未核验远端引用、生产容器/DB/配置；3.5.38 候选 commit 尚不存在，3.5.39 基线绑定与 `v3.5.38-cand` 回滚点无法核验；未读取本轮另一线报告（尚不存在）。
