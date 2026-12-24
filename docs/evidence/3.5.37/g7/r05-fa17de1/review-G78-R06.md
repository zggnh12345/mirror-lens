VERDICT=PASS

# G7-8 R0.6 独立终核（HEAD 6e339bc8a83430925a4b1b9fc0e66534a39f91ec，冻结任务书 R0.6 §9.3）

## 逐项核验表

| # | 核验项 | 结论 | 证据（文件:行号或字段） |
|---|---|---|---|
| 1 | 预登记先于运行、规则冻结不变 | PASS | `evidence/speed-pairs-r06.jsonl:4` 预登记行 ts=2026-12-24T11:27:45+0800，位于全部 6 臂记录（行5-10）之前；`speedr06.py:24` 先写预登记、`:28` 才进循环；规则字段与冻结 §9.3（`docs/3.5.36-unattended-delivery-R0.6.md:517-523`：合格目标+真实样本可重复改善）一致 |
| 2 | N=3 交错顺序 | PASS | 预登记 `order_pairs=[[on,off],[off,on],[on,off]]`（`speed-pairs-r06.jsonl:4`；`g7-8-r06.json:15-28`）；产物行序 p1 on→off（jsonl 行5,6）、p2 off→on（行7,8）、p3 on→off（行9,10），与预登记一致 |
| 3 | 同一 Blob / 同一真实合格目标 / 同源池 | PASS | 预登记 blob=sha256:973cd1…dd55 size=29795825（jsonl:4）；6 臂 `bytes=29795825, sha_ok=true, len_ok=true`（jsonl:5-10）；目标模板 manual docker=[2,1]、dockerproxy 首、hub4 星标（jsonl:4；`g7r05.py:377` sched-order；`g7r05.py:284-300` 下载按 digest 校验）。p3-off 争议见第 7 项裁定 |
| 4 | 每轮冷缓存 | PASS | `g7r05.py:90-95` 每臂 rmtree staging 后重建空 cache 并复制同一模板 DB；6 臂响应头 `X-Ml-Cache=MISS`（jsonl:5-10）；p3 两臂 config 仅 `seamless_switch` 一项不同（`staging/r6-p3-{on,off}/config.yaml` parallel 段） |
| 5 | 版本 / 二进制一致 | PASS | 预登记 `candidate_sha256=52237da3…ba1b76`（jsonl:4）；独立 `sha256sum bin/mirror-lens-cand` = 52237da3…ba1b76 一致；产物头 `HEAD=6e339bc8…91ec`（jsonl:1、g7-8-r06.json:1）与仓库 HEAD 一致；各臂日志首行 commit=fa17de1b…（如 `evidence/r6-p3-off-redacted.log:1`，为二进制内嵌构建 commit，与预登记二进制 sha 对应） |
| 6 | 关臂零接管 | PASS | 3 个 off 臂 `handover_count=0, probe_count=0, handover_lines=[], probe_lines=[]`（jsonl:6,7,10）；off 日志无 P3/接管行（`evidence/r6-p1-off-redacted.log:1-19`、`r6-p2-off-redacted.log:1-30`、`r6-p3-off-redacted.log:1-31` 仅启动/官方 CDN allowlist 行18-19/后台 runner 行） |
| 7 | p3-off 同源可比性（争点） | PASS（合法对侧臂，见下方裁定） | 头 `g7r05q-hub4,registry-1.docker.io`（jsonl:10）；原始日志 `logs/r6-p3-off.log:32`「8 段 × 2 源 …（g7r05q-hub4 0.6MB/s，registry-1.docker.io 0.0MB/s）」与头集合一致；代码语义见裁定段 |
| 8 | 中位改善与最坏单轮（独立重算） | PASS，与 summary 一致 | 重算：p1 (12.405-30.145)/30.145 = -58.85%；p2 (10.271-63.372)/63.372 = -83.79%；p3 (12.808-62.033)/62.033 = -79.35%；median_on=12.405、median_off=62.033 → imp=(62.033-12.405)/62.033=80.00%（80.0026）；worst=max=-58.85%。与 jsonl:11 summary（imp_pct=80.0, worst_rel_pct=-58.85, valid_pairs=[1,2,3]）及 `g7-8-r06.json:36-61` 完全一致。门槛：80.00%≥10% 且 -58.85%≤5%（无单轮劣化>5%）→ PASS。计算口径与 `speedr06.py:45-63`（valid 定义、median、worst 公式）一致 |
| 9 | on 轮有效性（handover_count≥1） | PASS | p1/p2/p3-on 均 `handover_count=1, probe_count=1`（jsonl:5,8,9），满足预登记有效性规则（jsonl:4 rule 字段；`speedr06.py:45-47`） |
| 10 | on 三态与接管行真实性 | PASS | 见下方第 11-13 项逐轮核对；三态由 `g7r05.py:317-320` 从日志特征+下载完整性导出，三轮均为 `{parallel_prefetch_complete:false, frontier_delivery_complete:true, handover_genuinely_complete:true}`（jsonl:5,8,9），与行级证据吻合（下） |
| 11 | p1-on 接管衔接 | PASS | probe `offset=7127365 source=g7r05q-dockerproxy`→handover `source=g7r05q-hub4 offset=10740046 lead=573431`（`evidence/r6-p1-on-redacted.log:21-22`，时间间隔 1.304s）；offset 差 3,614,681 ≤ 3.5MiB 重叠环上限，handover offset 落在里程碑 8388608@9.855s 与 12582912@11.158s 之间（jsonl:5 milestones），lead>0；此臂为单流路径（头仅 `g7r05q-dockerproxy`，原始日志无并行填充完成行 `logs/r6-p1-on.log:22-23`），故 parallel_prefetch=false 属实 |
| 12 | p2-on 接管衔接 | PASS | probe `offset=4194304`→handover `offset=4194304 lead=655360`（`evidence/r6-p2-on-redacted.log:19-20`，间隔 0.246s）；里程碑 4194304@5.4s 后加速至 8388608@8.651→29360128@10.270（jsonl:8）；原始日志 `logs/r6-p2-on.log:22` 并行完成行源速 dockerproxy 0.0 / hub4 4.7 MB/s，佐证接管后由 hub4 供数 |
| 13 | p3-on 接管衔接 | PASS | probe `offset=4194304`→handover `offset=4194304 lead=1212416`（`evidence/r6-p3-on-redacted.log:20-21`，间隔 0.342s）；里程碑 8388608@11.470 后 12582912@11.620→29360128@12.808 爆发段（jsonl:9）；原始日志 `logs/r6-p3-on.log:22` 源速 dockerproxy 0.0 / hub4 4.0 / registry 0.0 MB/s。p2/p3 的 probe offset 同为首 chunk 边界 4194304 且与 handover offset 完全一致、lead 为正（655360 / 1212416），衔接自洽 |

## p3-off 争点裁定（代码回源）

**裁定：p3-off 是同源池、同模板、同 Blob 的合法 off 对侧臂；三对均以「seamless_switch 开/关」为受控变量比较，不以各臂预检子集完全相同为前提。其首源差异不构成不可比，且结论对剔除 p3 不敏感（见敏感性）。**

1. **响应头语义分两路**：单流路径写 `plan.Source`（`internal/gateway/stream.go:1031-1033`，发头时点固定，见 `:1038` sealed 注释），p1-on 头 `g7r05q-dockerproxy` 即首源慢源名（接管后 `plan.Source` 更新在 `stream.go:735`，已发头不变）；并行路径写 `strings.Join(parNames(srcs), ",")`（`internal/gateway/parallel.go:615`），`parNames` 按 srcs 序返回各源名（`parallel.go:1872-1878`）。off 三臂与 p2/p3-on 均为并行路径（原始日志均有并行填充完成行），故其头是并行参与源集合，非单一供数源。
2. **首名可读作 srcs[0]（首个通过预检的调度序源）**：`parPreflight` 先把官方源提前、其余按 targets 序（`parallel.go:1147-1155`），按 idx 保序拼 srcs（`parallel.go:1307-1322`）；`preferMirrors` 仅把官方源稳定后移（`parallel.go:36-43`，调用点 `:363`），不改变镜像相对序；targets 序由调度候选序决定（`gateway.go:1193-1224`，head=CandidatesN 后接官方）。srcs[0] 实际供第 0 段并任 frontier owner（`parallel.go:567,579,651,698`）。故首名＝首个通过 Range 预检且总长一致的镜像源（预检并发、5s 超时 `parallel.go:1143`、两台镜像一致即早停 `:1256`），失败/被取消者不在集合内。
3. **p3-off 的集合漂移是运行期预检结果，非配置漂移**：两臂 config 仅 seamless_switch 不同、模板同源（第 4 项）、头与原始日志源集合/源速一致（`logs/r6-p3-off.log:32`：hub4 0.6MB/s 主供、官方 0.0）；dockerproxy 未进集合即该轮预检未通过/超时，与 p1/p2-off 集合 {dockerproxy,hub4}、p3-on 集合 {dockerproxy,hub4,官方} 同属预检子集的正常轮间方差——若以集合全等为有效条件，p1（单流 vs 并行）、p3（3 源 vs 2 源）亦必剔除，仅剩 p2 一对，与预登记明文规则冲突。
4. **预登记规则即冻结口径**：有效对定义仅 handover_count≥1 + 双臂 sha_ok/len_ok（jsonl:4 rule；`speedr06.py:45-47`），无响应头全等条款；§9.3（`docs/3.5.36-unattended-delivery-R0.6.md:517-523`）要求合格目标（星标 hub4，三臂 on 均实际接管、off 三臂 hub4 均为并行参与源）与可重复改善。事后新增头集合全等门槛属改规则，不采。
5. **日志侧旁证**：p3-off 仅 request_id=35e6d1d3c9f07941 两次官方 CDN allowlist 放行（`evidence/r6-p3-off-redacted.log:18-19`，11:30:00.650 / 11:30:07.422，间隔与并行分片向官方取段相符）、无 P3/接管、无并行填充完成行于脱敏快照（原始日志 `logs/r6-p3-off.log:32` 有完成行，见 P2-1）；里程碑 16777216@12.815→20971520@62.003 的长尾与 hub4 低速（0.6MB/s）一致，sha_ok 全长校验通过，非异源内容。
6. **敏感性（剔除 p3 后结论不变）**：仅 p1+p2 重算 median_on=11.338、median_off=46.759、imp=75.75%，worst=-58.85%，仍满足中位≥10% 且单轮劣化≤5%。即便按最严口径排除 p3，PASS 方向不变——但按预登记 N=3 口径 p3 保留为有效对，valid=[1,2,3] 成立。

## P0 / P1 / P2 清单

### P0（阻断：0 项）
- 无。

### P1（不阻断本轮 PASS，须在档案中显式留痕：1 项）
- P1-1 p3-off 首源子集漂移未在预登记中预定义处理口径：建议在 G7-8 档案补一句敏感性记录（剔除 p3 后 imp=75.75%、worst=-58.85%，结论不变），并明确今后轮次并行臂以「同模板同源池 + seamless 开关」为受控变量、预检子集方差为已知运行噪声，避免再次争点。证据：jsonl:9-10 两臂头集合不同；`logs/r6-p3-off.log:32`。

### P2（证据呈现瑕疵，不影响结论：2 项）
- P2-1 脱敏日志为下载中快照，`parallel_done_lines=[]` 致三态中 parallel_prefetch_complete 全 false，与原始日志的并行填充完成行不一致（p2/p3-on、off 臂原始日志均有完成行，如 `logs/r6-p2-on.log:22`、`logs/r6-p3-off.log:32`；p1-on 单流无完成行属实）。三态的 handover/frontier 两项不受影响；建议归档时以原始日志完成行为准或注明快照时点。`g7r05.py:302-320` 的特征提取在下载返回后取快照是成因。
- P2-2 p2-off 里程碑首 16MiB 在 t≈49.5s 一次性到达（jsonl:7），为客户端缓冲攒批读的表象而非服务端瞬时供数；total_s 口径（`g7r05.py:285-300` 请求至 EOF）不受影响，仅里程碑形态需知悉。

## 结论数值复述
- p1: 12.405 / 30.145（-58.85%）；p2: 10.271 / 63.372（-83.79%）；p3: 12.808 / 62.033（-79.35%）
- median imp = 80.00%（≥10% PASS）；worst = -58.85%（即最大改善轮，无单轮劣化，≤5% PASS）；valid=[1,2,3]
- 与 `speed-pairs-r06.jsonl` summary（jsonl:11）逐项一致
