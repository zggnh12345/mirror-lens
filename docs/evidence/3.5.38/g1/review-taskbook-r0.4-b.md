VERDICT=CHANGES_REQUIRED
P0: 0 项 / P1: 2 项 / P2: 10 项

审核对象：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.4.md`（commit `8a848c9`，sha256 `b06b0931b8b81f78db518baa032b43d0808a0c5e0f3136ac6a116745b0ed3162`，966 行；送审稿未冻结）。
审核线：B（首轮 finding 关闭情况 + 实施可行性/门禁与证据闭环 + 新发现）。只读审核，未改代码/任务书/commit，未读取本轮另一位复审人报告（审核时 `docs/evidence/3.5.38/g1/` 仅存 r0.3 双报告）。
基线：`v3.5.37` = `55aa964bef6bdacef2730e6c18cabe5b4a387034`（实测）；分支 `release/3.5.38`；工作树干净。
对照：R0.3 两份首轮报告（`review-taskbook-r0.3-a.md` / `-b.md`）。

---

## 一、首轮 finding 关闭情况

### P0（5 项）

- **[已关闭] ① (A-P0-1/B-P0-3) 两种代码摘要被要求相等** — R0.4 L680-681、L785、L964 ⑧：`candidate_manifest_digest`（生成器 `candidate_code_digest`）与 `code_digest`（§6.8 归属键）分别命名、分别记录，明确「不得要求二者相等」，`candidate-meta.txt` 的 `code_digest` 须等于 §6.8 实测值。实测 `scripts/gen_candidate_identity.py:118-141` 确为 manifest 行哈希（输出 `candidate-identity.json` 的 `candidate_code_digest`），与 §6.8 `find` 聚合算法不同，现文本不再要求相等。
- **[已关闭] ② (B-P0-1) G4-06 count=20 超时不等式不成立** — R0.4 L727：删除 3600s/60m 硬编码（全文 grep 无 `60m`/`3600`/`262`），改为 `T = ceil5(20×ELAPSED + 600)` 秒、G1 写入 `count20.cmd.txt`、判据 `T ≥ 20×ELAPSED + 600`；L618 增加 G0 实测 `ELAPSED`（7 个改动包）。残余（测量绑定/单位）见新 P1-2。
- **[已关闭] ③ (B-P0-2/A-P1-2) G4-08 非测试 Go 0 命中与保留注释冲突** — R0.4 L729 命令加 `grep -vE ':[0-9]+:[[:space:]]*//'`，判据改为「非测试非注释 Go 代码 0 命中（注释命中如 `handover_controller.go:3` 登记为已知）」。实测当前树该管道仅剩 `internal/version/version.go:13`（改常量后 0 命中）。
- **[已关闭] ④ (B-P0-4) 归属键命令未排除 `.git`** — R0.4 L780：`find . -path ./.git -prune -o -path ./docs/evidence -prune -o -type f ...`。残余 `dist/` 未排除 → 新 P1-1。
- **[已关闭] ⑤ (B-P0-5/A-P1-4) §5.7 cwd 矛盾与 comm 未排序** — R0.4 L567-581：`TASK=docs/...`、`EVD=docs/evidence/3.5.38/g4` 均仓库根相对（与 G4-07 的 `$EVD` 一致），L578-579 先 `cut -f2 | sort -u` 再 `comm -23`。实测（输出改到 /tmp）：`n38=24 n39=27 total=51`，51 名与现有 `func Test*` 0 冲突。

### P1（11 项）

- **[已关闭] ⑥ (A-P1-1/B-P1-1) 3.5.38 正例断言写反** — R0.4 L672：`Version == "3.5.38"`（即 `if Version != "3.5.38" { t.Fatal }`）且 `strings.HasPrefix(Info(), "mirror-lens 3.5.38 ")`；负例 `Version != "3.5.37"` 且 `Info()` 不含 `3.5.37`。
- **[已关闭] ⑦ (A-P1-3) G4-06 漏 `internal/runner`、`internal/version`** — R0.4 L727 与 L618 包集均为 `gateway scheduler store metrics api runner version` 7 包。
- **[已关闭] ⑧ (A-P1-5/B-P1-2) G4-08/09/10/11 硬编码 3.5.38/v3.5.37** — R0.4 L704-710 参数表 `VER/OLDVER/BASE/IMAGE_TAG/EVD`，L729-732 命令全部改用变量；§6.5 区间内仅参数表出现字面量（实测 grep）。
- **[已关闭] ⑨ (A-P1-6/B-P1-7) G5 BLOCKED 列为 PASS 条件 / §12 ⑥** — R0.4 L598 G5 PASS 仅「全部用例 PASS + 镜像 digest 或二进制 SHA-256 与候选 commit 绑定」，失败处置写 `REAL_ACCEPTANCE_BLOCKED` → `CANDIDATE_READY=false`；L752 同；L964 ⑥ 改为「若 BLOCKED 则 `CANDIDATE_READY=false` 并逐项登记原因」。
- **[已关闭] ⑩ (A-P1-7) kind 不含 Host 与 stale 指标枚举无具名测试** — R0.4 L362 指定 T39-14；L538 T39-14 断言新指标 `kind` 封闭协议族且不含 `:`；L383 指定 T39-15/T39-21；L544 T39-15 断言 `stale_outcomes_total` 带标签时仅取封闭枚举；L550 T39-21 断言计数指标序列有界。残余 F05「未知值归 other」无具名断言 → 新 P2-6。
- **[已关闭] ⑪ (A-P1-8) 现有 negCache 为 host-wide 未给处置** — R0.4 L113 标明现状 `host|mode|CredGen` 且「必须收窄/替换，不能保留 host-wide 键」；L314 §3.1 第 13 条硬约束（同一键空间或拆分，由 T38-04/T38-05/T38-16 覆盖）；L221、L242、L900 同步。
- **[已关闭] ⑫ (B-P1-3) G6 新 benchmark 依赖 3.5.39 符号、基线无法编译** — R0.4 L759/L91：两版均只跑存量 22 个 `Benchmark*`、不新增 benchmark。实测 HEAD 与 `v3.5.37` 均 22 个；文中举例的 `BenchmarkRegistryPrivateBypass`、`BenchmarkRegistryAnonymousCacheHit`、`BenchmarkRegistryCandidates300` 均存在。
- **[已关闭] ⑬ (B-P1-4) candidate manifest 路径不一致与元数据破坏格式** — R0.4 L680/L791 统一 `g7/candidate-manifest.txt`（生成器只读逐文件清单）+ `g7/candidate-meta.txt`（11 个元数据字段含 `commit`）；全文无 `g8/candidate-manifest`。实测脚本在 `--out` 下写 `candidate-manifest.txt`/`candidate-identity.json`（含 `candidate_code_digest`）。
- **[已关闭] ⑭ (B-P1-5) G4-12 revert 冲突不算阻断** — R0.4 L733：`revert 冲突判该提交 FAIL`（须拆分提交或给出可重放逆向 patch 并重测），并写「演练与只读审查串行」。
- **[已关闭] ⑮ (B-P1-6) P3 审查排在版本提交前** — R0.4 L417-418：P4(C3) 在 P3(G3 门禁) 之前，约束「C1–C3 完成后执行，报告绑定最终 HEAD」；L456-457 同；L841/L857 明确 G3/G4 在 C3/D6 后执行并绑定最终 HEAD。
- **[已关闭] ⑯ (B-P1-8) §10 P1 清单标题与 G0 依赖矛盾** — R0.4 L915：「P1：G1 计划冻结前闭环（可引用 G0 证据）」。

### P2 重点（首轮 21 项）

- **[已关闭] 基线三 SHA 未定义** — L38 定义①代码基线 commit ②任务书 SHA-256 ③任务书 Git Blob，并给取值命令；L3/L73 引用该定义且不在正文回填。
- **[已关闭] 证据目录 9 vs 10** — L92：「10 个证据目录 + `final/`：g0 g1 g2 g3 g4 g5-controlled g5-real g6 g7 g8 final」。
- **[已关闭] anchors（config.go:493 等）** — L65/L205/L746 补 `config.go:357-360`、`:493`、`main.go:673`、`api.go:1447`、`metrics_test.go:14`；实测行号与语义一致（`:493` 为 `Metrics{Enabled: true}`，`RequireToken` 零值 false）。
- **[已关闭] Hint.Mode 列表** — L201 列出 10 个实测写入值并说明 `normal`/`handover` 属 `LeaseKind`、`mid` 非既有字面量；实测另有 `auto`/`fixed`，属「等值」范围，枚举以 G0 为准。
- **[已关闭] §2.5 停止条件冲突** — L273 第 2 条改为「且**无法用合成数据替代**，或已开始读取但未获一次性书面许可」。
- **[已关闭] --tag/--baseline 措辞** — L677-679：「调用必须显式传 `--tag`/`--baseline`，不得依赖脚本默认值；默认值是否删除不在本任务书范围（如删须在 C3/D6 明列）」。
- **[已关闭] G4-01 `|| true`** — L722：`out=$("$GOFMT" -l .) || { echo GOFMT_FAIL; exit 1; }; out=$(printf '%s\n' "$out" | grep -v '^vendor/' || true); test -z "$out"`。实测 `gofmt -l .` 空、RC=0、判据 PASS。
- **[已关闭] G4-11 白名单** — L732：「每提交只含 G1 计划冻结白名单 ∪ §8.1/§8.2 该提交允许写路径」。
- **[已关闭] Dockerfile 替代** — L731：只允许临时 Dockerfile/构建副本（不入仓、不改 HEAD）并写明原因。
- **[已关闭] TestMetricsEndpointPublic 措辞** — L268：「本任务书内禁止；若另有 DEC 批准改默认值，须另起任务书并显式授权测试变更」。
- **[已关闭] D5 路径** — L455/L471/L853：`docs/3.5.39-metrics-compat.md`；§8.2 L853 有「允许写路径」列。
- **[已关闭] realm allowlist 信任边界** — L263：列入「未提及」，G0/G1 只评估并交所有者拍板，本任务书不授权增删；L119/L122 同步。
- **[已关闭] R0.2 丢失条款** — L44（禁止臆造 SHA/Blob/结果/行号）、L80（每条审查线只读 worktree/只读访问）、L81（G1 可按 G0 调整测试须登记原因与覆盖映射）、L616（工具链下载来源与 sha256 校验）。R0.2 的具体 tarball sha 值未恢复，改由 G0 校验，可接受。
- **[已关闭] G3 报告路径** — L596：`g3/review-*.md` 并绑定最终 SHA。
- **[已关闭] T39-22/23/27 回填** — L480 段前说明 + L556-557（mode/kind 枚举 G1 回填）+ L561（§7.2 方案 G1 回填）；L821 给出 F07 兼容方案冻结选项。
- **[已关闭] -p 1** — L700、L725-727：G4-04/05/06 均带 `-p 1`。
- **[已关闭] crossrun 锚点** — L525：`recordCrossRun :88-98`、`CrossRunState.Outcome :25` 正确（ring 范围仍不精确 → 新 P2-9）。
- **[已关闭] test-only 归档** — L675/L688/L729：原件归档 `g4/test-only-orig/` 并登记 `g4/SHA256SUMS`，再只改期望值/函数名。
- **[已关闭] p0_test 参数** — L688：「可改调用参数与期望值，保留测试名与断言结构，原件归档到 `g4/test-only-orig/`」。
- **[已关闭] candidate-meta commit 字段** — L680/L791：`candidate-meta.txt` 含 `commit`；`candidate-manifest.txt` 保持只读清单格式。

---

## 二、新发现

- **[P1] L777-784（§6.8 归属键）＋ L730（G4-09）** — 代码摘要命令仍未排除 `dist/`，G4-09 会在树内生成 `dist/mirror-lens`，导致 G4 各命令 JSON 的 `code_digest` 与 G7 归档树 `code_digest` 漂移，「归档树 T2 与 T1 仅差 `docs/evidence`，代码摘要同为 Z」不成立。证据：`.gitignore:9-10` 忽略 `dist/`（`git status --short` 仍空），但 §6.8 的 `find . -path ./.git -prune -o -path ./docs/evidence -prune -o -type f` 会收录 `dist/mirror-lens`；G4-09 输出到 `dist/mirror-lens`（L730），G8 清理在 G7 之后（L793-798），顺序上无法先删。修法：digest 命令加 `-path ./dist -prune`（建议同时排除 `.bench` 等构建目录），或 G4-09 改输出到仓库外并在 `candidate-meta.txt` 记 `binary_sha256`；若保留 `dist/`，须在 G7 前精确删除并先登记 SHA。
- **[P1] L727（G4-06）＋ L618（§6.1-12）** — G4-06 的 `T` 绑定不健全：(a) 单轮测量命令写 `-run "$NAMED_RE"`，但 `NAMED_RE` 在 G1 才冻结、51 个具名测试在 G0 基线不存在；G0 按字面执行时变量未定义会展开为 `-run ""`（匹配全包）或按 G1 正则 0 命中（ELAPSED≈1s → T≈620s），后者可能小于正式 `-count=20` 耗时，超时即 FAIL；(b) `-timeout <T>` 未带单位，`T` 定义为「秒」，按 `-timeout 6000` 字面执行 Go 会报 `missing unit in duration`（应为 `${T}s`）；(c) §6.1 第 12 条未固定 G0 测量命令的 `-run` 集合。修法：G0 固定用不带 `-run` 的 7 包单轮（或写死既有测试正则）记 ELAPSED 并在 `g0/count20-baseline.txt` 记完整 argv；G1 的 `count20.cmd.txt` 写 `-timeout ${T}s`；正式运行前以候选单轮实测复核 `T ≥ 20×ELAPSED_cand + 600`。
- **[P2] L730（G4-09）、L795（G8）** — 门禁引用了本机不存在的工具：`command -v file` 失败（`file` 未安装），G4-09 判据「`file` 静态」无法执行；`ss`/`netstat`/`lsof` 均缺失（仅 `ps`），G8「端口（`ss -ltnp`）」无法产出要求输出。可用工具：`readelf`、`ldd`、`objdump`、`docker`、`ps`。修法：G4-09 改用 `readelf -l dist/mirror-lens | grep interpreter` 空 + `ldd dist/mirror-lens` 报 not a dynamic executable；G8 端口核验改用 `docker ps` + `/proc/net/tcp` 或在任务书写明工具缺失时的替代命令。
- **[P2] L455-457（§4.4）** — 阶段号 `P5` 重复：L455 `P5` = 指标文档（D5），L457 `P5（门禁）` = G3 门禁，且该门禁行排在 `P6` 之后；与 §4.1 用 `P3` 表示门禁的命名不一致，阶段↔提交对齐表出现重号。修法：门禁行改为「G3（门禁阶段，不占 P 号）」或 `P7`，与 §4.1 统一，并同步 L857「P5 门禁」表述。
- **[P2] L570、L577（§5.7）** — `EVD=docs/evidence/3.5.38/g4` 写死 3.5.38，3.5.39 执行 G4-07 时按 L728「产物在 `$EVD`」应落 `docs/evidence/3.5.39/g4`；片段内 `"$GO"` 未定义（依赖 §6.5 公共前置，片段自称「在仓库根执行」）。修法：`EVD=${EVD:-docs/evidence/3.5.38/g4}`，并在片段首行注明先执行 §6.5 公共前置或自带 `export PATH=...` 与 `GO=` 赋值。
- **[P2] L729（G4-08）** — `scripts/check-version.sh --ref-type branch --tag release/$VER` 不校验 tag：实测 branch 模式对 `--tag v9.9.9` 仍 RC=0 并输出 `3.5.37`（脚本仅在 `ref_type=tag` 时比较，`scripts/check-version.sh:47-57`），门禁未验证分支/版本一致；且任务书未写明 3.5.39 的分支与基线切换（当前分支 `release/3.5.38`，3.5.39 需 `release/3.5.39`）。修法：改为 `--ref-type tag --tag v$VER` 或另加 `test "$(git branch --show-current)" = "release/$VER"`；在 §4.4/§8.2 写明 3.5.39 从 3.5.38 候选 commit 开 `release/3.5.39`。
- **[P2] L730（G4-09）** — ldflags 用省略号占位 `-X …/internal/version.Commit`，不是可执行字面量；实际模块路径为 `github.com/zggnh12345/mirror-lens/internal/version`（`internal/version/version.go:17-20` 注释）。修法：写全路径或 `-X $(go list -m)/internal/version.Commit`。
- **[P2] L374（§3.4）对 L538（T39-14）** — §3.4 要求未知 stage/error_code/kind 归 `other`，但具名测试中仅 T39-14 断言 `kind` 封闭且不含 `:`，无一条断言未知 `stage`/`error_code` 归 `other`。修法：把「未知值归 `other`」并入 T39-14 或 T39-08 的必须断言（不改 24/27/51 分母）。
- **[P2] L597、L700（§6/§6.5）** — G4 期间证据日志写入 `docs/evidence/**` 会产生未跟踪文件，而 L597 失败处置写「脏树日志只标 `PRE_GATE_DIAGNOSTIC`」、L700 要求「提交后干净候选 HEAD」；按字面 G4-07 之后每条日志都会因证据文件未跟踪而被判脏树。修法：在 §6.5 注明「`docs/evidence/` 下未跟踪证据文件不计入脏树判据（`git status --porcelain -- . ':(exclude)docs/evidence'`）」，或日志先写 scratch 再归档。
- **[P2] L729（G4-08）** — `grep -rln "$OLDVER" --include='*_test.go' .` 未排除 `docs/evidence`，归档到 `g4/test-only-orig/` 的原件若保留 `_test.go` 后缀会被一并命中（同格下一条 grep 已加 `grep -v '^./docs/evidence'`）。修法：测试树 grep 同样加 `grep -v '^./docs/evidence'`，或归档命名加 `.orig` 后缀并在判据写明排除。
- **[P2] L525（T39-06）** — ring 锚点 `crossrun.go:44-85` 实测为 `37-86`（`crossRunRing` 结构 37-43、`newCrossRunRing` 45-50、`add` 52-68、`snapshot` 70-86；`recordCrossRun` 88-98 正确）。修法：改为 `:37-86` 或 `:45-86`。
- **[P2] L733（G4-12）** — revert 演练对象未写明是「最终 HEAD 上逐个 revert」还是「各提交在其父提交上」；D1–D4 均修改 `internal/metrics/metrics.go`（L849-852），在最终 HEAD 上 revert 早期提交可能因后续提交改动同文件产生文本冲突，按 L733「冲突判 FAIL」会误伤。修法：明确「每个提交在其父提交上演练（或按逆序逐个 revert）」并把演练基线写入 `rollback.log`。

---

## 三、已核实（只读实跑）

- 任务书 sha256 = `b06b0931…3162`（与送审声明一致）；HEAD = `8a848c9`（`release/3.5.38`），工作树干净；`v3.5.37` = `55aa964…`；`v3.5.37..HEAD` 仅 docs 变更（8 文件、2953 行，无代码改动）。
- §5.7 抽取命令实跑（仅把 `EVD` 改到临时目录）：`n38=24 n39=27 total=51`，计数断言通过；24/27 去重后不变；51 个名字与仓库现有 `func Test*` 无冲突；`named-38.tsv` 按 ID 序、names 文件已 `sort -u`，`comm -23` 可执行。
- 工具链：`/opt/data/tools/go/bin/go` = `go1.27.3 linux/amd64`，同目录 `gofmt` 可执行；§6.5 公共前置的 `test -x` 检查通过；`gofmt -l .` 空、RC=0（G4-01 判据通过）。
- G4-08 非测试非注释 grep 实测：当前树仅 `./internal/version/version.go:13`（改常量后应为 0）；`handover_controller.go:3` 注释被 `grep -vE ':[0-9]+:[[:space:]]*//'` 正确过滤。
- `scripts/check-version.sh` branch 模式忽略 `--tag`（实测 `--tag v9.9.9` RC=0）。
- 存量 benchmark：HEAD 与 `v3.5.37` 均 22 个（`git grep -n '^func Benchmark'`）；`BenchmarkRegistryPrivateBypass`、`BenchmarkRegistryAnonymousCacheHit`、`BenchmarkRegistryCandidates300` 存在。
- 锚点抽核：`sources.go:1178`（`PruneSourceEvents()` 无返回值、`_, _ = s.db.Exec`）、`runner.go:756-761`（每日清理块未调 `PruneSourceEvents`）、`crossrun.go:25/37/45/52/70/88`、`scheduler.go:137/1401-1414/1363-1371`、`lease.go:27-43`、`api.go:278/1447`、`metrics_test.go:14`、`p0_test.go:40-57`、`Dockerfile:7/23/26-29`、`gen_candidate_identity.py:75-78/122-141`、`version.go:13` 均与任务书描述一致。
- 环境：`docker` 28.5.2 可用；生产容器 `mirror-lens` 运行 `ghcr.io/zggnh12345/mirror-lens:3.5.37`；`file`、`ss`、`netstat`、`lsof` 不可用，`readelf`/`ldd`/`objdump`/`ps` 可用。
- `.gitignore` 含 `dist/`（第 9-10 行）。

## 四、NOT_VERIFIED

- 未实跑全量基线门禁（`go vet/build/test/race`）与 G4-06 的 7 包单轮 ELAPSED（R0.3 曾测 5 包 262s，本轮未复测）。
- 未执行 G4-10 镜像构建、G5-real 实机验收、G6 性能对照。
- §6.7 L759 称存量 22 个 benchmark 已覆盖 `ReportOutcome`/`SourceResult`：静态检查无 benchmark 函数体直接调用这两个符号（仅 `store` 侧 `SourceCandidates` 同名方法命中），是否经 gateway/scheduler 夹具间接触达未动态确认。
- §1.7「本机容器列表中没有 Prometheus」仅查看 `docker ps -a` 前 20 行（未见），未全量核对。
- 未核实远端引用（`git ls-remote`）、生产数据库/副本与凭据相关事实。
- 未读取本轮另一位复审人报告（审核时不存在 r0.4-a 文件）。
