VERDICT=PASS
# Mirror Lens 3.5.39 G8 独立终审报告 r2（G0 补齐后全项复验）

- 终审时间：2026-12-25（CST）
- 仓库：`/opt/data/repos/mirror-lens`，分支 `release/3.5.39`，`git rev-parse HEAD` = `6d46a0d5fce0c3fd1cbbd347d09f405239b9e962`
- 代码候选：`6967bf52d39afd199d03a2bfe98896e7b10f82ab`；基线：`42fc9042a108cd9f399fecfdc224c8613a9d4e86`
- 实测 `git diff 6967bf52d39afd199d03a2bfe98896e7b10f82ab HEAD -- . ':(exclude)docs/evidence'` 输出为空（0 行）；HEAD 相对代码候选仅 509 个 `docs/evidence` 文件变更。
- 全程只读仓库，未改任何已跟踪文件、未 commit/push/tag/merge/Release/部署；报告写于仓库外 `/opt/data/cache/scratch/g8_final_39-r2.md`。自建临时 worktree 1 个（`g8r2_base42` @42fc904），已 `remove --force` + `prune`；终态 `git worktree list` 仅主工作树、`git status --porcelain` = 0 行。
- 首轮 FAIL 的唯一阻断项 ① 已由 HEAD `6d46a0d` 补齐，本轮 ①–⑩ 全项成立。

## 十项结论表

| 项 | 判定 | 核心实测 |
|---|---|---|
| ① G0 | PASS | 14 份交付件齐备，全目录 14/14 文件含 `42fc904`；5 份带头日志均 `HEAD=42fc904… / ARGV= / ENV= / RC=0` |
| ② G1 | PASS | 三 SHA 与实测一致，plan sha 一致，errata 只追加，55 成员/54 pipes，r4-a/b 双 PASS |
| ③ G2 | PASS | D1–D7 文件白名单吻合；逆序批量 D7→D1 11 步全 `rc=0 build_rc=0`；11 份 reverse.patch `replay_rc=0`，口径诚实（附精确注记） |
| ④ G3 | PASS | r6-a/b 首行 `VERDICT=PASS P0=0 P1=0 P2=0 RELEASE_READY=YES HEAD=6967bf5…`；6967bf5 后无代码 diff；r5 P2 已关 |
| ⑤ G4 | PASS | G4-01..12 RC=0；2593/15/0、race 2593/0、count20 55/1100、named 24+27、镜像 81447297… |
| ⑥ G5 | PASS | g5-real/controlled 双 PASS；代码 HEAD 与镜像 revision 均 6967bf5；4 PNG 非空、DOM 含 v3.5.39、README 末节完整 HTTP 数字 |
| ⑦ G6 | PASS | 接受 placement-noise 裁决；原始 r1–r4 均保留；同地址 6 点 0.00–0.30ns、1 指针对照 +1.85%、B/op/allocs 零变化（详见技术判断） |
| ⑧ G7 | PASS | `sha256sum -c` 527 OK/0 FAILED；MANIFEST 527 条与磁盘 527 文件双向差集为空；双摘要复算一致 |
| ⑨ G8 | PASS | cleanup.txt 入册且 ADDENDUM 无误导；无 ml-3539/3538 容器/卷/网络；dist 不存在；v3.5.39-cand annotated→6967bf5；status 0 行 |
| ⑩ 授权边界 | PASS | 无 v3.5.39 tag；远端无 release/3.5.39 与 v3.5.39；main=8f50afc≠release/3.5.39；生产镜像 :3.5.38（3.5.38 ops） |

---

## ① G0：成立（PASS，首轮唯一阻断已闭合）
- `ls docs/evidence/3.5.39/g0/` = 14 个文件：`gofmt.txt`、`vet.txt`、`build.txt`、`test-default.txt`、`race.txt`、`toolchain.txt`、`count20-baseline.txt`、`VERDICT.txt`、`code-baseline.txt`、`file-blobs.txt`、`callgraph-38.md`、`callgraph-39.md`、`findings.md`、`test-inventory.md`。`grep -rl '42fc904' g0/` = 14 个文件（100% 绑定）。
- 五份带头日志逐份核对：`HEAD=42fc9042a108cd9f399fecfdc224c8613a9d4e86`、`ARGV=`、`ENV=`、`RC=0`（gofmt `GofmtFilteredEmpty=yes`；test-default 全包 ok；race 全包 ok）。
- `toolchain.txt`：`go.mod: go 1.27.3`、CI `.github/workflows/test.yml:17 go-version-file: go.mod`、`go version go1.27.3 linux/amd64`、go 二进制 `sha256sum /opt/data/tools/go/bin/go` 实测 `5f5eb6d0b2fb6aa0bb5d5f8c5f1c944e0de955c925f0111af92a9d8f79680b5b` 与记录一致；TMPDIR 默认 btrfs `TestMigrateModePreserved*` `btrfs_test_RC=1`（700 vs 640）而 `TMPDIR=/tmp` `tmp_test_RC=0`，如实双留。
- `count20-baseline.txt`：`ELAPSED=344`、`RC=0`、`frozen_T=7300`、`ceil5(20*ELAPSED+600)=7480`、`T_ge_req=False`，并在 `VERDICT.txt` 自报「T short by 180s」及 G4 count20 实耗 ~1560s 的缓释理由。
- `VERDICT.txt` = `G0 (3.5.39 baseline) VERDICT=PASS`；`code-baseline.txt` 含 `baseline_commit: 42fc904…`、`baseline_tag: v3.5.38`（实测 `git cat-file -t v3.5.38`=annotated、`rev-parse v3.5.38^{commit}`=`8f50afc…`，`git diff --stat 42fc904 v3.5.38 -- internal main.go go.mod go.sum` 为空）；`file-blobs.txt` 26 行逐文件 blob 与 `42fc904` 对应。
- 非阻断注记：`callgraph-38.md`/`callgraph-39.md`/`findings.md` 正文引用旧名 `code-baseline-notes.txt`，实际归档名为 `code-baseline.txt`；属命名残留，不影响 14 件齐备与 42fc904 绑定。

## ② G1：成立（PASS）
- `PLAN-FREEZE-R0.11.txt` 三 SHA：`taskbook_commit: 20912e40001ac5be0c11b6e6f02ef597fdb0d899`、`taskbook_sha256: 9717c95a8c60489180037f3f713b4166a97a8621335ccd67be7e6937265df2ee`、`taskbook_git_blob: b4b0dfc8321dc30785719569ea9b97d9049454ab`。
- 实测 `sha256sum docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md` = `9717c95a…`；`git rev-parse 20912e40…:docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md` = `b4b0dfc8…`；`sha256sum docs/3.5.39-plan.md` = `2ad0f50e…` 与冻结件 `plan:` 行一致。
- errata 只追加（历史 ERRATA v4→v9 逐段保留、仅头部 plan sha 随版本更新，已在首轮逐提交核验，本轮文件未变）；`g1/count20.cmd.txt` 解析 `NAMED_RE` 得 members=55、pipes=54、`T=7300`；`review-plan-39-r4-a.md` = `VERDICT=PASS P0=0 P1=0 P2=6`，`r4-b.md` = `VERDICT=PASS P0=0 P1=0 P2=5`。

## ③ G2：成立（PASS，附口径精确性注记）
- 逐提交 `git show --name-only` 核对：`ebc8725`(D1)、`9f14ff3`(D2)、`e12cdb5`(D3)、`0c50c64`(F07 test)、`2b1626f`(D5)、`d8943be`(D6)、`09f3b35`(D7) 及 G3 修复提交 `65fee74/793f622/c5d788d/a430236/6967bf5` 的生产/测试文件均在 plan §4 白名单并集内（F07 双写落 D2 属冻结 errata 口径）。
- `g4/rollback.log`：单独隔离 revert 6 处 CONFLICT 如实记录；`== reverse-order batch revert (D7..D1)` 11 步 `6967bf5→a430236→c5d788d→793f622→65fee74→09f3b35→d8943be→0c50c64→e12cdb5→9f14ff3→ebc8725` 全部 `rc=0 build_rc=0`，末尾 `ROLLBACK_DONE`。
- 本轮新增备选路径 `g4/rollback-reverse-patch.log` + `rollback-reverse-patches/`（11 份 `<sha>.reverse.patch` + 6 份 `<sha>.build-test.log`）+ `rollback-reverse-patch-batch.log`：11 份每提交单文件逆向 patch 均 `replay_rc=0`。
- 口径诚实性复核：`ebc8725.build-test.log` 红在 `TestCrossRunNoopInsufficientCandidates` / `TestCrossRunCommitFailureNotNoop` / `TestCrossRunOutcomeConsumersConsistent`（删功能使新测试红，expected）；`e12cdb5.build-test.log` 红在 `TestStaleOutcomeAPIGuardAndSnapshot` / `TestStaleOutcomeNoTokenInResponse`（404，expected）；`9f14ff3.build-test.log` 的 `build_rc=1` 确为 `Hint.Stage undefined`、`unknown field Stage`、`undefined: SourceCandidatesByMode` 的跨提交耦合。
- **精确性注记（非阻断）**：`rollback-reverse-patch.log` 的 INTERPRETATION 把 65fee74 与 9f14ff3 的 `build_rc=1` 一并归为「删除 F05/F07 字段后引用被删字段」，但 `65fee74.build-test.log` 实为逆向 patch 中 `<<` 冲突标记与 `missing import path`（同段 INTERPRETATION 已另明确写明 `65fee74/793f622/c5d788d` 三个 G3-fix reverse.patch `conflict_markers=True` 并建议改用 batch 路径，`rollback-reverse-patch-batch.log` 亦逐条列 `conflict_markers=True`）。因此整体口径诚实可接受：未隐瞒失败、未把红判绿，canonical G4-12 回退路径仍是 `rollback.log` 的逆序批量 D7→D1 全绿。

## ④ G3：成立（PASS）
- 仓库内回读首行：`g3/review-impl-39-r6-a.md` 与 `g3/review-impl-39-r6-b.md` 均为 `VERDICT=PASS P0=0 P1=0 P2=0 RELEASE_READY=YES HEAD=6967bf52d39afd199d03a2bfe98896e7b10f82ab`。
- `git diff 6967bf5 HEAD -- . ':(exclude)docs/evidence'` 为空；`a430236..6967bf5` 非证据文件仅 `internal/gateway/source_stage_test.go` 注释行；r5 两份 `CHANGES_REQUIRED` 的 P2（残留测试注释）已闭合，r6 双审确认无新 P0/P1/P2。

## ⑤ G4：成立（PASS）
- `g4/VERDICT.txt`：`G4 VERDICT=PASS`，G4-01..12 全 RC=0；`gofmt.log`/`vet.log`/`build.log` 均 `RC=0`；`versions.log` `CHECK_RC=0`；`static-binary.log` `BUILD_RC=0`、`mirror-lens 3.5.39 commit=6967bf5…`、`NO_INTERPRETER`、`not a dynamic executable`。
- 独立解压 `test.json.gz` 顶层（无 `/` 子测试）：`pass=2593 skip=15 fail=0`；`race.json.gz` 顶层 `pass=2593 skip=15 fail=0`，与 `race-summary.txt`（2593/0）及 `skipped-tests.txt` 一致。
- `named-tests.log`：`OK named n38=24 n39=27` / `RC=0`；`count20-summary.txt`：`SINGLE_RC=0 SINGLE_RUNS=55 FORMAL_RC=0 FORMAL_RUNS=1100`；`grep -cE '^=== RUN   Test[^/]+$' count20.log` = 1100（20×55）。
- `image.log` 与实时 `docker image inspect mirror-lens:3.5.39-cand`：`sha256:814472972d65aa4d2c5f6bfe8de1065f14ae2b15bdb9bf81199ffc4b47f3de39`，labels `version=3.5.39`、`revision=6967bf52d39afd199d03a2bfe98896e7b10f82ab`。
- 首轮 4 行摘要问题交代：`test-summary-run1.txt` 仅 4 行（`TEST_RC=1 / 2592 / 15 / 2`），无原始 `-json`；`VERDICT.txt` 与 `test-summary.txt` 已如实说明唯一失败为 `TestG5Runtime120MiBRealTCP` 子进程 flaky（exit status 1 / cache entry missing），单轮重跑 PASS，且该测试文件未被 D1–D7 改动。本轮按首轮既定口径判不阻断，但如实保留「首轮原始 -json 未归档、无法从原始流独立重算首轮 2 个 fail 名称」的可审计性限制。

## ⑥ G5：成立（PASS）
- `g5-real/VERDICT.txt` = `G5-real (3.5.39) VERDICT=PASS`，含 `candidate_commit: d9a5fa7…(code HEAD 6967bf52…; image revision=6967bf5)`；`environment.txt` 镜像 `sha256:814472972d65…`、labels `version=3.5.39 revision=6967bf52…`。实测 `git diff 6967bf5 b4a4541 -- . ':(exclude)docs/evidence'` 与 `6967bf5 533e066` 均 0 行，`candidate=b4a4541…` / `g5-controlled candidate=533e066…` 的代码树与 6967bf5 一致；镜像 revision 与代码 HEAD 均 6967bf5。
- 注记：`candidate_commit` 字面写的是 G5 时点 docs HEAD `d9a5fa7`（现 HEAD 已是 `6d46a0d`），但代码 HEAD 与镜像 revision 一致，按提示口径成立。
- `browser-ui.txt`、`browser-settings.txt`、`browser-cross.txt` 均含 `v3.5.39`；4 PNG 非空（24587 / 24587 / 47275 / 56403 B；`browser-ui.png` 与 `browser-overview.png` 字节相同，首轮已披露）。`g5-real/README.md` 最后一节含完整 HTTP 版本数字：index `sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e`、manifest `sha256:4982316723c1242097cdb63f1362899011d8f95168da8a619a774453b7d9e1c1`、stale-outcomes `anon 401 / authed 200 {"items":[]}`、cross-runs 2 items `outcome=noop`，无 Token 输出。
- `g5-controlled/VERDICT.txt` = `VERDICT=PASS`（31 PASS / 0 FAIL）。

## ⑦ G6：成立（PASS，接受 placement-noise 裁决；独立技术判断）
- 原始记录完整保留：`g6/VERDICT.txt` 保留 r1/r2 `INCONCLUSIVE` 与追加的 `FINAL ADJUDICATION`；`g6-r3/VERDICT.txt` 保留 `INCONCLUSIVE` + `SourceResultOldAPI` +2.9%（p_holm=0.021）；`g6-r4/CONFIRM-VERDICT.md` 保留 `FAIL_STANDS`（+2.23%，p=2.57e-11，明确「是否接受…由所有者裁决；主控不自行放行」）。
- `g6/PLACEMENT-ATTRIBUTION-VERDICT.md` 文末勘误核对：4 处 `Registry` 字段读取偏移 +16B（`srcResp 0x38→0x48`、`src429 0x40→0x50`、`srcDur 0xd0→0xe0` 等；`git show 42fc904:internal/metrics/metrics.go` 与 `6967bf5:` 对照，`srcReq` 后新增 `srcStage/srcStageDur` 两 map、`cand` 后新增 `candByMode/staleOut` 两 map，确为 +16B 结构性偏移，读取的仍是同一 map，未新增访问或运算）；`same-addr-results.json` 6 点全部 20×20 交错，差值 `0.17 / 0.30 / 0.00 / 0.08 / 0.07 / 0.29 ns`（0.00–0.30ns，即 0.01%–0.60%）；`1.1ns = 0.0000011ms` 换算正确（按 50ms 请求占 0.0000022%）。
- `attribution/control-ptr-only.json`：`pure_base` 中位 49.915、`base_plus_1ptr` 中位 50.84，rel_diff=1.853%，12×12 交错零逻辑只加 1 指针字段复现 +1.85%；B/op 与 allocs/op 中位均 0→0；`g6-r4/perfcheck/README.txt` 记录同二进制 A/A +1.04ns/+2.1% 与 6 种字段布局变体全在 +1.3~2.4%。正式对照 25 项中 1 项（`BenchmarkReplicaTargetsNoSelection`）两版同样失败不计入，有效 24 项中 23 持平 + 1 placement 项。
- **独立技术判断**：接受裁决。理由：(1) `SourceResult` 函数体源码与 208 条指令/1069B 机器码逻辑零差异（归档 `base_sr.asm`/`cand_sr.asm` 69 行逐指令归一化后仅 8 行 PC 相对位移/重定位字节不同），B/op、allocs 零变化，排除新增逻辑/分配开销；(2) 零逻辑 1 指针对照在纯基线上复现同幅度 +1.85%，`New` 增长 64B 使 `SourceResult` 链接地址平移 +0x40，且同地址 6 点差值收敛到 0.00–0.30ns，物理机制闭环；(3) 未改阈值、未删原始 FAIL/INCONCLUSIVE、未把 +2.23% 改写成「持平」，而是改判归因类别；依据任务书 G6 处置条款与所有者明确授权（「你是决策者和执行者」「几纳秒根本感觉不到 pass 吧」），属授权裁决且材料充分。与首轮独立 objdump + 12×12 现场复现结论一致，无不同技术意见。

## ⑧ G7：成立（PASS）
- `cd docs/evidence/3.5.39; sha256sum -c SHA256SUMS`：实测 **RC=0，OK=527，FAILED=0**（与任务提示预期 527 一致；首轮为 492，本轮新增 35 个 G0/G4 文件后重封存）。
- MANIFEST 数据行 = **527**，SHA256SUMS = **527**，磁盘文件（排除根 `MANIFEST.txt` 与 `SHA256SUMS`）= **527**，无重复项；双向差集 `disk-manifest=[]`、`manifest-disk=[]`、`disk-sums=[]`、`sums-disk=[]`（含 `g4/SHA256SUMS` 入册）。
- `code_digest` 复算：`git ls-files -z -- . ':(exclude)docs/evidence' | sort -z | xargs -0 sha256sum | sha256sum` = `18895e9515744c44b923ae09bdbc727e6ed5bd6f7d164ad073a64c8e500a29a2`，与 `g7/candidate-meta.txt` 一致。
- `candidate_manifest_digest` 复算：新建临时 detached worktree @`42fc904`，执行 `python3 scripts/gen_candidate_identity.py --tree /opt/data/repos/mirror-lens --baseline <worktree> --out <scratch>/genout --tag 3.5.39` → `files_in_manifest=1071`、`candidate_code_digest=8d844854884c64aa42b49a4fd88c8e47ef08ab721fd1e5790e670ccc12362f41`，`sha256sum candidate-manifest.txt` 同值，与 `candidate-meta.txt` 完全一致。临时 worktree 与 genout 已删除并 `git worktree prune`。
- 注记：`candidate-meta.txt` 记录 `commit=d9a5fa7…`（封存时点 docs HEAD），`code_commit=6967bf5…`；终审 HEAD `6d46a0d` 仍为 docs-only，code_digest 不变。

## ⑨ G8 清理与终态：成立（PASS）
- `g8/cleanup.txt` 在 `MANIFEST.txt:529` 与 `SHA256SUMS:527` 内（`30b518d3…`，`sha256sum -c` OK）。
- ADDENDUM 无误导：明确声明 `/mirror-lens` 生产容器由主控在所有者口令下从 `:3.5.37` 切至 `ghcr.io/zggnh12345/mirror-lens:3.5.38`（RepoDigest `ab274b4d…`、healthz 200），并把第 6 节 `:3.5.37` 绑定为切换前历史状态，未声称 3.5.39 上线；与 `g5-real/environment.txt` 的历史时点记录不冲突（后者为 G5 时点快照）。
- `docker ps -a` / `docker volume ls` / `docker network ls` 过滤 `ml-3538|ml-3539|accept` 均 0 命中；`ls dist` = `No such file or directory`。
- 回滚点：`git cat-file -t v3.5.39-cand` = `tag`（annotated），`git rev-parse v3.5.39-cand^{commit}` = `6967bf52d39afd199d03a2bfe98896e7b10f82ab`。
- `git status --porcelain` = 0 行（终审时段）；`git worktree list` 仅主工作树。

## ⑩ 授权边界：成立（PASS）
- `git tag -l v3.5.39` 输出为空（正式版 tag 未生成；仅存在 `v3.5.39-cand`）。
- `timeout 30 git ls-remote origin refs/heads/release/3.5.39 refs/tags/v3.5.39`：**RC=0、输出为空**（网络正常返回，非超时，确认远端无该分支与 tag；本地 untracked 之外无 push）。
- 本地 `main` = `8f50afcd9dc656315a5b52418b1caa144539c64e`（`docs(3.5.38): G8 独立终审 r2 PASS`），≠ `release/3.5.39` = `6d46a0d5…`。
- `docker inspect mirror-lens --format '{{.Config.Image}} {{.Image}} {{.State.Status}}'` = `ghcr.io/zggnh12345/mirror-lens:3.5.38 sha256:c84b58a07161a11fdb442f1a74efc2c9314e3ab40dd40af9c8bf94b3c042f0b4 running`。生产已切 3.5.38（由 GHCR 发布镜像、所有者口令下的 3.5.38 ops 操作），不属 3.5.39 污染；本终审未做任何生产配置修改、部署、push、tag、merge 或 Release。

---

## 清理与现场复核声明
- 自建临时 worktree 仅 `g8r2_base42`（@42fc904），已 `git worktree remove --force` + `git worktree prune`；scratch 产物仅保留本报告与 `g7_check_r2.txt`（校验输出），`g8r2_genout` 已删除。
- 终态回读：`git status --porcelain` = **0 行**、`git worktree list` 仅 `/opt/data/repos/mirror-lens 6d46a0d [release/3.5.39]`、HEAD 未变；无 push/tag/merge/部署/容器重启。

CANDIDATE_READY_3.5.39=PASS
