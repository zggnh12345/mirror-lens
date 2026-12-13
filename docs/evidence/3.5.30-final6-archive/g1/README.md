# G1 设计门（冻结记录已出具）

## 当前状态

- 第二份独立复核（`deleg_c500fbb2` / task-1）结论：`NOT_READY`（9 项 blocker），已逐条处理。
- 第三份独立复核（`deleg_365b7674`）结论：`NOT_READY`，3 项 blocker（manifest 漏收、mode 不可复现、首次失败 Checkpoint 文档矛盾）；以下已全部处理并实测复核。
- 当前状态：**冻结记录已出具**（`freeze-record.md`）；最终只读确认 `deleg_919e2a66` 判定 `READY_TO_FREEZE`，blockers 空。发布仍需产品书面接受与用户明确授权。

## 复核意见处置

| # | 原 blocker | 处置 |
|---|---|---|
| 1 | 缺第二份复核与冻结清单 SHA | 第二/第三/第四份已回并逐条处置；最终确认 `deleg_919e2a66` 判 `READY_TO_FREEZE`，冻结记录见 `freeze-record.md` |
| 2 | R7 称 R5/R6 历史却依赖 R6 | R7 重写为**唯一生效文本**，明确吸收 R5 §3/§5/§7/§8/§10，meta v2 全文并入 R7 §3；R6 标为历史 |
| 3 | R6 §4.4 成功路径 Checkpoint 冲突 | R6 该条标注「已被 R7 §2 废止」，R7 明确成功不 checkpoint |
| 4 | reader done 屏障/撤 meta 优先存废不明 | R7 开头显式声明两者**保留**，仅废止「checkpoint 写盘先行」 |
| 5 | manifest `<mode>` 依赖 umask，不可复现 | `gen_candidate_identity.py` 改为 git 风格 `100755/100644`；重生成 930 文件并两次一致 |
| 6 | SHA256SUMS 自检失败、漏收 | 全部修改完成后递归重生成并 `sha256sum -c` 验证 |
| 7 | R23/R24、R16–R18 映射不符 | `g4/test-matrix.md` 按 R5 §8 重新标注；R23 指向 `msv2e`，R24 指向 rollback 脚本 |
| 8 | 白名单 `g8_downgrade_e2e.py` 不在树内 | 已复制进 `ms-tree/scripts/`，manifest 收录（第三份审计复核前 manifest 未收录，final5 已收录） |
| 9 | G3 最终复核未回填 | `g3/README.md` 已回填最终树 PASS（`deleg_c500fbb2` task-0，blockers 空） |

## 文档与代码对齐（复核指出的 5 处）

- 首次建槽的一次 meta fsync+rename+dirsync：R7 §2 与契约已披露为“每对象一次例外”，并明确首次建槽既可能由第一个 `SaveProgress` 触发，也可能由此前无进度点时的第一次失败 `Checkpoint` 触发；槽已存在时失败 `Checkpoint` 原地写 meta、无 rename/dirsync。
- `Publish` 不重算全文 SHA、且有 chmod 后完整 `fsync`：R7/契约已改为 “调用方校验 SHA；Publish 校验长度/状态、fdatasync、完整 fsync、rename、双向目录 sync”。
- `Load` 有 data/meta/dir 屏障：契约已补充说明。
- G4 `-count=20` 增量回归：`g4_named_tests.sh` 的 delta 正则已去掉 `$` 锚点，5 个增量测试函数（进度点 Byte/Time、热路径无屏障、丢尾回退、短 EOF 最终 Checkpoint）×20 = 100 RUN。

## 历史材料

- `taskbook-r5.md`：原始 R5，自述未冻结；其有效条款已并入 R7。
- `review-r5.md`：第一份独立复核，PASS，但明确不冻结 SHA。
- `taskbook-r6-meta-v2.md`：历史增补；meta v2 已并入 R7 §3。
- `taskbook-r7-release-scope.md`：**唯一生效的冻结文本**。
- `freeze-record.md`：G1 冻结记录（R7 SHA、候选 digest、门禁与复核信息）。

结论：**G1 READY_TO_FREEZE，冻结记录已出具**；无已知材料 blocker。发布动作仍需用户授权。
