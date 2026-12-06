# G1 事后独立审查线 B — UI §16 正式合并与身份链

- Task ID / 审查线：G1POST-B / REVIEW-G1-B
- Worktree：`/opt/data/cache/scratch/g1-postreview/line-b`
- 派发前快照：`/opt/data/cache/scratch/g1-postreview/SNAPSHOT-B.md`
- 审查 HEAD（实测）：`d92f391fa98b5c85e8197cd69c74f6eb20a3c3ba`，与要求及 SNAPSHOT-B.md:6 一致
- 工作树（实测）：`git status --porcelain` 为空，与 SNAPSHOT-B.md:7 一致
- HEAD 提交：`d92f391 docs(3.5.28): lock G2 baseline and record execution-order deviation`
- 结论：**CHANGES_REQUIRED**；P0=0、P1=1、P2=2
- 方法：`git rev-parse` / `git hash-object` / `sha256sum` / `git cat-file` / `git show --stat` / `git log` / `diff -u` / `grep -n`；只读项目文件，未提交、未推送、未改项目文件

---

## 1. 身份锚点实测（代码事实）

对 SNAPSHOT-B.md:12–23 列出的 12 个文件逐一实测 `git hash-object <file>` 与 `sha256sum <file>`，全部与期望值逐项相等：

| 对象 | 实测 blob | 实测 SHA-256 | 证据 |
|---|---|---|---|
| R0.28 任务书 | `77edb4456e4413720622a7c08ee1bc17655b0546` | `767d6c504b6a003172e851be70cfec3e6525a6df52610d276cfe2eb991cb0517` | SNAPSHOT-B.md:12 |
| R0.28 身份清单 | `8ec4c537a83c8e2590ebe73b5cf8780d2b39ce1e` | `49afaa278eaaa9f88c30939748853dcb1429c44438b5fd97740e732d038aa4d1` | SNAPSHOT-B.md:13 |
| UI 正式文档 | `257091837625f3b87cc329ad9373056afcb3a400` | `ea0961905ba3aee8083752fa08b2bf4c5975d4cda93759f2f6b1f1943b9b4a77` | SNAPSHOT-B.md:14 |
| g0-findings | `5beb937cf7473d073c14d5e3251113459114fb5f` | `c4c3dea9b9ad2237ef6cfa4185e6e6b021647c6d8ddb67b601cde19f5490e675` | SNAPSHOT-B.md:15 |
| g0-cross-review | `4f238c88465524568fd08f147828b9db71a8e40a` | `97839b283aae4691fce4a54686d324dba5366db8438b0cf27fc3816ad86a4f85` | SNAPSHOT-B.md:16 |
| DECISION-REGISTER | `76b0a178b6764d24897c775ee9359c8a177e06c2` | `a27098ee787587fe55a6baa45437fffc767010437ce987b51c2b0bdbef9f20fd` | SNAPSHOT-B.md:17 |
| G0-DISPOSITION | `f61a6e005ed6875f49813a4c5d3179b7b2510216` | `8ddf362fbcae8d8313c9166516933eed9ce3e838971e668eaf9ad62e62a8b371` | SNAPSHOT-B.md:18 |
| UI-MERGE-RECORD | `03834ef94cd11f1c68da6cffbdcbd930368cccb9` | `d2bb3e59edc835fc960ee33160ed3a6ac310ffd4c34359ea07675d48513dceee` | SNAPSHOT-B.md:19 |
| G2-AUTHORIZATION | `03b0d336061f04f88e27779835423967c3923e40` | `21a17fd8d3077cd4af0441d29b9fa727eb4af11326dfd469e8af7c7252a3a6da` | SNAPSHOT-B.md:20 |
| G2-LEDGER | `687a01d10883ed5dcff3d48d9f1917e37527177a` | `d21a3631c9b76c2e42112841faea884ca7166ceb78f176daece8ab11264baad4` | SNAPSHOT-B.md:21 |
| G2-ACCEPTANCE | `3f0b9d95f8c9baa9884aab63e832dbfd356ad094` | `237d93f8a93461c5dd9f9af9f5a5d69cdfbcb8326490dafaa405f0a99c8ec9a7` | SNAPSHOT-B.md:22 |
| G2-BASELINE-LOCK | `7c821c197501a94c2db71c6ebeb8128a5ecda23e` | `7e057914f96201c14ad220a2414ed3e1dda9ca403a617530c2362d1de5c39960` | SNAPSHOT-B.md:23 |

无文件缺失、无哈希漂移。

---

## 2. 两阶段提交边界（代码事实 + 1 项 P1）

### 2.1 通过项

- 阶段一 `4e4441ae975ab2d0efd7a96a6c757664f64d31c9`：父 `5f8d672b20a6b6b2c2af98f7fd0bde2ffdce46f0`；`git show --stat` 仅新增 `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md`（1 file changed, 3130 insertions），不含身份清单；提交说明 `docs(3.5.28): add R0.28 taskbook (identity chain errata)`。与 SNAPSHOT-B.md:25、任务书 §1.2:250 一致。
- 阶段二 `7c13c3e158cac0760db201b5e26fff63a2a46482`：父恰为 `4e4441a...`；`git show --stat` 仅新增 `docs/drafts/3.5.28-r28/3.5.28-R0.28-身份清单.txt`（1 file changed, 340 insertions），未改任务书。与 SNAPSHOT-B.md:26、任务书 §1.2:251 一致。
- 两提交 blob 与 HEAD 当前值相同：`git rev-parse 4e4441a:<taskbook>` = `77edb445...`，`git rev-parse 7c13c3e:<manifest>` = `8ec4c537...`。
- 清单回指阶段一：身份清单:13–17 记录 `ACTIVE_TASKBOOK_BLOB_SHA=77edb445...`、`TASKBOOK_FILE_SHA256=767d6c50...`、`TASKBOOK_COMMIT_SHA=4e4441ae...`、`ACTIVE_TASKBOOK_COMMIT_SHA=4e4441ae...`，与实测一致。
- 历史身份块：清单:6–12（PREVIOUS_*）、:19–49（R24–R27）与任务书 §1.2:155–158、:229–231 双登记同值；例如 `R27_IDENTITY_MANIFEST_BLOB_SHA=dc6a4868...`（清单:46）等于任务书:156 的 `PREVIOUS_TASKBOOK_IDENTITY_MANIFEST_BLOB_SHA`。
- 清单状态块：:303–324（`R28_TASKBOOK_NEW_FILE_COUNT=1`、`R28_IDENTITY_MANIFEST_NEW_FILE_COUNT=1`、`R28_UI_MERGE_NEW_FILE_COUNT=0`、`R28_G1=IN_PROGRESS`、`R28_FREEZE=NOT_FROZEN`、`R28_PRODUCTION_CODE_CHANGES=NONE`）与两阶段实测文件数一致。

### 2.2 [P1 / 代码事实] 阶段二提交说明未登记清单自身最终 SHA-256，违反任务书自定流程

- 任务书 §1.2:248–251 明确“阶段一与阶段二的实际流程**必须**按以下文字记录”，其中 :251 规定“清单自身最终 SHA-256 只写入阶段二提交说明，不在清单内自引用”。
- 实测 `git cat-file commit 7c13c3e...` 的完整消息体仅有主题 `docs(3.5.28): add R0.28 identity manifest`，无正文；`git log --all --format='%B' | grep 49afaa278ea` 无任何命中，即清单最终 SHA-256 `49afaa278eaaa9f88c30939748853dcb1429c44438b5fd97740e732d038aa4d1`（SNAPSHOT-B.md:13）未进入任何提交说明。
- 前轮可复算对照：阶段二 `5f8d672b20a6b6b2c2af98f7fd0bde2ffdce46f0`（R0.27）的消息正文为 `R0.27 identity manifest SHA-256=53fe346d2b36b8d16cbefc8ec351c63e006261301bb53379466b8ed48c29d5d5`；R0.27 清单:49 也登记 `R27_IDENTITY_MANIFEST_FINAL_SHA256_RECORDED_IN_COMMIT=true`。R0.28 清单无对应 R28 标记字段（`grep -nE '^R28_.*RECORDED_IN_COMMIT'` 无结果）。
- 该缺陷与此前被升级为 P1 的同类问题同构：任务书 §20:2895 `R22-03`（“R0.21 身份清单最终 SHA-256 未记入阶段二提交说明……主控升 P1”）。
- 影响：blob/SHA/Commit 锚点本身仍可复算，但两阶段流程的自认证证据缺失，任务书 §1.2:251 的硬性要求未满足；需在不改写历史提交的前提下由后续记录补记并登记 R28 标记（设计处置建议，非本审查执行项）。

---

## 3. UI blob 与合并前后身份（代码事实）

- UI 正式文档 `docs/3.5.28-ui-fixes.md` 当前 blob=`257091837625f3b87cc329ad9373056afcb3a400`、SHA-256=`ea0961905ba3aee8083752fa08b2bf4c5975d4cda93759f2f6b1f1943b9b4a77`（实测），与 SNAPSHOT-B.md:14、任务书 §0.5:103–104 / §1.2:135–136、清单:131/:137、UI-MERGE-RECORD.md:8–9 一致。
- 合并提交 `272939f2a6f25a02be14ead3f07f4df23ac90e04`（父 `d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`，`docs(3.5.28): merge UI spec §16 and archive G0/G1 evidence`）。实测 `git rev-parse 272939f^:docs/3.5.28-ui-fixes.md` = `5ec0224821bc52bf47310414229adf8850e813e7`，`git cat-file blob 5ec0224... | sha256sum` = `6bf1ad710d50a3aa8e9c9f6fe592ee5fb0c16f02ec2781d61460d1196e1b3056`，与 UI-MERGE-RECORD.md:6–7 一致。
- 修订来源 `docs/drafts/3.5.28-r14/3.5.28-UI-Spec-§16-修订稿-R0.14.md` 实测 blob=`e591090f2ded6bdb2c9e51752bfec74a8e1748c0`、SHA-256=`fd5e6accbe39aa3b30a5e5fb1daaf2177d730d3f5cbcd956ea6664a303094878`，与 UI-MERGE-RECORD.md:12–13、清单:133–134 一致。
- 合并后字节/行数实测 `wc -c=66274`、`wc -l=970`，与 UI-MERGE-RECORD.md:10 一致。
- UI-MERGE-RECORD 自身 blob=`03834ef94cd11f1c68da6cffbdcbd930368cccb9`、SHA-256=`d2bb3e59edc835fc960ee33160ed3a6ac310ffd4c34359ea07675d48513dceee`，与清单:167–168、SNAPSHOT-B.md:19 一致。
- 时间链：合并 `272939f`（2026-12-06T20:18:22+08:00）→ R0.27 任务书 `3629c2d` → R0.27 清单 `5f8d672` → R0.28 任务书 `4e4441a` → R0.28 清单 `7c13c3e`；`git rev-parse 3629c2d:<ui>` 与 `git rev-parse 5f8d672:<ui>` 均为 `2570918...`，故任务书 §1.2:135 “§16 已于 R0.27 合并，R0.28 沿用”及清单:332 的事实陈述成立。

---

## 4. UI §16 正文旧模型残留检查（代码事实）

- §16 范围 `docs/3.5.28-ui-fixes.md:483–767`（§17 起于 :768）。
- 现行身份模型见 :487–492：Origin 未变保留 ID、Origin 变化旧 ID 退役新 ID 新建、不允许原地更新 `source_endpoints.origin`、双地址互换两条旧 ID 退役后新建两条、运行态不迁移；:594–596 `id>0` 仅用于保留 Origin 未变的旧 Endpoint；:598 允许 0 个 enabled；:666–677 零 Endpoint/零 enabled 不可路由；:723 “Realm 始终按 Endpoint ID 归属”。
- 全文件 `grep -nE '至少保留一个启用|保留原 ID|保留两条旧 ID|原地更新|按 id 原地|两行同时改|地址变化保留'` 仅命中 :489（禁止性条款）、:717（原地址保存不变 ID）、:784/:820/:906/:956（均显式限定“Origin 未变时”或陈述新模型）。**未发现**“至少保留一个启用 Endpoint”“地址变化保留原 ID”“双地址互换保留两条旧 ID”作为现行条款残留。
- `diff -u` 合并前后（blob `5ec0224...` → `2570918...`）显示被删除的旧断言包括：前 :495 “不能把 Node 保存成 0 个启用 Endpoint；至少保留一个”、前 :513 “地址或协议变化：原地更新该 id”、前 :518 “双→双但两行地址都改：两个 id 都保留，各自原地更新；Realm 继续按 id 归属”，以及原 §16 “验收”中的 “单改双、双改双、两行同时改地址都按 id 更新”。同步清理见 :784（§17 已确认）、:820（§18 P0 发现）、:906（影响文件）、:943（验证计划）、:956（风险与回退）。因此 UI-MERGE-RECORD.md:21–24、:30–31 的合并内容/边界陈述有 diff 支撑。

---

## 5. UI-MERGE-RECORD 自洽性

### 5.1 自洽（代码事实）

- 记录内部各哈希与实测 Git 对象逐一相符（见第 1、3 节）；:14–15 `UI_SPEC_BLOB_SHA`/`UI_EFFECTIVE_SPEC_BLOB_SHA` 均等于合并后 blob `2570918...`，与任务书 §1.2:245、清单:131/:137 一致；:16 `MERGED` 与清单:141、任务书 §0.5:101–102 一致；:17 “未采用书面豁免”与任务书 §0.5:102、清单:332 一致。
- :21–24 的五项合并内容与 diff 实测一致；:29–32 的边界声明（不实施 UI 页面、不运行 UI 验收、不构成 G1-UI 实施通过）与任务书:106/:2726/:2730 的“G1 PASS 仍需独立复核、不授权 G2”口径一致，无越权表述。

### 5.2 [P2 / 设计建议] 豁免行号字段表述跨记录不一致

- UI-MERGE-RECORD.md:17 写 `UI_WAIVER_REQUIRED_LINES`：不适用（未采用书面豁免）；清单:142 写 `UI_WAIVER_REQUIRED_LINES=513,518-519`，并在 :332 说明“仅作历史字段保留”。
- 任务书 §1.2:243 定义该字段为“若走书面豁免必须覆盖的 UI 专项文档行号列表”，“不是豁免已获批准的证明”；因此 MERGED 状态下清单保留该值不违反字段定义，记录:17 的“不适用”也不构成豁免状态矛盾。但两者对同一字段的呈现不同，机器比对会判为不一致。
- 建议（设计建议，非代码事实缺陷）：记录:17 改为“`UI_WAIVER_REQUIRED_LINES=513,518-519`（仅历史字段，未走豁免路径）”，与清单:142/:332 逐字对齐。

### 5.3 [P2 / 设计建议] “Realm 按 Endpoint ID 保留”措辞易被误读为全部删除

- UI-MERGE-RECORD.md:22 把“Realm 按 Endpoint ID 保留”列为已删除旧断言；但合并后 §16:517 仍有“已有 Realm 行继续绑定原 Endpoint ID”、:723 仍有“Realm 始终按 Endpoint ID 归属”，:784/:906/:956 也保留“Origin 未变时…保留 Realm”。
- 实际删除的是“地址变化时按原 id 保留 Realm”（前 :518、前 :495）这一旧语义，而非 Endpoint ID 归属原则；记录:21 已正确描述新模型，:22 属概括性措辞。
- 建议（设计建议）：将 :22 的旧断言限定为“地址变化/双改双场景按 id 原地更新并保留 Realm”，避免与 :517/:723 的现行条款字面冲突。

---

## 6. 审查边界声明

- 本报告为只读事后独立审查；未读其它审查线报告；未改项目文件；未提交、未推送；唯一写入文件为 `REVIEW-G1-B.md`。
- 未宣称 G1 PASS、G2 授权或代码已修复；UI-MERGE-RECORD.md:29–32 与任务书:106/:2726/:2730 的门禁边界保持有效。
- P1 的处置建议（补记阶段二 SHA-256）属于后续修订动作，不在本次只读审查中执行。
