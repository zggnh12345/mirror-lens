# 3.5.28 R0.29 本轮补齐证据 · 独立终审报告（FINAL-GAPCLOSE-REVIEW）

- 复核者标识：`FINAL-GAPCLOSE-REVIEWER / 独立终审 Reviewer`（未参与 3.5.28 R0.29 本轮任何代码修复、测试编写、证据整理、文档修订或补齐实施；全过程只读）
- 复核时间：`2026-12-10T06:08:11+08:00`（`2026-12-09T22:08:11Z`）
- 被测工作树：`/opt/data/cache/scratch/ml3528-delivery-candidate-r2`
- 分支：`local/3.5.28-delivery-candidate-r2`；入场/终检 HEAD：`e2e86f9e5f29edfb850bc0eac4ed3f08fbe1df68`
- 最终代码 SHA（本裁定绑定锚点）：`c4955334cac0bfce49cd7df3326007815028a7d1`
- 冻结任务书：`docs/drafts/3.5.28-r29/3.5.28-版本总任务书-R0.29.md`，`TASKBOOK_FILE_SHA256=e380adcab9634a6fcfcb7352090699e6026ec03135a0ecdfad4904925fed5e8f`（字节未改）
- 状态源：`docs/drafts/3.5.28-r29/3.5.28-R0.29-身份清单.txt` 第 1 行与第 356–363 行
- 边界遵守：只读复核；未修改任何产品代码；未修改任何已有文件；未 commit/push/tag/release/deploy；唯一写入为本报告一个新文件。未采信实施方自报结论，所有判定以文件原文、`sha256sum`、`git` 命令实测输出为准。

---

## 0. 复核方法

统一复核命令（均在上述工作树执行，退出码逐项记录）：

```
git rev-parse HEAD
git status --porcelain
git branch --show-current
git log --oneline c4955334cac0bfce49cd7df3326007815028a7d1..HEAD
git diff --name-only c4955334cac0bfce49cd7df3326007815028a7d1 HEAD
git diff --name-only c4955334cac0bfce49cd7df3326007815028a7d1 HEAD -- . ':(exclude)docs'
git diff --check
git diff --check c4955334cac0bfce49cd7df3326007815028a7d1 HEAD
git diff --check c4955334cac0bfce49cd7df3326007815028a7d1 <历史HEAD>
sha256sum <证据文件>
git hash-object <路径>
git log --diff-filter=A --format=%H -- <路径> | tail -1
git log -1 --format=%H -- <路径>
grep -nE ' +$' docs/evidence/3.5.28/final/release-binary-smoke.log
```

---

## 1. 全局一致性核验

| 核验项 | 实测结果 | 判定 |
|---|---|---|
| 分支 | `local/3.5.28-delivery-candidate-r2` | PASS |
| 工作树 | `git status --porcelain` 空（0 项） | PASS |
| `c4955334..HEAD` 变更范围 | 36 个文件，**全部位于 `docs/`**（含新增 `FINAL-GAPCLOSE-REVIEW.md` 前为 35 个）；`git diff --name-only c4955334..HEAD -- . ':(exclude)docs'` 输出 0 行 | PASS |
| 最终代码 SHA 绑定 | `c4955334` 为 HEAD 祖先；其后仅 docs 提交 | PASS |
| 任务书字节 | 实测 SHA-256 `e380adcab9634a6fcfcb7352090699e6026ec03135a0ecdfad4904925fed5e8f`，与登记一致、未被改写 | PASS |

任务描述所列全部登记 SHA-256 与本次实测逐条一致（完整表见 §2 各项）。

---

## 2. 逐项核验

### 2.1 G4 终审门 `git diff --check`

- 证据：`docs/evidence/3.5.28/g3/logs/g4-final-diff-check.log`
- 证据 SHA-256（实测）：`7ac6e96f8abd8389160a38778b248a13aa3153edf7ffdd9326bf4e7196d4fee4`（与登记一致）
- 复核命令：`git diff --check`；`git diff --check c4955334cac0bfce49cd7df3326007815028a7d1 HEAD`；`git diff --check c4955334cac0bfce49cd7df3326007815028a7d1 484a0452b7fa8917e1b008e6f7a1e1fe41d4822a`；`git diff --check c4955334cac0bfce49cd7df3326007815028a7d1 8ed1440`；`grep -nE ' +$' docs/evidence/3.5.28/final/release-binary-smoke.log`
- 实测：
  - 工作树 `git diff --check` → rc=0，无输出（**任务书 §10.4 字面基础门禁 PASS**）。
  - `c4955334..HEAD` 范围检查在 `484a045`、`8ed1440` 两个历史 HEAD 上 → rc=0，证明该日志当时记录真实、未被伪造。
  - `c4955334..HEAD` 范围检查在**最终 HEAD `e2e86f9`** 上 → **rc=2**，输出：`docs/evidence/3.5.28/final/gapclose-scripts/g5c-attempt.txt:20: new blank line at EOF.`
  - 该空白由最终 G8 归档提交 `e2e86f9` 自身引入；`release-binary-smoke.log` 无任何行尾空格（`grep` rc=1），此前修复有效。
- 判定：**§10.4 字面门禁 = PASS；扩展范围检查 `c4955334..HEAD` 在最终 HEAD = FAIL（docs-only EOF 空行，非阻断）。** 日志结论「工作树与 c4955334..HEAD 两条命令均 exit_code=0」在最终 HEAD 上不再完全成立，属归档后新增的文档卫生瑕疵，不触及产品代码、发布二进制或构建/测试/race 门禁。

### 2.2 G6 性能与可用性

- 证据：`docs/evidence/3.5.28/g6/G6-3528-PERFORMANCE.md`
- 证据 SHA-256（实测）：`35902a39583b45405918eb4077bb9ec099baa55b3b8c2626960de4946696829a`（与登记一致）
- 原始日志：`docs/evidence/3.5.28/final/gapclose-scripts/g6-raw.txt`、`g6-ui-raw.txt`；harness `g6_3528_gapclose_test.go.txt` SHA-256 `df5813c8ab75f188717df95e693207c48167eeccee7a861fd586df4a44faf743`（与 G8 记录一致）
- 复核命令：`sha256sum <上述文件>`；`head -4 g6-raw.txt`；`head -4 g6-ui-raw.txt`
- 实测：9 场景（3 scenario × 1/2/16）矩阵、8 workers×25 rounds 共 200 次 `BEGIN IMMEDIATE` 写 0 错误/失败率 0、逐 Node 校验 gen 增量与最终 SNI 无丢失更新/部分提交、120 首屏请求全 200、真实浏览器 `loadEnd_ms=23.5`；原始日志与报告数值一致。FakeIP 部分为 `BASELINE_PLAN_ONLY`，未产出生产性能数据。
- 判定：**PASS**（Endpoint/UI 实测；FakeIP 为基线计划，非生产 PASS，不得升级表述）。

### 2.3 G7 身份映射

- 证据：`docs/evidence/3.5.28/final/G7-IDENTITY-MAPPING.md`
- 证据 SHA-256（实测）：`905b7517d1ba9540c301b6437f1673790264922ba8f3e3d3282510f6928a8877`（与登记一致）
- 复核命令（对表内 11 个文件逐一执行，共 44 条）：`git hash-object <路径>`、`sha256sum <路径>`、`git log --diff-filter=A --format=%H -- <路径> | tail -1`、`git log -1 --format=%H -- <路径>`
- 实测：**11/11 行全部一致** —— 每个文件的 Git Blob SHA、文件 SHA-256、首次引入 Commit、当前活动 Commit 均与表内登记逐字相符；全局身份 12 字段（含 `CODE_BASELINE_SHA=c4955334`、`ACTIVE_TASKBOOK_BLOB_SHA=1272ab8e…`、`TASKBOOK_FILE_SHA256=e380adca…`、UI §16 有效 Blob `25709183…`、R0.14 修订稿 Blob `e591090f…`）自洽，四者互不替代。
- 判定：**PASS**（计算与实测一致；原报告待回填的独立复核者/时间/结论由本报告在 §4 签收）。

### 2.4 G1 显式重签

- 证据：`docs/evidence/3.5.28/independent-reviews/G1-POSTREVIEW-RESIGN.md`
- 证据 SHA-256（实测）：`fdd6931d2b7ba3d95ddff0a3fb168a05e6df21ca6f81f6efdd25b4aa285d99df`（与登记一致）
- 原报告：`docs/evidence/3.5.28/independent-reviews/REVIEW-G1-POSTREVIEW-FINAL.md` SHA-256 `a26b574bbbceb7a4a6245fc9a9495d01d0c80adb8ecc857b285ea185fbbdcb2c`，第 15 行仍为 `CHANGES_REQUIRED`（未被改写）
- 复核命令：`sha256sum <两文件>`；`sed -n '15p' REVIEW-G1-POSTREVIEW-FINAL.md`；`git status --porcelain`
- 实测：重签为后发独立证据覆盖（DRIFT-01/BIND-01/G3-SCOPE-01 关闭），非原报告字节回写；`G1_POSTREVIEW=ACCEPTED`，锚定 `c4955334`。`ENV-01`、`G5 C` 仍为非 PASS，未被写成 PASS；重签不构成发布授权。
- 判定：**PASS**。

### 2.5 3.5.29 前向兼容 9 项与 DEC-FIP-015

- 证据：`docs/evidence/3.5.28/compatibility/3.5.29-FORWARD-COMPATIBILITY.md`
- 证据 SHA-256（实测）：`7d54189646ecd36459c4946498af5f292df5ccd74724c604cc03c21fd2dbc6bc`（与登记一致）
- 复核命令：`sha256sum <文件>`；逐节阅读 §1–§5
- 实测：9 项结论 = **8 COMPATIBLE + 1 RISK（RISK-1，第 9 项 target-first 重排后 HEAD 取消仍记录源失败）**；RISK-1 经所有者裁决 `DEC-FIP-015` 登记为 3.5.28/3.5.29 跨版本已知差异、不改本版产品代码，最终代码 SHA 保持 `c4955334`。报告如实记录取消会污染源失败样本的影响，未写成 PASS。
- 判定：核查项 **PASS**（报告与裁决一致、诚实登记）；**RISK-1/DEC-FIP-015 维持 RISK/已知差异，非 PASS**。

### 2.6 G5 C 范围与尝试

- 证据：`docs/evidence/3.5.28/real-environment/G5-C-SCOPE-AND-ATTEMPTS.md`
- 证据 SHA-256（实测）：`8de391670d95220e211eaec91b9997e7704d8665d42ac32541fceb1233bda82e`（与登记一致）
- 复核命令：`sha256sum <文件>`；逐节阅读 §0–§conclusion
- 实测：`G5_SECTION_10_5=PASS`（A/B/UI 全项覆盖，FakeIP 只交付隔离计划）；`G5_C_PUBLIC_REGISTRY=BLOCKED_BY_ENVIRONMENT`（白名单 Host 全落 fake-IP `198.18.0.0/15` 被守卫拒绝、非白名单镜像站无法建立认证策略），明确非 §10.5 门禁、未用 mock 冒充真机 PASS。
- 判定：范围界定与尝试记录 **PASS**；**G5 C 类公网 Registry 维持 BLOCKED_BY_ENVIRONMENT，非 PASS**。

### 2.7 最终验收报告与 Release Notes

- 证据：`docs/3.5.28-acceptance.md`（SHA-256 `4eea6723bdd7eb2092d2d01c89a81a9c530c243f0a396526103ed332d558a0f3`）、`docs/release-notes-3.5.28.md`（SHA-256 `d1f705d0505873b5d4257bad8344486f41a23677907f66287cb72240d8caaa7e`）
- 复核命令：`sha256sum <两文件>`；`sed -n '1p;355,363p' 身份清单.txt`；`grep -n` 关键结论
- 实测（81 项台账程序复算）：`81-FINAL-LEDGER.csv` 共 81 数据行，`proposed_disposition` 列 `ACCEPTED` 63 + `CLOSED` 15 = **78 CLOSED**，`DEFERRED_BY_OWNER_SCOPE` 3（R-10、P2-4、P2-6），与两报告口径一致；最终代码 SHA、任务书 SHA、发布二进制 SHA `14894910805e76661108496a65f0eb338806715df1c280006a2a88f5eadafac7`（实测一致）、冒烟 22/22、复现一致等绑定准确。两报告均明写「FakeIP 生产实现未包含」「G5 C BLOCKED_BY_ENVIRONMENT」「不构成发布授权」。
- 判定：**PASS**（表述与实测一致，未把隔离/BLOCKED/DEFERRED 写成 PASS）。

### 2.8 G8 清理

- 证据：`docs/evidence/3.5.28/final/G8-CLEANUP-RECORD.md`
- 证据 SHA-256（实测）：`a136864cab8c482d2463f15df9b62d46aad309b696002bbf5d12e7a180554b92`（与登记一致）
- 复核命令：`sha256sum docs/evidence/3.5.28/final/gapclose-scripts/*`
- 实测：记录内 16 个归档脚本/原始日志的 SHA-256 **16/16 全部与实测一致**；清理前后工作树/分支/端口/进程状态已记录；归档件未被删除。
- 判定：**PASS**（清理与归档事实成立；归档过程中引入的 1 处 EOF 空行已在 §2.1 如实登记为 residual，不影响归档件完整性）。

### 2.9 历史独立终审件完整性

- `docs/evidence/3.5.28/independent-reviews/FINAL-G3G4-REVIEW.md` SHA-256 `d787aeea88c24b2b008ec6d49d3e5e89faf06ded90f6ec06b44b685f472ce4c9`，结论 `ACCEPTED/G4_PASS`，绑定 `c4955334`；其第 83 行取证构建 `f552a852f4bb33bde4276c2ea2233c57166f5bc59dc3468b0eb471dfe94933fc` 为历史事实，**原样保留未改写**。判定：**PASS（未被改写）**。

---

## 3. 残留非 PASS 项准确列举（不得写成 PASS）

1. **G5 C 类公网 Registry 端到端**：`BLOCKED_BY_ENVIRONMENT`（非 §10.5 门禁）。
2. **P2-4 / P2-6**：`DEFERRED_BY_OWNER_SCOPE`（FakeIP 相关，非 CLOSED）。
3. **FakeIP 生产实现（Resolver / Canary / Dial）**：未包含在本版；G6 FakeIP 仅为 `BASELINE_PLAN_ONLY`。
4. **RISK-1 / DEC-FIP-015**：HEAD 取消仍记录源失败的跨版本已知差异，维持 RISK，不改本版代码。
5. **ENV-01**：`TMPDIR=/opt/data` 下权限差异，维持 unverified，未写成 PASS。
6. **IPv4-mapped IPv6 归一差异**（`FINAL-G3G4-REVIEW.md` §2.1 唯一 MISMATCH）：非阻断残余边界。
7. **移动端可视框 <44px / 真机触摸、非 Chromium、读屏器未实测**（同上 §7）：非阻断残余。
8. **§2.1 扩展范围 `git diff --check c4955334..HEAD` 在最终 HEAD 为 rc=2**：`g5c-attempt.txt:20` EOF 空行，docs-only、非 §10.4 字面门禁、非阻断；建议后续以单行修正归档件使扩展检查复绿（本轮权限不含修改已有文件，故仅登记不修）。

以上 8 项均保持其原非 PASS 语义；未把任何 BLOCKED / DEFERRED / RISK / 边界残余写成 PASS。

---

## 4. 复核者签收与总体结论

- G7 身份映射原 `review_fields` 待回填项，由本报告签收：**独立复核者 = `FINAL-GAPCLOSE-REVIEWER / 独立终审 Reviewer（未参与实施）`；复核时间 = `2026-12-10T06:08:11+08:00`；复核结论 = `PASS（身份映射实测 11/11 一致）`**。
- 对最终代码 SHA 的绑定：本裁定仅对 `c4955334cac0bfce49cd7df3326007815028a7d1` 生效；其后 `c4955334..HEAD` 仅有 docs 变更、工作树干净、非 docs 差异 0。
- 总体结论：**可交付**。理由：产品代码自 `c4955334` 起未变；§10.4 字面基础门禁（工作树 `git diff --check`）通过；G1 重签、G3/G4 独立终审、G5 §10.5、G6、G7、G8、发布二进制 22/22 冒烟与复现、前向兼容裁决均核验为真且证据 SHA 一致；第 3 节所列残留均为既有非阻断项或 docs-only 卫生瑕疵，不改变交付可行性。
- 边界重申：本报告不构成 push / tag / release / deploy 或生产资源操作授权；该等动作仍需所有者另行批准。

FINAL_GAPCLOSE_VERDICT=PASS
