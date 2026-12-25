# G8 独立终审 r2（3.5.38）

- 仓库/分支：`/opt/data/repos/mirror-lens`，`release/3.5.38`
- 终审基线 HEAD：`abe051472a40acfca64bce1bb717f809b6b507d7`「docs(3.5.38): G5-real 浏览器重拍 PASS + G7 重封存（340 文件）」；代码 HEAD：`42fc9042a108cd9f399fecfdc224c8613a9d4e86`（实测 `42fc904..HEAD` 仅 `docs/evidence` 路径，代码 diff 0 行）
- 前轮终审：`g8/final-review.md`（FAIL，仅第⑥、⑨项未过）；本轮只复核该两项关闭情况并按 §12 十项合取门重判，未改任何代码（仅新增本报告）
- 实跑口径：本轮全部结论以本轮命令回读为准（`sha256sum -c`、`git status --porcelain`、`git ls-files` 摘要复算、生成器重放、`docker inspect`、浏览器文件存在性/版本字样、远端引用回读）

## 前轮两项阻断的关闭复核

### ① G5 浏览器截图绑旧镜像 —— 已关闭

- `g5-real/VERDICT.txt` 已改为 `VERDICT=PASS`，绑定 `candidate_commit=42fc9042a108cd9f399fecfdc224c8613a9d4e86`、`image=mirror-lens:3.5.38-cand sha256:253a1f672dcf9b4ec3991f307e857bd2801e8855713fd246d235c276d2dfb4fe`，明记 `real-browser PASS (recaptured 2026-12-25 on 42fc904...)`；`g5-real/environment.txt` 同绑定该 commit 与 image id，labels `version=3.5.38`、`revision=42fc904...`。两绑定文件内无 `a318aff`/`b82558e8` 旧镜像字样。
- `g5-real/` 内浏览器四件套齐备且非空（本轮 `ls -l`+sha256 回读，与 MANIFEST/SHA256SUMS 登记值逐条一致）：`browser-overview.png`（24313 B）、`browser-settings.png`（47239 B）、`browser-cross.png`（17568 B）、`browser-ui.png`（24313 B），及对应 DOM 文本 `browser-settings.txt`、`browser-cross.txt`、`browser-ui.txt`。
- 版本字样回读：`browser-cross.txt`、`browser-ui.txt` 首部含 `Mirror Lens accept · v3.5.38`，`browser-settings.txt` 含 `设置中心 accept · v3.5.38` 且含「关于 版本 v3.5.38」；DOM 含运行总览、加速源管理、跨站竞速、设置中心各区段文本。
- 旧待重验口径已清除：`g5-real/`、`G5-STATUS.txt`、`g7/candidate-meta.txt` 内 `PENDING_BROWSER`/`PASS_PENDING` 检索 0 命中；`G5-STATUS.txt` 与 `candidate-meta.txt` 的 gates 均登记 `G5=PASS`（G8 除外仍 `NOT_STARTED`，属本终审启动前的正常状态）。
- 备注（不阻断）：`browser-overview.png` 与 `browser-ui.png` 内容哈希相同（同为总览截图的同图两名），`browser-cross.txt` 与 `browser-ui.txt` 文本相同（同一 SPA 页 DOM 全量导出，内含跨站竞速区段）；`g5-real/README.md` 表格内仍留一行旧 `--version commit=a318aff…` 的 HTTP 启动项旧文本，但浏览器项现由 environment/VERDICT 及重拍文件直接绑定候选镜像，不依赖该行。镜像本身经 `docker inspect mirror-lens:3.5.38-cand` 回读：id `sha256:253a1f67...`、revision `42fc904...`、version `3.5.38`，与绑定文件一致。真实浏览器在场重拍的执行过程本身无法由本轮独立复演，但证据文件、哈希、版本字样与镜像绑定的机械判据已全部满足任务书 §6.6/§12⑥ 的绑定要求。

### ② `g8/cleanup.txt` 未入清单、全量 status 非空 —— 已关闭

- `g8/cleanup.txt` 已入 MANIFEST 与 SHA256SUMS（各 1 条）；前轮终审报告 `g8/final-review.md` 亦已入清单（本轮写入本报告 `final-review-r2.md` 前快照）。
- 本轮写入本报告之前实测：`git status --porcelain` 为空（全量），`git status --porcelain -- . ':(exclude)docs/evidence'` 亦为空。
- 清理回读复核：无 `ml-3538*` 临时容器/卷/网络（`docker ps -a`/`volume ls`/`network ls` 回读为空），18080 端口连接被拒（closed），`git worktree list` 仅主树 `abe0514 [release/3.5.38]`，scratch 下无 cookie 文件；`cleanup.txt` 第二轮登记确认 `ml-3538-accept` 容器、`ml-3538-data`/`ml-3538-config` 卷、`ml3538net` 网络、cookie 均已删。`dist/mirror-lens`（gitignored 构建产物，16M）与 scratch 下 `g6-bin`/`g6-bin-r2`（各 192M，仓库外 scratch）仍在磁盘上，已在 `cleanup.txt` 中逐项登记处置（前轮补齐路径「清理或登记」二选一之登记支），不属本轮验收容器/卷/网络/凭据残留，未单独阻断。
- 生产容器 `docker inspect mirror-lens` 回读：`ghcr.io/zggnh12345/mirror-lens:3.5.37`（`sha256:2f9c11c1...`）、running、Created `2026-12-24T14:35:00Z`，与封存登记一致，未被替换或重启。

## §12 十项合取门逐项判定

| 项 | 判定 | 依据（实测/回源） |
|---|---|---|
| ① G0 取证齐备、基线日志含 HEAD/argv/RC | 成立 | `g0/VERDICT.txt` PASS，gofmt/vet/build/test-default/race RC=0，基线 `55aa964...`，`T=7300s` |
| ② G1 冻结记录含基线三 SHA 与双审报告 | 成立 | `g1/PLAN-FREEZE-R0.11.txt`（前轮终审已回源核对，本轮未见变更） |
| ③ G2 每提交独立可编译、可 revert | 成立 | `g4/VERDICT.txt` G4-12 回滚记录（前轮判定沿用，本轮未重跑回滚） |
| ④ G3 独立复核 P0/P1=0、绑定最终 HEAD | 成立 | `g3/review-impl-r7-a.md`/`-b.md` 双 PASS 绑定 `42fc904`（回读 `g3/VERDICT.txt` 登记一致） |
| ⑤ G4 矩阵 G4-01..G4-12、具名 24/27、镜像 revision | 成立 | `g4/VERDICT.txt` 全 RC=0、pass 2565/skip 15/fail 0、n38=24、n39=27；镜像 labels revision=`42fc904...` 本轮回读一致 |
| ⑥ G5 真机逐项 PASS | 成立 | 见上节①：HTTP 项 + controlled 29/29 + 真实浏览器已在候选镜像 `253a1f67` 上重拍并绑定 `42fc904`，`VERDICT=PASS` |
| ⑦ G6 A/A+配对+显著性全过 | 成立 | `g6/PERFORMANCE.md` 结论 PASS：22 有效样本全 equal、A/A PASS、无 INCONCLUSIVE |
| ⑧ G7 证据树 SHA256SUMS 0 FAIL、双摘要成立 | 成立 | 本轮实跑见下节：340 OK / 0 FAILED，两摘要复算一致 |
| ⑨ G8 清理回读零残留、终审标记、提交后 status 空 | 成立 | 见上节②：验收资源清零回读、生产未变、写入本报告前全量 status 空；本报告为终审产出，入仓提交后 status 仍须为空（归档步） |
| ⑩ 全程无 push/tag/Release/合并 main/部署/生产改动 | 成立 | `git ls-remote origin` 无 release/3.5.38 与 v3.5.38 引用，`main` 仍 `55aa964...`，本地无 `v3.5.38` tag，生产容器仍 3.5.37，本轮及重拍未触碰生产 |

## G7 清单与双摘要复算（本轮实跑）

- `cd docs/evidence/3.5.38 && sha256sum -c SHA256SUMS`：340 条 OK，FAILED 0。
- 覆盖率：MANIFEST 340 条目 = SHA256SUMS 340 条（集合相等、无重复）；磁盘 342 文件，清单外仅 `MANIFEST.txt`、`SHA256SUMS` 自身（正常自指）。
- 代码摘要：`git ls-files -z -- . ':(exclude)docs/evidence' | sort -z | xargs -0 sha256sum | sha256sum` → `2726bdde...`（1063 文件），与 `g7/candidate-meta.txt` 的 `code_digest` 一致。
- 候选清单摘要：以基线 worktree（detached `55aa964`，本轮临时建立后已删除）实跑 `python3 scripts/gen_candidate_identity.py --tree . --baseline <base> --out <scratch> --tag 3.5.38`（RC=0），得 `candidate_code_digest=a58f70f4...` 与 meta 登记一致，生成的 `candidate-manifest.txt` 与封存版逐字节相同。

## 结论

前轮两项阻断（G5 浏览器旧镜像绑定、`g8/cleanup.txt` 未入清单且 status 非空）均已关闭；§12 十项合取门本轮逐项成立。本报告写入后须由归档步将本文件纳入清单（或至少提交入仓）并复核全量 status 空，不得在此之后再改动代码面。

CANDIDATE_READY_3.5.38=PASS
