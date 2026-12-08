# R29 提交后三线 B：身份链与两阶段提交独立审核

## 身份与结论

- Reviewer：B，独立会话；仅审核本工作树的文档身份链与提交纪律。
- 工作树：`/opt/data/cache/scratch/r29-final-review/line-b`。
- 审核 HEAD（detached）：`d324130e366c72c61665dddefdc02ac61ad1e506`。
- 派发前快照：`/opt/data/cache/scratch/r29-final-review/SNAPSHOT-b.json`，其 HEAD、任务书首提交、Blob、文件 SHA-256 和清单 SHA-256 与本次实算一致；初始工作树干净。
- 本轮整改现场/代码锚点：`40a6e182cdbcc8cb21754d98a52ea70e14ec0f5f`。历史 G0 基线 `a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8` 不等于本轮代码锚点或未来最终代码。
- **Verdict：PASS（仅身份链、两阶段提交和历史/当前状态隔离这一审查范围）。**
- **本轮新发现：P0=0 / P1=0 / P2=0。**
- 本结论不代表技术 G1 PASS、产品 finding 关闭、G3/G4 验收或发布授权；不证明远端交付。本次未运行测试、未提交、未推送、未修改代码或原文档。

下文任务书指 `docs/drafts/3.5.28-r29/3.5.28-版本总任务书-R0.29.md`，清单指同目录 `3.5.28-R0.29-身份清单.txt`。

## 一、当前身份实算：PASS

使用 `git hash-object`、Python `hashlib.sha256` 对工作树完整字节计算，并以 `git show HEAD:<path>` 比较已提交内容；两份文件均与 HEAD 字节一致。

| 对象 | Git Blob | 文件 SHA-256 |
|---|---|---|
| R0.29 任务书 | `1272ab8e098c4ef637ddfafcebd9dec1e42a9b9a` | `e380adcab9634a6fcfcb7352090699e6026ec03135a0ecdfad4904925fed5e8f` |
| R0.29 身份清单 | `36f0c2d9d8e47a5bc791d42c7d6880a45c1b61e6` | `c23db9061f27e4359a93d81a942435ef35cbf3ddf8899d834520c6a047f24f37` |

任务书首提交、当前活动任务书提交均为 `926f190a37e5ec360cafcc5eb11d79cda4e54e25`，与清单第13–17行一致。清单行首键经程序解析无重名；当前键不从历史说明段的非行首旧键读取。任务书第3199–3201行未嵌入自身最终哈希或未来首提交，不存在回填自指。

## 二、PREVIOUS/R28 历史字段：PASS

逐项读取 R0.28 原提交中的对象，并与当前工作树保留文件字节比较；不是只相信清单记载。

| 字段/对象 | 实算与核验结果 |
|---|---|
| PREVIOUS_TASKBOOK_FILE | `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md` |
| PREVIOUS_TASKBOOK_BLOB_SHA | `77edb4456e4413720622a7c08ee1bc17655b0546` |
| PREVIOUS_TASKBOOK_FILE_SHA256 | `767d6c504b6a003172e851be70cfec3e6525a6df52610d276cfe2eb991cb0517` |
| PREVIOUS_TASKBOOK_COMMIT_SHA | `4e4441ae975ab2d0efd7a96a6c757664f64d31c9`，该提交路径解析到上述任务书 Blob |
| PREVIOUS_TASKBOOK_IDENTITY_MANIFEST_BLOB_SHA | `8ec4c537a83c8e2590ebe73b5cf8780d2b39ce1e` |
| PREVIOUS_TASKBOOK_IDENTITY_MANIFEST_FINAL_SHA256 | `49afaa278eaaa9f88c30939748853dcb1429c44438b5fd97740e732d038aa4d1` |
| PREVIOUS_TASKBOOK_IDENTITY_MANIFEST_COMMIT_SHA | `7c13c3e158cac0760db201b5e26fff63a2a46482`，该提交路径解析到上述清单 Blob |

清单第3–24行、任务书第152–158、232、3197行一致；PREVIOUS 七字段中六项身份值与对应 R28 六字段逐项相等，余下路径正确。

R28 阶段二原提交说明实读为 `docs(3.5.28): add R0.28 identity manifest`，未包含清单最终 SHA-256。因此清单第25行的 `R28_IDENTITY_MANIFEST_FINAL_SHA256_RECORDED_IN_COMMIT=false` 与事实一致；这是保留的历史漏记，不是本轮新发现，也不能补记后改判 true。

补充核验：R14–R28 各轮最终任务书 Blob/提交绑定、已登记任务书 SHA-256、历史清单 Blob/提交绑定及清单 SHA-256 全部匹配；各轮工作树保留文件与相应历史对象字节一致。R14 FIRST/FINAL 两组另外核验，分别解析为 `ade8391a1766eee446353f63f6a2d0a08a1c53bf` / `22638e575065cec9a85ded43861ccb24e9e089f0`。当前清单 R14 行首字段集合恰为任务书第165行的八字段白名单。R21/R28 的漏记 false，以及 R22–R27 的登记 true 均与原提交说明实读一致；另观察到 R20 原提交说明不含其清单最终哈希，本轮未伪称其已登记。

## 三、UI 字段与外部文件绑定：PASS

- 正式 UI 文档 `docs/3.5.28-ui-fixes.md` 实算 Blob：`257091837625f3b87cc329ad9373056afcb3a400`；SHA-256：`ea0961905ba3aee8083752fa08b2bf4c5975d4cda93759f2f6b1f1943b9b4a77`，与 `g1/UI-MERGE-RECORD.md` 第8–15行一致。
- `UI_SPEC_BLOB_SHA=UI_EFFECTIVE_SPEC_BLOB_SHA`，`UI_EFFECTIVE_SPEC_SOURCE=MERGED_SPEC`、`UI_REVISION_REUSED=false`、`UI_MERGE_OR_WAIVER_STATUS=MERGED`，与任务书第233–245行及清单第139–150行一致。
- `UI_REVISION_FILE` 是实际普通文件、非 symlink。实算 Blob：`e591090f2ded6bdb2c9e51752bfec74a8e1748c0`；SHA-256：`fd5e6accbe39aa3b30a5e5fb1daaf2177d730d3f5cbcd956ea6664a303094878`。与 R14 最终任务书提交所含同路径文件字节完全一致，故 `UI_REVISION_CONTENT_UNCHANGED=true` 正确，不是将“有效规范复用”误标为 true。
- 自代码锚点至 HEAD 只新增文档，没有新增/修改 UI 修订稿，`UI_REVISION_NEW_FILE_COUNT=0` 成立。豁免行号仅是历史辅助字段，不构成书面豁免；正式合并记录第4、17行亦明确未采用豁免。
- 清单登记的 G0 findings、cross-review、DECISION-REGISTER、G0-DISPOSITION、UI-MERGE-RECORD、OWNER-REVIEW、DEC-APPROVAL-REQUEST 和 LIFECYCLE_FREEZE 文件，其 Blob 与文件 SHA-256 均逐项实算匹配。此处只验证文件身份，不据此继承旧报告的技术结论。

## 四、两阶段提交与最终清单哈希登记：PASS

使用 `git diff-tree --no-commit-id --name-status -r <commit>`、`git rev-parse <commit>^` 和 `git show -s --format=%B <commit>` 读取实际提交。

| 环节 | 实际对象与变更 | 判定 |
|---|---|---|
| 准备提交 | `4f398c0826075559e6732ccd0b899bba7d38a2a5`，独立新增 COVERAGE-MATRIX 与四份 r29-remediation 准备材料；位于阶段一之前 | PASS |
| 阶段一 | `926f190a37e5ec360cafcc5eb11d79cda4e54e25`，父提交为上述准备提交；仅 A 任务书 | PASS |
| 阶段二 | `d324130e366c72c61665dddefdc02ac61ad1e506`，父提交为阶段一；仅 A 身份清单，未改任务书 | PASS |

阶段二提交说明实际包含精确键和值：

```text
Identity-Manifest-SHA256: c23db9061f27e4359a93d81a942435ef35cbf3ddf8899d834520c6a047f24f37
Taskbook-Commit: 926f190a37e5ec360cafcc5eb11d79cda4e54e25
```

前者与最终清单完整字节实算一致，后者与阶段一提交一致，满足任务书第3201行。未将本清单自身最终哈希或自身提交 SHA 回写清单。

`40a6e182cdbcc8cb21754d98a52ea70e14ec0f5f` 是 HEAD 祖先（`git merge-base --is-ancestor` 返回0）；从该锚点至 HEAD 仅七份新增文档，没有生产/测试代码、Schema、CI 或运行时配置变化。`git diff --check <代码锚点> HEAD` 返回0。此项是提交差异检查，不是运行测试。

## 五、历史快照与当前状态隔离：PASS

- 任务书第45、97、110行明确旧矩阵只按历史时点解释，当前身份以头部/§1.2为准、当前治理以§26为准；第3163行将§25明确降为 R28 历史快照。
- 程序对 R28 与 R29 的§17–§24逐节比较，正文保持一致。§25最初整节比较因末尾新增分隔空白与 `---` 返回不同，进一步读取 diff 后确认旧节正文完整保留，差异只有新§26前的分隔，不是改写历史结论。
- 清单第335–340行明确当前 R29 状态；第342行把后续说明限定为 R28 历史时点。该历史尾段与原 R28 清单连续文本一致，旧 `NOT_FROZEN`、`OPEN_G2`、不进入 G2 等说明不能用于描述当前 R29。
- 历史 `CODE_BASELINE_SHA` 在清单第190行保留，任务书第120、3152、3191行明确分离历史 G0 基线、本轮整改现场与未来最终代码 SHA；没有用旧测试冒充最终代码验证。
- §26.7（第3195–3201行）要求旧报告/日志保留原绑定，逐项回源和重验；§26.1/§26.6（第3143–3150、3187–3191行）保留 G1 待补证、G3/G4 未接受和最终代码/文档双身份边界。不能从本次身份审核 PASS 推导技术 G1 PASS。

## 六、P0/P1/P2 与未覆盖项

| 等级 | 本轮新发现数 | 结论 |
|---|---:|---|
| P0 | 0 | 本审查范围未发现 |
| P1 | 0 | 本审查范围未发现 |
| P2 | 0 | 本审查范围未发现 |

未覆盖/未执行：产品代码正确性、技术 G1 全范围关闭、旧证据逐项运行重验、G3/G4、发布与远端状态。均不因身份核验通过而升级。

工具问题：首次历史批量读取因 Git 默认中文路径转义导致路径筛选 StopIteration；改用只读 `git -c core.quotePath=false` 后，完整批次成功执行。中途上游暂时不可用，首次未能落盘报告；恢复后复用既有完整核验结果生成本报告，没有据失败调用捏造结果。

## 操作边界

只读本 worktree 和派发快照，不读主工作树或其他 reviewer 报告。唯一新增产物是本根目录 `REVIEW-B.md`；未修改其他文件、未跑测试、未提交、未推送。报告自身 hash 在外部回复登记，不嵌入报告制造自指。
