# G1 事后三线独立复核交叉汇总（3.5.28）

- 基线：`d92f391fa98b5c85e8197cd69c74f6eb20a3c3ba`
- 派发回执：`/opt/data/cache/scratch/g1-postreview/DISPATCH-RECEIPT.md`，`deleg_7bb12b18`
- 审查模型：三条线均由 `global:hy4flash-free` leaf subagent 执行；会话与工作区隔离，不冒称不同模型。
- 结论：**G1 不可宣布 PASS；G2 不可宣布 PASS。** 三线均为 `CHANGES_REQUIRED`。

## 1. 三线原始结论

| 线 | verdict | P0 | P1 | P2 | 报告 | SHA-256 |
|---|---|---:|---:|---:|---|---|
| A | CHANGES_REQUIRED | 1 | 2 | 3 | `REVIEW-G1-A.md` | `0a0a5cc62822bb97dcb9ba34cc4de45c8231ceb779130b4339f735ae84fc4c38` |
| B | CHANGES_REQUIRED | 0 | 1 | 2 | `REVIEW-G1-B.md` | `f96785a3712a19098fa29e842ef650e55d5eff9f003744aa98548e9d7913e76c` |
| C | CHANGES_REQUIRED | 0 | 5 | 2 | `REVIEW-G1-C.md` | `e459a405aaf34e7f047d1c1b3cd381f70418808ead282b867111569e990eb0af` |

上线结论不按三份计数相加；以下按根因去重。

## 2. 交叉确认的关键根因

1. **执行顺序偏差（A P0-1）**：R0.28 §16/§25 的 G1 门禁未通过即发生 G2 生产修改与推送。已按事实登记在 `G2-BASELINE-LOCK.md`，不倒改历史、不宣布 G1 PASS。
2. **审计自引用错误（A P1-1）**：原 `G2-BASELINE-LOCK.md` 把 `8315dd57` 写成审查基线，但该文件首次出现于 `d92f391`。本轮已修正为 `d92f391`；不删除原报告，修正另记。
3. **G1 PASS 门禁双口径（A P1-2）**：§8.4 要求任何 P0/P1 未关闭则相关子门禁 BLOCKED；§25.2 只要求映射。保持 BLOCKED，不自行选择有利解释。
4. **身份链提交说明缺陷（B P1）**：`7c13c3e` 提交说明未写 R0.28 清单最终 SHA-256 `49afaa27...`；不改写历史，另建补记文件。
5. **映射与实现缺口（C P1×5/P2×2）**：P1/P2 未逐项入台账；AddSource 事务/准入、EndpointUpdate 字段与 Realm 初始化、EP-007 幂等、CDN allowlist 缺口确认；Token 代际与 Realm GET 退役校验为 P2。

## 3. 已独立复现事实

- C 线在 `d92f391` 实测 `go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1` 均 rc=0，35 包 ok；TMPDIR=/opt/data 下 `TestMigrateModePreserved` 700/640 差异可复现，不计代码缺陷。
- A/B 均实测 12/12 身份锚点 blob 与 SHA-256 一致，且两阶段提交边界正确。
- B 线实测 UI §16 无旧身份模型现行残留；身份链一致但提交说明有 P1。

## 4. 处置边界

- 本汇总不关闭任何 finding；不把审查通过写成 G1 PASS。
- 不改写 R0.28 任务书、身份清单、DEC 登记；双口径与 FakeIP 边界仅记录，待所有者裁决。
- 下一步按用户计划进入阶段2：把 7 P0 / 49 P1 / 25 P2 全部展开为逐项台账，再按批次实施、独立复核。
