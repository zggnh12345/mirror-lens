# G1 事后独立审查报告 — 线 A（REVIEW-G1-A）

- 任务 ID：G1POST-A；范围：G1 设计与 DEC、R0.28 §25 门禁、G0 disposition、执行顺序偏差。
- 审查对象工作树：`/opt/data/cache/scratch/g1-postreview/line-a`。
- 审查 HEAD（实测）：`d92f391fa98b5c85e8197cd69c74f6eb20a3c3ba`；`git status --porcelain` 为空；`git rev-parse HEAD origin/feat/3.5.28-g2` 均为该 SHA。
- 派发快照：`/opt/data/cache/scratch/g1-postreview/SNAPSHOT-A.md`（HEAD、状态、身份值见其 :6-7、:11-28）。
- 方法：只读取当前树与 Git 对象；所有 file:line 由本报告重新打开原文件核对，不采信实施者自报或任何其它审查线报告。报告本身之外未写项目文件、未提交、未推送、未改决策状态。

## 0. 实测身份与锚点（代码事实）

| 项 | 实测 | 与快照/文档一致 |
|---|---|---|
| R0.28 任务书 | blob `77edb4456e4413720622a7c08ee1bc17655b0546`；sha256 `767d6c504b6a003172e851be70cfec3e6525a6df52610d276cfe2eb991cb0517` | 一致（SNAPSHOT-A:12；身份清单 :13-16） |
| R0.28 身份清单 | blob `8ec4c537a83c8e2590ebe73b5cf8780d2b39ce1e`；sha256 `49afaa278eaaa9f88c30939748853dcb1429c44438b5fd97740e732d038aa4d1` | 一致（SNAPSHOT-A:13） |
| UI 正式文档 | blob `257091837625f3b87cc329ad9373056afcb3a400`；sha256 `ea0961905ba3aee8083752fa08b2bf4c5975d4cda93759f2f6b1f1943b9b4a77` | 一致（SNAPSHOT-A:14；UI-MERGE-RECORD:8-9） |
| g0-findings | blob `5beb937cf7473d073c14d5e3251113459114fb5f`；sha256 `c4c3dea9b9ad2237ef6cfa4185e6e6b021647c6d8ddb67b601cde19f5490e675` | 一致（SNAPSHOT-A:15；g0-cross-review:11） |
| g0-cross-review | blob `4f238c88465524568fd08f147828b9db71a8e40a`；sha256 `97839b283aae4691fce4a54686d324dba5366db8438b0cf27fc3816ad86a4f85` | 一致（SNAPSHOT-A:16） |
| DECISION-REGISTER | blob `76b0a178b6764d24897c775ee9359c8a177e06c2`；sha256 `a27098ee787587fe55a6baa45437fffc767010437ce987b51c2b0bdbef9f20fd` | 一致（SNAPSHOT-A:17；身份清单 :159-161） |
| G0-DISPOSITION | blob `f61a6e005ed6875f49813a4c5d3179b7b2510216`；sha256 `8ddf362fbcae8d8313c9166516933eed9ce3e838971e668eaf9ad62e62a8b371` | 一致（SNAPSHOT-A:18；身份清单 :163-165） |
| UI-MERGE-RECORD | blob `03834ef94cd11f1c68da6cffbdcbd930368cccb9`；sha256 `d2bb3e59edc835fc960ee33160ed3a6ac310ffd4c34359ea07675d48513dceee` | 一致（SNAPSHOT-A:19；身份清单 :166-168） |
| G2-AUTHORIZATION | blob `03b0d336061f04f88e27779835423967c3923e40`；sha256 `21a17fd8d3077cd4af0441d29b9fa727eb4af11326dfd469e8af7c7252a3a6da` | 一致（SNAPSHOT-A:20） |
| G2-LEDGER | blob `687a01d10883ed5dcff3d48d9f1917e37527177a`；sha256 `d21a3631c9b76c2e42112841faea884ca7166ceb78f176daece8ab11264baad4` | 一致（SNAPSHOT-A:21） |
| G2-ACCEPTANCE | blob `3f0b9d95f8c9baa9884aab63e832dbfd356ad094`；sha256 `237d93f8a93461c5dd9f9af9f5a5d69cdfbcb8326490dafaa405f0a99c8ec9a7` | 一致（SNAPSHOT-A:22） |
| G2-BASELINE-LOCK | blob `7c821c197501a94c2db71c6ebeb8128a5ecda23e`；sha256 `7e057914f96201c14ad220a2414ed3e1dda9ca403a617530c2362d1de5c39960` | 一致（SNAPSHOT-A:23） |

提交锚点实测：任务书首次提交 `4e4441ae975ab2d0efd7a96a6c757664f64d31c9`、身份清单 `7c13c3e158cac0760db201b5e26fff63a2a46482`、验收报告首次提交 `47384a31790e48f19dc668bdc9791c1bf64f2679`（`git log --diff-filter=A` 对该文件唯一结果）、报告修正 `8315dd5733f0e23b78f3376c19893ec700314a44`、当前审查基线 `d92f391fa98b5c85e8197cd69c74f6eb20a3c3ba`。均与 SNAPSHOT-A:24-28 及 G2-BASELINE-LOCK:11-18 一致。

身份链复算：任务书 §1.2 七个 `PREVIOUS_*`（任务书 :152-158）与身份清单 :6-12 逐字相等；`R25_*`/`R26_*`/`R27_*` 各六字段（任务书 :229-231）与清单 :27-49 逐字相等；`R27_*` 与 `PREVIOUS_*` 同值（任务书 :232）；`UI_REVISION_CONTENT_UNCHANGED=true` 两处一致（任务书 :45、清单 :139、:333）。§25.2 的身份可复算条件（任务书 :3114-3115）实测通过。

## 1. 已核对的代码事实（不作自报采信）

1. G0 底层计数 `7 P0 / 49 P1 / 25 P2`、27 份证据（目录实测 27 个文件）一致：g0-findings:44-54、:93-94，g0-cross-review:83-90，G0-DISPOSITION:4-7，任务书 :3098、:3129。全部保持 `OPEN_G2`，无 finding 被关闭：DECISION-REGISTER:43、G0-DISPOSITION:7/13-19/42、G2-ACCEPTANCE:8、G2-LEDGER:5。
2. 15 项 DEC 均为 `APPROVED`（DECISION-REGISTER:15-16、:24-38），与任务书 §14 :2635-2652 逐项一致；EP-006 的 BaseURL primary/extra 与完整 Origin、FIP-006 默认拒绝 Loopback 与所有者逐字裁决一致（OWNER-REVIEW-20261206.md:17-24；DECISION-REGISTER:26、:35；任务书 :2639、:2649）。未重新登记的 5 项固定状态见 DECISION-REGISTER:18 与任务书 :2634/:2637-2638/:2647/:2653，一致。
3. UI §16 现行正文使用新身份模型：Origin 未变保留 ID、Origin 变化旧 ID 退役并新建、双地址互换两条旧 ID 退役新建、不迁移 Realm/健康/探测（docs/3.5.28-ui-fixes.md:485-491）；零 Endpoint/零 enabled 不可路由（:668-681）。全文未出现“至少保留一个启用 Endpoint”；`UI_SPEC_BLOB_SHA` 与 `UI_EFFECTIVE_SPEC_BLOB_SHA` 同为合并后 blob（清单 :131-141；UI-MERGE-RECORD:14-16）。§25.2 的 UI 条件（任务书 :3117）实测通过。
4. 唯一代码基线 `a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`（任务书 :118、:138；清单 :182；G0-findings:4；DECISION-REGISTER:6）与本次审查指定的 G2 测试基线 `c6f1fc183290a392178ae062e80413b9627ed380`（G2-BASELINE-LOCK:11；G2-ACCEPTANCE:5）是不同对象、不同阶段，不构成矛盾。
5. `git diff a5be2d4..d92f391 -- '*.go'` 与 `git diff 7c13c3e..d92f391 -- '*.go'` 均为 47 files changed, 2147 insertions(+), 306 deletions(-)：G2 生产代码修改在审查树上客观存在。
6. G2 的测试结果（G2-ACCEPTANCE:31-33）、推送一致性（G2-BASELINE-LOCK:22、G2-ACCEPTANCE:7）与 `CLOSED` 状态（G2-LEDGER:5）均为实施者自报；本次未重跑测试，也未把这些自报当作 G1 PASS 的独立证据。

## 2. 审查发现（按级别）

### P0-1 — G1 门禁未通过即进入 G2，执行顺序偏差为客观事实

- 证据 A（禁止性与状态）：任务书 §16 :2724「禁止修改生产 Go 代码…禁止…进入 G2」、:2730「R0.28 通过独立复核之前，不得宣布 G1 PASS、不得冻结，也不得进入 G2；任何代码实施均须经过对应门禁和所有者明确授权」；§25.4 :3130 登记 `G1=IN_PROGRESS` / `FREEZE=NOT_FROZEN` / `PRODUCTION_CHANGES=NONE`；§0.5 :106「G1 状态：设计修订中；G1 PASS 仍需独立复核，且不授权 G2」。
- 证据 B（已发生）：G2-AUTHORIZATION.md:11、:15-20 登记 G2 授权与分支 `feat/3.5.28-g2`（起点 `7c13c3e…`）；git 提交序列 `15b6dd6`（授权登记）→ `054c61f`/`3282506`/`aa9a0fd`/`28a34b4`/`6416d27`/`ce21441`/`e8bfdf1`/`71b594a`/`367150a`/`dfbb4f3`/`c6f1fc1`（生产/测试修改）；本报告 §1.5 的 47 文件 diff 与 G2-ACCEPTANCE:3、:10-27 相互印证。
- 矛盾：任务书把「独立复核 + G1 PASS」设为进入 G2 的前置，而授权、实施、提交与推送均已在复核前发生。G2-BASELINE-LOCK:25-27 已按事实登记该偏差并交独立审查裁决，但并未消除偏差。所有者另行给出 G2 授权（G2-AUTHORIZATION:7-11）只满足「所有者明确授权」一半，未满足任务书 :2730 的「经过对应门禁」一半。
- 级别理由：这是门禁顺序本身的破口，且被管控文件明确要求交独立审查判定，不能以 P2 处置。

### P1-1 — G2-BASELINE-LOCK 自述的「当前只读审查基线」指向不含该文件的提交

- 证据：G2-BASELINE-LOCK.md:31 写「当前只读审查基线：`8315dd57`（仅验收文档修正，代码仍与 `47384a3` 一致）」。
- 实测反证：`git log --diff-filter=A -- docs/evidence/3.5.28/g2/G2-BASELINE-LOCK.md` 唯一结果为 `d92f391`；`git cat-file -e 8315dd57:docs/evidence/3.5.28/g2/G2-BASELINE-LOCK.md` 返回 rc=128（`exists on disk, but not in '8315dd57'`）；`git show --stat 8315dd5` 只改 G2-ACCEPTANCE.md；`git show --stat d92f391` 只新增 G2-BASELINE-LOCK.md；派发快照 SNAPSHOT-A:6 指定审查 HEAD 为 `d92f391`。
- 矛盾：该声明把审查基线钉在自身尚不存在的提交上；按 :31  binds 会审到一个不包含被审文件的树。属于审计绑定（provenance）缺陷，非文字瑕疵。

### P1-2 — G1 PASS 门禁存在两套未消解的现行口径（§8.4 与 §25.2）

- 证据 A：任务书 §8.4 :2142「`G1 PASS = G1-UI-COMMON PASS AND G1-UI-ENDPOINT PASS AND G1-FIP PASS`」、:2149「任一 P0/P1 未关闭，相关子门禁必须 BLOCKED」。
- 证据 B：任务书 §25.2 :3114-3120 的 G1 PASS 条件只要求身份可复算、三线复核无 P0/P1、UI blob 一致、DEC 值一致、81 项 finding 有映射、不写成代码已修复；§25.4 :3129 同时声明 7 P0/49 P1/25 P2「全部 `OPEN_G2`」。
- 矛盾：G0 的 P0/P1 一项未关（本报告 §1.1），按 §8.4 :2149 相关子门禁必须 BLOCKED，进而 §8.4 :2142 的 G1 PASS 不可能成立；按 §25.2/§25.4 则在仅完成映射时即可满足 PASS 条件。§0.5 :97 虽规定「与 R0.27 正文不一致时以本节和 §25 为准」，但 §8.4 :2149 未被标注废止或改写，任务书 :2728 也把「§0.5、§14、§15、§25 是否存在互相矛盾的现行口径」列为复核重点。需要明确裁决：要么在 §8.4 加现行限定/废止注记，要么把 finding 关闭列为 §25.2 的显式条件；在此之前不得据 §25.2 单方宣布 G1 PASS。

### P2-1 — P1/P2 的 finding→设计落点→G2 门禁映射未按 ID 逐项落地

- 证据：G0-DISPOSITION.md:25-31、:35 用区间（如 `EP-P1-01～10`、`G0-REALM-P1-01～11`、`R-03～R-07、R-13`、`P2-1～6`）与组级「设计落点/说明」代替逐行映射；P0 七项在 :13-19 已逐行给出。任务书 §25.2 :3119 要求「7 P0/49 P1/25 P2 全部有 finding ID → 设计落点 → G2 实施门禁映射」。
- 矛盾：计数可核对（10+11+16+6+6=49；5+6+4+4+6=25，G0-DISPOSITION:23、:35），但单个 P1/P2 ID 没有独立的落点与门禁单元，无法逐项审计；属于可追溯粒度不足，不推翻 P0 映射与总数。

### P2-2 — FakeIP Resolver/Dial 的 G2 范围口径不一致（待裁决）

- 证据：G2-AUTHORIZATION.md:11、:16 明示授权范围「含 FakeIP Resolver/Dial」；G2-BASELINE-LOCK.md:34 写「FakeIP Resolver/Dial 不在当前普通 Endpoint 批次内，保持默认关闭」；任务书 §16 :2722 写 R0.28「不实施 FakeIP Resolver/Canary/拨号授权」。
- 矛盾：同一对象的授权口径在「已授权 / 不在当前批次 / 本任务书不授权」之间摇摆；而 G2-LEDGER:25-26、:31 显示 Resolver 类 P1/P2 已有实施与具名测试。需裁决「Resolver 取证/分类修复」与「FakeIP Resolver/Dial 生产实现」的边界，未裁决前不得把前者自报为后者已交付。

### P2-3 — DEC 登记对所有者裁决句的引用不完整

- 证据：DECISION-REGISTER.md:8 仅引用末句「…继续全自动无人值守自行判断自行完成所有后续」作为批准依据；同一存档 OWNER-REVIEW-20261206.md:29-30 紧接写明「以上批准不代表 G0 P0/P1 已关闭，不代表 G1 PASS，也不授权 G2 生产代码修改」。
- 矛盾：DECISION-REGISTER.md:9 本身已正确复述「不构成 G1 PASS 或 G2 授权」，因此无实质口径反转；但 :8 的单句引用在配合「继续全自动…」时易被读成无限授权，属证据引用 hygiene 问题，应完整引用 :29-31。

## 3. §25.2 G1 PASS 条件逐条判定

| 条件 | 实测结论 | 证据 |
|---|---|---|
| 身份可复算且一致 | 通过 | 本报告 §0；任务书 :3114 |
| §1.2 七字段、R27 六字段、R25/R26 历史字段一致 | 通过 | 本报告 §0；任务书 :3115 |
| 三线独立只读复核均无 P0/P1；P2 已登记或处置 | **未通过**：本次仅派发线 A，且线 A 已发现 P0-1/P1-1/P1-2；另两线报告按约束未读取 | 任务书 :3116、:2728、:2730；SNAPSHOT-A:3-4 |
| UI §16 无旧身份模型、两 blob 一致 | 通过 | 本报告 §1.3；任务书 :3117 |
| 15 项 DEC 值与批准值一致、EP-006/FIP-006 无歧义 | 通过 | 本报告 §1.2；任务书 :3118 |
| 81 项 finding 有 finding ID→设计落点→G2 门禁映射 | 部分：P0 逐项、P1/P2 组级区间（见 P2-1） | 任务书 :3119；G0-DISPOSITION:13-19、:25-35 |
| 不把 DEC 批准/文档合并/映射写成代码已修复 | 通过 | DECISION-REGISTER:9、:42-45；G0-DISPOSITION:7、:40-42；UI-MERGE-RECORD:29、:32 |

## 4. 裁决与边界

- **G1 可宣布 PASS：否。** 直接理由：§25.2 :3116 的三线独立复核条件未满足（仅线 A 已执行且本报告有 P0/P1）；§16 :2730 与 §25.4 :3130 仍为 `G1=IN_PROGRESS` / `FREEZE=NOT_FROZEN`；P0-1 的执行顺序偏差尚未裁决。
- 状态复述（本报告不翻转任何状态）：`G1=IN_PROGRESS`；`FREEZE=NOT_FROZEN`；`DEC=15_APPROVED`；`G0=G0_COMPLETED_WITH_FINDINGS` 且 81 项 `OPEN_G2`；`G2_AUTHORIZATION=EXISTS_BUT_ORDER_DEVIATED`。
- 本报告为只读审查交付物，不是 G1 PASS 证明、不是冻结授权、不是 G2/G3 授权、不是发布授权；不把任何实施者自报的测试或推送结果当作独立证据。
- 写入范围：仅本文件 `REVIEW-G1-A.md`；未改项目文件、未改决策状态、未提交、未推送、未读取其它审查线报告。
