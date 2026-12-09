# G1 事后补证显式重签报告（3.5.28 R0.29）

- 执行者：独立 Reviewer（未参与 3.5.28 任何代码修复、测试编写、证据整理或文档修订；本次为独立只读重签核查）。
- 时间：2026-12-10T05:08:17+0800（UTC 2026-12-09T21:08:17Z）。
- 被测工作树：`/opt/data/cache/scratch/ml3528-delivery-candidate-r2`。
- 当前 HEAD：`20da94f9a480415761189e0342cec853a7ea6683`。
- 最终代码 SHA：`c4955334cac0bfce49cd7df3326007815028a7d1`（职责范围锚点；经核为 HEAD 祖先）。
- 约束遵守：只读核查；仅新增本报告一个文件；未修改任何其它文件；未提交；未接触产品代码；未执行 push/tag/release/deploy；未采信实施方自报结论，所有判定以文件原文、实测哈希与 git 命令输出为准。

---

## 0. 证据文件与实测 SHA-256

以下 SHA-256 由本次在被测工作树上用 `sha256sum` 实测，`git status --porcelain` 为空（工作树干净），与文件原文逐字节对应：

| 文件 | SHA-256（实测） |
|---|---|
| `docs/evidence/3.5.28/independent-reviews/REVIEW-G1-POSTREVIEW-FINAL.md`（原报告） | `a26b574bbbceb7a4a6245fc9a9495d01d0c80adb8ecc857b285ea185fbbdcb2c` |
| `docs/evidence/3.5.28/g2/g1-postreview/ERRATA-3afcb2f.md`（处置登记） | `62a8a2cbfd52eb299410003f9ef39edcbe2dd7d9f2e327b0f6c6e1009522432d` |
| `docs/evidence/3.5.28/independent-reviews/FINAL-G3G4-REVIEW.md`（独立终审） | `d787aeea88c24b2b008ec6d49d3e5e89faf06ded90f6ec06b44b685f472ce4c9` |
| `docs/evidence/3.5.28/g3/81-FINAL-LEDGER.csv`（81 项台账） | `7356a68e82dee84a0114b48c69798798135543cc81f4363af163c6e53bbf6631` |
| `docs/drafts/3.5.28-r29/3.5.28-R0.29-身份清单.txt`（身份清单） | `1133a192a125d8ea8be54743d6eaee40f426389f70e0043c478ead19c6ca49c1` |

补充核对件（非指定五件，仅用于验证重绑登记的实际存在与内容）：`docs/evidence/3.5.28/final/RELEASE-REBIND.md`，SHA-256 `12ac5a1300a479f3ed4cd07b27edef0a7a4f2219490d02166f43bdd837e73433`。

原报告 SHA 自证未被改写：`ERRATA-3afcb2f.md:4` 记录的原报告 SHA-256 即为 `a26b574…`，与本次实测一致；`ERRATA-3afcb2f.md:5` 明写「只登记处置事实，不改写原报告的三态判定」。故本次重签是**后发证据对原 finding 的覆盖**，不是原报告改写，也不是把 `CHANGES_REQUIRED` 回写为 `ACCEPTED`。

---

## 1. 逐项判定

原报告 `REVIEW-G1-POSTREVIEW-FINAL.md:15` 裁定 `CHANGES_REQUIRED`；阻断项列于 `:283`（DRIFT-01）、`:284`（BIND-01）、`:285`（G3-SCOPE-01），放行顺序见 `:299–307`。逐项核如下。

### 1.1 DRIFT-01（原报告 `:283`，P1 阻断）— **已覆盖关闭**

- 原 finding：复核末段工作树出现 4 项非 docs 未提交变更（`f5_endpoint_test.go`、`web/app.css`、`web/index.html`、新增 `endpoint_ui_edit_batch_test.go`），最终快照未冻结；原报告 `:251–253` 要求提交为新最终 SHA（路径 A）或还原（路径 B）后方可重签。
- 覆盖证据：
  - `ERRATA-3afcb2f.md:9–13`：4 项变更已提交为 `3afcb2ff3d60923297bfaa4103b4adad0ee48926`；后续 `c5bc4601228c08dc7150c4a9b9f8b324cbcfe774` 为 docs-only，记 `git diff --name-only 3afcb2f..HEAD -- . ':(exclude)docs'` 为 0 行，工作树干净，冻结为 `3afcb2f`。
  - 本次实测复核：`git diff --name-only 3afcb2f..c5bc460 -- . ':(exclude)docs'` 输出 0 行；`git status --porcelain` 为空。
  - `FINAL-G3G4-REVIEW.md:20–24`：入场 HEAD 与终检 HEAD 均为 `c4955334…`，工作树 0 项；明列 `git diff 3afcb2f..c495533` 为 10 文件（3 代码/测试 + 7 docs + 2 PNG），即 UI 增量在终审前有明确 diff 交代。
  - 身份清单 `:356`：`FINAL_CODE_SHA=c4955334cac0bfce49cd7df3326007815028a7d1`，并记 `git diff c495533..HEAD -- . ':(exclude)docs'` 实测 0 行、工作树干净；本次在 HEAD `20da94f9` 上复测该 diff 同为 0 行。
- 判定：走了原报告 `:252` 路径 A —— 变更先由 `3afcb2f` 固定，再由 `c4955334` 收口为最终代码 SHA 并更新登记；`FINAL-G3G4-REVIEW.md:86–101` 在 `c4955334` 上重跑 gofmt/build/vet/test/race 与 6 项 UI 具名测试，全部 rc=0（`:95`/`:96` 为 36 ok / 0 FAIL，`:97` 为 6/6 PASS）。快照已冻结、门禁已覆盖最终代码。**该项关闭。**

### 1.2 BIND-01（原报告 `:284`，P1 阻断条件④）— **已覆盖关闭**

- 原 finding：G3/G4 报告与台账绑定 `06336f2`/`6ac835b`，未按 §26.7 登记重绑到冻结快照；原报告 `:284` 要求 G3 补重绑登记、G4 重跑。
- 覆盖证据：
  - `FINAL-G3G4-REVIEW.md:14`：明确「同意按 §26.7 将 G3/G4 重绑到最终候选 `c4955334…`」；`:20–24` 记录入场/终检 HEAD 与 diff 范围；`:86–113` 为在最终 SHA 上的新门禁与 G0 基线 `a5be2d4` 对照（`:23` 记基线 HEAD），结论 `:113` 为 `G4_PASS`，非复用旧 pre-gate 运行。
  - 身份清单 `:360`：`G3_FULL/G4_FORMAL 均绑定 FINAL_CODE_SHA`，重绑登记指向 `final/RELEASE-REBIND.md`。
  - `RELEASE-REBIND.md:1–5` 登记最终 SHA `c4955334` 与文档 HEAD、`git diff` 0 行；`:16–26` 载明独立终审 ACCEPTED、`G4_PASS`，并逐字指出 `G3-SCOPE-01`/`BIND-01`/`G4-SCOPE-01` 已由本次全范围 G3 与正式 G4 解除，治理登记 `G1_POSTREVIEW = ACCEPTED`（`:26`）。
- 判定：重绑目标由原报告时点的 `e264f0a`/`22c2205` 随代码收口前移至实际冻结的最终 SHA `c4955334`，符合原报告「冻结后的最终 SHA」的实质要求；G4 系带 G0 对照重跑。**该项关闭。**

### 1.3 G3-SCOPE-01（原报告 `:285`，P1 阻断条件④）— **已覆盖关闭**

- 原 finding：独立 G3 仅 9/36 包 + 4 包 race，其余 27 包无独立覆盖，不能充当 §26.6 条件④的「对应全范围 G3 独立 PASS」；原报告 `:268`、`:305` 要求冻结后在最终 SHA 上由独立者跑 `./...` test + race。
- 覆盖证据：
  - `FINAL-G3G4-REVIEW.md:12`：结论 `ACCEPTED`（全范围 G3 通过）；`:95` 记 `go test ./... -count=1 -timeout=90m` rc=0、**36 ok / 0 FAIL**；`:96` 记 `CGO_ENABLED=1 go test -race ./... -count=1 -timeout=120m` rc=0、**36 ok / 0 FAIL** 且无 DATA RACE；`:144` 复述「全范围 G3：go fmt/build/vet/test/race 全 rc=0，36 包 ok，UI 6 项 PASS」。
  - 身份清单 `:360` 复述「独立终审（36 包 test+race 全 rc=0、G0 `a5be2d4` 对照无新增确定性失败）= ACCEPTED/G4_PASS」；`RELEASE-REBIND.md:19–20` 同载。
  - 台账一致性（程序复算 `81-FINAL-LEDGER.csv`）：81 数据行（`:2–82`），`ACCEPTED` 63 行 + `CLOSED` 15 行 = 78 CLOSED，3 行 `DEFERRED_BY_OWNER_SCOPE`（`:75` R-10、`:80` P2-4、`:82` P2-6），与 `FINAL-G3G4-REVIEW.md:126`、身份清单 `:362` 的「78 CLOSED + 3 DEFERRED_BY_OWNER_SCOPE」一致。**该项关闭。**
- 判定：独立全仓 36 包 test + race 已在最终 SHA `c4955334` 上执行且全绿，窄范围限制已被取代。**该项关闭。**

---

## 2. 覆盖关系声明（关键）

本次重签**不改写** `REVIEW-G1-POSTREVIEW-FINAL.md`。该文件仍保持 `CHANGES_REQUIRED` 原文，实测 SHA `a26b574…` 与 `ERRATA-3afcb2f.md:4` 登记值一致。三项 finding 是由下列**后发独立证据**覆盖关闭：

1. `ERRATA-3afcb2f.md:9–13`（DRIFT-01 的提交冻结与 docs-only 后续）；
2. `FINAL-G3G4-REVIEW.md:14, 20–24, 86–113, 126, 141–146`（全范围 G3、正式 G4、重绑、台账核对）；
3. `RELEASE-REBIND.md:1–5, 16–28`（§26.7 终态登记）；
4. `3.5.28-R0.29-身份清单.txt:356, 359–363`（最终代码 SHA 与治理口径登记）。

身份清单 `:1` 头部声称 `G1_POSTREVIEW=ACCEPTED`，其依据在同文件 `:359` 逐字列出为「G1 终审 + ERRATA 处置 + FINAL-G3G4-REVIEW」；`:363` 进一步声明该文件第 1 行与 `:359–362` 为状态口径唯一来源，且明确「历史时点矩阵保留原文、不作为当前状态」，不回写原报告字节。故头部声称与本覆盖关系一致，不构成自相矛盾。

保留不伪造的残余：`ENV-01`（`TMPDIR=/opt/data` 权限差异）仍为 unverified，G5 C 类真实 Registry 仍 `BLOCKED_BY_ENVIRONMENT`（`FINAL-G3G4-REVIEW.md:129, 136`），均未被写成 PASS；原报告 `:292–293` 的这些处置未被本次重签推翻。本报告仅限 G1_POSTREVIEW 重签，不构成 G3/G4 接受、发布授权或任何 push/tag/release/deploy 许可（同 `FINAL-G3G4-REVIEW.md:14, 139`）。

---

## 3. 最终结论（单点）

**G1_POSTREVIEW = `ACCEPTED`（重签生效；依据为后发独立证据的覆盖关系，非原报告改写）。**

- 覆盖的三项：DRIFT-01、BIND-01、G3-SCOPE-01 均已关闭，锚定最终代码 SHA `c4955334cac0bfce49cd7df3326007815028a7d1`。
- 本结论不构成发布授权；G5 C 类与 ENV-01 维持原非 PASS 状态。
