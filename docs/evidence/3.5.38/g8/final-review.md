# G8 独立终审（3.5.38）

- 仓库/分支：`/opt/data/repos/mirror-lens`，`release/3.5.38`
- 终审 HEAD：`ebbff1fcad3f7f3b4cfbbcf0d4d6a331e2bd486c`；代码 HEAD：`42fc9042a108cd9f399fecfdc224c8613a9d4e86`（其后仅 `docs/evidence` 提交，实测 `git diff b9945e4..HEAD -- . ':(exclude)docs/evidence'` 为 0 行）
- 依据：任务书 R0.11 §6.9、§12 第⑨项及 §6 总表；本终审只取证，未改任何代码（仅新增本报告）
- 终审时间口径：以本轮实跑命令输出为准

## 对 §12 十项合取门的逐项判定

| 项 | 判定 | 依据（实测/回源） |
|---|---|---|
| ① G0 取证齐备、基线日志含 HEAD/argv/RC | 成立 | `g0/VERDICT.txt`：`G0 VERDICT: PASS`，gofmt/vet/build/test-default/race 均 RC=0，`count20-baseline ELAPSED=335 -> T=7300s`，基线 `55aa964bef6bdacef2730e6c18cabe5b4a387034` |
| ② G1 冻结记录含基线三 SHA 与双审报告 | 成立 | `g1/PLAN-FREEZE-R0.11.txt`：taskbook commit `20912e4…`、sha256 `9717c95a…`、blob `b4b0dfc8…`，基线 `v3.5.37=55aa964…`；r0.11 双审 A/B 均 PASS、P0/P1=0 |
| ③ G2 每提交独立可编译、可 revert | 成立 | C1=`47e48f7`、C2=`e7838b2`、C3=`818f7b9`、C4=`b9945e4`；`g4/VERDICT.txt` G4-12 回滚 C4/C3/C2/C1 revert rc=0、build_rc=0（本终审未重跑回滚，仅核归档日志与提交序列） |
| ④ G3 独立复核 P0/P1=0、绑定最终 HEAD | 成立 | `g3/review-impl-r7-a.md` 首行 `VERDICT=PASS P0=0 P1=0`（P2=10 有处置）、`review-impl-r7-b.md` 同为 PASS（P2=4）；两报告均绑定 HEAD=`42fc904`、C1=`47e48f7`；`g3/VERDICT.txt` 登记 r7 双 PASS |
| ⑤ G4 矩阵 G4-01..G4-12、具名 24/27、镜像 revision | 成立 | `g4/VERDICT.txt`：RC 全 0，test/race 顶层 pass 2565、skip 15、fail 0；具名 n38=24、n39=27；count20 单轮 RUN=28、正式 RUN=560；镜像 `mirror-lens:3.5.38-cand` labels version=3.5.38、revision=`42fc904…`（本终审未重跑全量门禁，仅核归档与 `g7/candidate-meta.txt` 的 image_id 一致性） |
| ⑥ G5 真机逐项 PASS | **不成立（阻断）** | 见下节：HTTP 项在 42fc904 PASS、controlled 29/29 PASS，但真实浏览器项在候选镜像上未重拍，仅有旧镜像证据；证据自身登记为待重验状态 |
| ⑦ G6 A/A+配对+显著性全过 | 成立 | `g6/PERFORMANCE.md` 结论 PASS：23 个 benchmark 中 22 个有效样本全部 equal（0 显著变慢、0 显著变快），A/A 门 PASS，无 INCONCLUSIVE；`BenchmarkReplicaTargetsNoSelection` 基线与候选同样失败、如实登记不计入回归判定；冻结记录 `g6/PLAN-G6-FREEZE.txt` r2 绑定 C1=`47e48f7` |
| ⑧ G7 证据树 SHA256SUMS 0 FAIL、双摘要成立 | 部分成立 | `sha256sum -c SHA256SUMS` 实测 338 OK / 0 FAILED；双摘要均可复算（见下节）。但封存时点 `candidate-meta.txt` 的 gates 字段自登记 G5 为待重验、G8=NOT_STARTED，且封存后新增的 `g8/cleanup.txt` 未入清单，故 G7 封存不能覆盖终态 |
| ⑨ G8 清理回读零残留、终审标记、提交后 status 空 | **不成立** | `g8/cleanup.txt` 尚为未跟踪文件（不在 MANIFEST/SHA256SUMS）；其自述仍列 `dist/mirror-lens` 构建产物与 scratch 下两批约 192M 的 g6 测试二进制，未登记清零 |
| ⑩ 全程无 push/tag/Release/合并 main/部署/生产改动 | 成立 | `git ls-remote origin refs/heads/release/3.5.38 refs/tags/v3.5.38` 无输出；本地无 `v3.5.38` tag；远端 `main` 仍为 `55aa964…`；生产容器见下节未变 |

## 第⑥项（G5 浏览器缺口）的判定依据：阻断

- 证据自身口径：`g5-real/VERDICT.txt` 为 `VERDICT=PASS_PENDING_BROWSER_REVERIFY`，并明写浏览器重拍因无人值守限制延期至在场轮次；`G5-STATUS.txt` 同口径；`g7/candidate-meta.txt` 的 gates 字段登记 `G5=PASS_PENDING_BROWSER_REVERIFY`。按任务书 §6.6「G5-real 逐项 PASS」与 §12⑥「缺任一项不得标记……不得改写成 PASS」，待重验状态不满足合取门。
- 绑定关系：浏览器截图/DOM（`g5-real/browser-*.png/txt`）在提交 `42fc904` 中入仓，但其捕获镜像为旧镜像 `sha256:b82558e8…`（revision=`a318aff…`，见该提交内的 `g5-real/environment.txt` 与合入后的 `g5-real/README.md` 镜像行）；候选镜像为 `sha256:253a1f67…`（revision=`42fc904…`）。两者不是同一镜像，浏览器项未在候选镜像上执行。
- 「旧证据可沿用」抗辩不成立：`git diff a318aff 42fc904 -- . ':(exclude)docs/evidence'` 确实只有 `internal/gateway` 3 个文件（`authfail.go`、`registryprivate.go`、`auth_suppression_test.go`），UI/API/web 静态面未变——这只说明回归风险低，不满足任务书把浏览器证据绑定到候选镜像/commit 的机械判据。沿用旧镜像截图等于把未在候选上执行的子项改写成 PASS。
- 结论：浏览器重拍是发布前必须补齐的项，补齐路径为在场轮次用候选镜像重跑真实浏览器项并新留证据（新轮目录，不覆盖旧证据），随后重算清单/摘要并由新的独立终审重新判定。在此之前第⑥项不成立，合取门不成立。

## 代码摘要与候选身份可复现性（实测）

- 代码摘要（§6.8 归属键）：`git ls-files -z -- . ':(exclude)docs/evidence' | sort -z | xargs -0 sha256sum | sha256sum` → `2726bdde5fd7d79b5d1c4665d332f8cdef9ca6a13a83d5a38562b6c1b213b7b3`，文件数 1063，与 `g7/candidate-meta.txt` 的 `code_digest` 逐字一致。
- 候选清单摘要：以基线 worktree（detached `55aa964`）实跑 `python3 scripts/gen_candidate_identity.py --tree . --baseline <base> --out /tmp/g8repro --tag 3.5.38`（RC=0），生成 `candidate_code_digest=a58f70f4480d6de71356953f6387e5916428350611cc4a60cda5220bb4f1b957`，与 meta 登记值一致；新生成的 `candidate-manifest.txt` 与封存版 `diff` 无差异（逐字节相同）。`candidate-identity.json` 仅基线路径字符串不同（临时 worktree 路径 vs 封存时 scratch 路径），不影响清单 digest。本终审临时 worktree 已删除，`git worktree list` 恢复为仅主树。
- 两摘要按任务书 §6.8 分别记录、不要求相等，本项成立。

## G7 清单覆盖率（实测）

- `cd docs/evidence/3.5.38 && sha256sum -c SHA256SUMS`：338 行 OK，FAILED 计数 0。
- MANIFEST 共 338 条目；无漏 `g6/raw`（84 个文件）与 `g6-r1-a318aff`（89 个文件），两者均在 SHA256SUMS 内。
- 清单外文件：磁盘共 341 个文件，SHA256SUMS 排除自身后，清单外为 `MANIFEST.txt`（本身不入清单，属正常自指）与封存后新增的 `g8/cleanup.txt`（未入 MANIFEST、未入 SHA256SUMS、git 未跟踪）。后者是 G8 阶段产物，须在 docs-only 提交前并入清单并重算 SHA256SUMS（注意本报告 `g8/final-review.md` 同理须在提交前入清单）。

## 工作树与生产容器（实测）

- `git status --porcelain -- . ':(exclude)docs/evidence'`：空（代码面干净）。
- 全量 `git status --porcelain`：仅 `?? docs/evidence/3.5.38/g8/cleanup.txt`（G8 清理回读文件未提交），不满足 §12⑨「docs-only 提交后 status 空」的终态（本报告入仓并重算清单后须复核）。
- 生产容器：`docker inspect mirror-lens` → image `ghcr.io/zggnh12345/mirror-lens:3.5.37`（`sha256:2f9c11c1…`）、running、Created `2026-12-24T14:35:00Z`，与封存证据登记的生产镜像一致，本轮未变。无 `ml-3538` 临时容器/卷残留；候选镜像 `mirror-lens:3.5.38-cand` 保留。

## 白名单与提交序列（实测）

`git log --oneline v3.5.37..HEAD` 中代码提交仅 C1–C4，其余均为 `docs/evidence` docs-only 提交。逐提交文件集与计划 `docs/3.5.38-plan.md` §4 白名单逐字一致：

- C1=`47e48f7`：`internal/gateway/authfail.go`、`internal/gateway/registryprivate.go`、`internal/metrics/auth.go`、`internal/gateway/auth_suppression_test.go`
- C2=`e7838b2`：`internal/store/sources.go`、`internal/runner/runner.go`、两份新增测试
- C3=`818f7b9`：仅 `internal/gateway/stale_bench_test.go`
- C4=`b9945e4`：`internal/version/version.go`、`internal/version/release_target_test.go`、`main_r4_test.go`、`scripts/gen_candidate_identity.py`

无白名单外文件。本项成立。

## 结论

十项合取门中第⑥项（G5 浏览器项未在候选镜像上重验）与第⑨项（G8 清理回读文件未入封存清单、终态 status 未达成）不成立，按 §12「缺任一项不得标记」判定为 FAIL。补齐路径：① 在场轮次以候选镜像重跑真实浏览器项并新留证据；② 清理 `dist/` 与 scratch g6 二进制残留或在 cleanup 中登记处置；③ 将 `g8/cleanup.txt` 与本报告并入 MANIFEST/SHA256SUMS 并 docs-only 提交后复核全量 status 空；④ 由新的独立终审对终态重新判定。

CANDIDATE_READY_3.5.38=FAIL
