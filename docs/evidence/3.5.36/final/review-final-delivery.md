# 最终交付独立复核报告（第二轮复核）—— Mirror Lens 3.5.36 R0.7

**VERDICT = PASS（P0=0，P1=0，P2=0）**

- 复核轮次：第二轮复核（针对第一轮唯一阻断项 P1-1 的修正收口）。第一轮报告事实与 P1-1 发现/关闭核验在下方「第一轮 P1-1 保留」一节完整保留，未删改。
- 复核人：独立 Reviewer（未参与 3.5.36 的任何实施、起草、测试或证据生成）。
- 核验时间：2026-12-21T11:21:33+08:00（CST）。
- 核验方式：纯只读（`sha256sum` / `sha256sum -c` / `git show` / `git diff` / `git status` / `sed` / `grep` / `wc`）。未运行任何 go 测试或构建；除本报告外未写入仓库任何文件；未修改任务书、代码或任何既有证据字节；未提交、未推送。

## 所审关键 SHA-256（当场从工作树字节复算）

| 文件 | SHA-256 | 说明 |
| --- | --- | --- |
| docs/3.5.36-unattended-delivery-R0.7.md | `42acb7dbd8a770057b240524caf2d13f10190833cf78ac9a0b48722fd47ed2d2` | 与第一轮一致，未变 |
| docs/3.5.36-unattended-delivery-R0.6.md | `722707d2b37a5c0d0d743f3b1d0265f95857cbc187855e5e4541dd64f7052993` | 与第一轮一致，未变 |
| docs/evidence/3.5.36/g1/PLAN-FREEZE-R0.7.txt | `916e73ede962f278144e28e104facbea2c7d1903d503aceb21dce0dd2bde67fe` | 本轮修正（§4 重绑 + §11 勘误）；第一轮为 `4194762b…` |
| docs/evidence/3.5.36/g1/review-taskbook-r07-a.md | `21404f3213a700d0c76dcc1456677a120b6f6a09ec418b0249b6a07d23bd56d8` | 与第一轮一致，未变 |
| docs/evidence/3.5.36/g1/review-taskbook-r07-b.md | `eecf9a7e6762349ae391d39fc1aeefaf2237e261f74d51f2b9159ca365eaddfd` | 与第一轮一致，未变 |
| docs/evidence/3.5.36/final/final-verdict.md | `ec142a34a5ef1a81b799a7dabd99f6eab0fadc54a25ce48860881b37da8ba463` | 本轮修正（:14 口径）；第一轮为 `506f7046…` |
| docs/evidence/3.5.36/final/candidate-manifest.txt | `52c776e3ba849ed79abfa3da4fad19779aa0f9938efb1e491fc95369732c5c84` | 本轮修正（sha256sums_sha256 同步）；第一轮为 `9412c9a6…` |
| docs/evidence/3.5.36/final/cleanup.txt | `f9893932613674776c07c1ae7d8a1f6a38e8fef5e4349018600cbe7f8a99e8e0` | 与第一轮一致，未变 |
| docs/evidence/3.5.36/MANIFEST.txt | `5738b385ce6415af9be9d0f597a7bec4a7855895703d5832773978ddb6a823c9` | 本轮重算（118 条） |
| docs/evidence/3.5.36/SHA256SUMS | `5d11dc174c4858de60ca4958098f88efe49eaeb96f84e1f109f6c569fdeeb305` | 本轮重算（116 条） |

其余第一轮已核证据文件 SHA 本轮复算均与第一轮记录逐字相同：`g3/review-final.md`=`625dfac1…`、`g4/gates-r07.txt`=`f13953fe…`、`g4/gofmt.log`=`8d8892d3…`、`g5/r07/g5-all.log`=`0b91debc…`、`g5/runtime-summary.md`=`69004094…`、`g6/r07/PERFORMANCE.md`=`bccfc90b…`、`g6/r07/summary.json`=`ff0d216d…`。

---

## 第一轮 P1-1 保留（事实与关闭核验，不删改）

> 以下为第一轮 `review-final-delivery.md` 的 P1-1 原文事实与判定，按第二轮任务要求完整保留；其关闭核验见本节末与下节 1)。

**第一轮 P1-1 —— G1 Reviewer A 报告的冻结 SHA 绑定与交付字节不一致，且 P2 计数在权威汇总处被低报（P1）：**

- **事实 A（冻结记录的绑定）**：`g1/PLAN-FREEZE-R0.7.txt:33-34` 当时写 `Reviewer A 第二轮 … SHA-256 c55640d189af2c4f201cf9b19623c791fea3e3492374b7b167aefca70cc05c3d / VERDICT = PASS；P0=0，P1=0，P2=0`。`git show HEAD:docs/evidence/3.5.36/g1/review-taskbook-r07-a.md | sha256sum` = `c55640d1…`（188 行中间快照，`:19` 写 P2=0），与该绑定一致。
- **事实 B（交付字节）**：工作树中 `g1/review-taskbook-r07-a.md` 实测 SHA = `21404f3213a7…`（270 行完整版），`:21` 写 `P0 = 0 项；P1 = 0 项；P2 = 3 项`，`:260` 写 `P2 = 3 项（P2-N1 / P2-N2 / P2-N3）`。`MANIFEST.txt` 与 `SHA256SUMS` 均绑定 `21404f32…`（当时 `sha256sum -c SHA256SUMS` 115/115 OK）。
- **事实 C（汇总口径）**：`final/final-verdict.md:14` 当时写“A：P0/P1/P2=0”，与任务书上下文“A（PASS P0/P1/P2=0）”一致，但与实际交付字节 P2=3 矛盾。Reviewer B 无此问题：`PLAN-FREEZE-R0.7.txt:36` 绑定 `eecf9a7e…`，交付字节同为 `eecf9a7e…`，P2=4 一致。
- **成因自证**：交付版报告自身 `:13-14` 记载“被提交的本报告是写作中途的 188 行中间快照，本文件现为含 §三–§六 的完整版，需再次提交才能入库”——该再次提交/重绑当时未发生。冻结记录仍指向旧快照，而 MANIFEST/SHA256SUMS 指向新快照。
- **影响判定**：两个版本均为 PASS、P0=0、P1=0；3 项 P2 均非阻断，且不影响任何门槛、统计口径、benchmark 列表或 135 项具名测试集合，故不否定代码候选或 CANDIDATE_READY 实体结论。但“G1 双复核 PASS 与 SHA 绑定”是核验第 1 项明确要求，Reviewer A 的 SHA 绑定客观失败、权威汇总低报 P2 计数，属交付集内部不一致，须修正后收口。
- **第一轮修复建议（二选一，不改任务书字节）**：(a) 将 `g1/PLAN-FREEZE-R0.7.txt:33-34` 的绑定 SHA 更新为 `21404f32…`、P2 更新为 3，并同步 `final/final-verdict.md:14`；或 (b) 将交付的 `review-taskbook-r07-a.md` 回退到已提交的 `c55640d1…`（P2=0）版本，并重算 MANIFEST/SHA256SUMS。任一路径后须复跑 `sha256sum -c SHA256SUMS` 与冻结记录绑定逐项对齐。

**第一轮 P1-1 关闭核验（第二轮实测）：见下节 1)，主控按建议 (a) 完成，判定 CLOSED。**

---

## 第二轮逐项复核

### 1) P1-1 关闭核验：冻结记录 SHA 绑定、P2 计数、勘误 —— CLOSED（通过）

- **冻结记录 §4 重绑**：`g1/PLAN-FREEZE-R0.7.txt:32-34` 现为
  `Reviewer A 第二轮: docs/evidence/3.5.36/g1/review-taskbook-r07-a.md` / `SHA-256 21404f3213a700d0c76dcc1456677a120b6f6a09ec418b0249b6a07d23bd56d8` / `VERDICT = PASS；P0=0，P1=0，P2=3（P2-N1～N-3，均非阻断）；所审 SHA 与本记录第 1 条逐字一致。`
  - 实测 `sha256sum g1/review-taskbook-r07-a.md` = `21404f3213a7…ed23bd56d8`，与冻结记录 `:33` **逐字一致**。✓
  - Reviewer B 绑定 `:36` = `eecf9a7e…`，与交付字节一致（未受影响）。✓
- **P2 计数三处一致**：冻结记录 `:34` = P2=3；报告正文 `:21` = `P0=0，P1=0，P2=3 项`、`:260` = `P2=3 项（P2-N1/N-2/N-3）`；`final/final-verdict.md:14` 现为“A：P0/P1=0、P2=3 非阻断；B：P0/P1=0、P2=4 非阻断，均在冻结记录逐条处置/勘误”。三处口径统一。✓
- **§11 勘误**：`PLAN-FREEZE-R0.7.txt:88-92` 新增“11. 冻结记录勘误（2026-12-21 11:20 +0800）”：记明第 4 节原绑定中间快照 `c55640d1…`（PASS，P2=0），最终交付版为 `21404f32…`（PASS，P0/P1=0、P2=3），“现已按最终交付字节校正绑定与计数”；并声明“两版结论同为 PASS、P0/P1 同为 0，所审任务书 SHA 同为第 1 条值；本勘误不改任何门槛、统计口径、benchmark 列表、具名测试集合或外部授权边界，任务书字节未变”。理由与不影响门槛的说明齐备。✓
- **修正方式合规**：按建议 (a) 只改冻结记录与汇总口径、未改任务书字节（R0.7 SHA 仍 `42acb7db…`）、未改门槛/统计/具名测试集合。✓

### 2) 任务书 SHA、G1 双复核 PASS、R0.6 字节与 G6 样本未改 —— 通过

- R0.7=`42acb7db…ed2d2`、R0.6=`722707d2…2993`，与第一轮、冻结记录第 1 条逐字一致，`sha256sum` 实测无变化。
- G1 双复核均 PASS：A=`21404f32…`（P2=3）、B=`eecf9a7e…`（P2=4），P0/P1 均为 0。
- `git status --short -- docs/3.5.36-unattended-delivery-R0.6.md` 无输出；`git diff 76e5fb70… HEAD -- '*.go' go.mod go.sum` = 0 字节（代码候选未变）。
- R0.6 G6 样本（`g6/aa/`、`aa-run1/`、`aa-rerun/`、`formal/`、`summary.json`、`PERFORMANCE.md`、`PLAN-G6-FREEZE.txt`）与第一轮同 SHA、原路径保留；R0.6 `INCONCLUSIVE`/7.2% 未改写。

### 3) SHA256SUMS / MANIFEST 自洽 —— 通过（附机械自指说明）

- `cd docs/evidence/3.5.36 && sha256sum -c SHA256SUMS`：OK=116，FAIL=0（复核时点实测 116/116 OK，符合第二轮声明）。`MANIFEST.txt` 头声明 `entries: 118`，实测 118 条数据行（文件共 122 行 = 4 头行 + 118 数据行）。`candidate-manifest.txt` 的 `sha256sums_sha256: 5d11dc17…b305` 与实测 `SHA256SUMS` SHA `5d11dc17…b305` 一致。✓
- **机械自指说明（非缺陷）**：本轮 MANIFEST/SHA256SUMS 已把 `final/review-final-delivery.md` 自身纳入绑定，其条目 SHA 为 `704ea511…`（即第一轮报告字节，14144 字节）。第二轮报告按任务要求重写，字节变化后该**单一自指条目**在本报告落盘时即不再匹配，须由主控在最终打包时重新生成 MANIFEST/SHA256SUMS 与 `candidate-manifest.txt` 的 `sha256sums_sha256`。这属“报告不能自含自身最终 SHA”的天然自指，不是交付缺陷，不改变 VERDICT；本 Reviewer 受“除该报告外不得写入任何文件”约束，不代改上述清单。

### 4) G3 F-1/F-2、G4 全门、具名/开关/版本/静态二进制/回滚 —— 仍成立

- 证据 SHA 与第一轮逐字相同（`g3/review-final.md`=`625dfac1…`、`g4/gates-r07.txt`=`f13953fe…`、`g4/gofmt.log`=`8d8892d3…`）。F-1（gofmt stdout 空）与 F-2（正式门 HEAD/ARGV/START/ENV/RC 横幅）结论不变；`gates-r07.txt` 全 RC=0、targeted-repeat 4745s 无 FAIL、具名 135/缺失 0、开关默认 false、check-version 3.5.36、静态二进制无动态段 SHA `8439769a…`、回滚冲突 abort + e967e1d revert 后测试 RC=0。

### 5) G5 6/6 PASS、D-7 达标、未宣称提速 —— 仍成立

- `g5/r07/g5-all.log`=`0b91debc…`、`g5/runtime-summary.md`=`69004094…` 与第一轮一致；6/6 PASS、D-7 三阈值达标、明确“不宣称实际提速”。

### 6) G6 R0.7 PASS、口径未变、预算沿用、无复用/放宽 —— 仍成立

- `g6/r07/PERFORMANCE.md`=`bccfc90b…`、`g6/r07/summary.json`=`ff0d216d…` 与第一轮一致；A/A 7 轮交错、统计脚本仅改 EV 路径、预算逐字沿用 R0.6 第 41–45 行、df 峰值 272 KiB 留痕、总体 PASS、A/A cand AddSourceHost ns P50 相对差 0.8%、不宣称提速。

### 7) final 三件一致、外部动作未执行、无敏感信息 —— 仍成立

- `final-verdict.md` 仍为 CANDIDATE_READY，`:16` 记 F-1/F-2 闭合，`:33-35` 外部边界“未执行”；`cleanup.txt`=`f9893932…` 未变；`candidate-manifest.txt` 仅同步 sha256sums_sha256，候选/证据/基线 HEAD、版本、静态二进制 SHA 字段未变。
- `git tag -l` 最大 `v3.5.35`（无 v3.5.36）；`origin/main`=`89b077a`（基线）；当前分支 `feat/3.5.36-blob-handover`；`image_identity: 未绑定` → push/tag/Release/镜像/合并 main/生产部署/生产库/源站探测均未执行。
- 全树敏感信息模式（凭据/token/签名 URL/认证头）0 命中。

---

## 观察（不计入 P0/P1/P2）

- 主 G4 门日志横幅 HEAD 为 `bf5be07…` 而非最终 HEAD `2aab7cd5…`；代码字节相同，绑定在代码层面成立（见第一轮 §2）。
- `g4/named-tests.log` / `static-binary.log` / `versions.txt` / `diffs.log` / `rollback.log` 未逐份具备 `HEAD/ARGV/START/ENV/RC` 全五要素（辅助日志）；`cleanup.txt:14` 的“齐全”表述对正式门日志成立、对辅助日志略宽。
- 回滚演练 HEAD 为 `d769020…`（`rollback.log:1`），非最终 HEAD，但覆盖 §16.3 全部实现提交。

## 结论

第一轮唯一阻断项 P1-1 已按建议 (a) 完整修正：冻结记录 §4 重绑最终交付版 SHA 并在 §11 留勘误，final-verdict 与报告正文 P2 计数统一为 3（均非阻断），任务书字节与所有门槛/统计/benchmark/具名测试集合未动。`sha256sum -c SHA256SUMS` 在复核时点 116/116 OK，其余第一轮通过项全部成立。

**第二轮复核 VERDICT = PASS（P0=0，P1=0，P2=0）。** 本地候选满足 CANDIDATE_READY；外部发布动作仍需另行授权。唯一待办为主控在最终打包时重新生成本报告自指清单条目（见 §3），非交付缺陷、不阻断。
