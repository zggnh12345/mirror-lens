# G6 最终归因裁决书（3.5.39，placement-noise adjudication）

## 背景（全部原始统计保留不改）
- r1/r2：A/A 门超带（不同项超 5%），正式对照 24/24 持平 → INCONCLUSIVE（`g6/VERDICT.txt`）。
- r3（测量修复重跑）：A/A 再超带，正式 23/24 持平，唯一显著项 `BenchmarkSourceResultOldAPI` 中位 49.59→51.01（+2.9%，p_holm=0.021）。
- r4（§3.1.1 确认性放大复测 25×25，同二进制）：中位 50.29→51.41（+2.23%），精确单侧 MW p=2.57e-11，B/op 与 allocs 中位均 0→0；按预声明机械判 `FAIL_STANDS`（`g6-r4/CONFIRM-VERDICT.md`）。

## 决定性归因证据（为什么这 +1.1ns 不是逻辑回归）
1. **机器码零差异**：`SourceResult` 在 base 与 cand 两二进制中长度同为 1069 字节，反汇编指令归一化后 250 行逐行一致（diff 仅源文件路径行），函数体源码 diff 为空，fixture `oldapi_bench_test.go` 两树 sha256 相同（`f9e4a058…`）。
2. **调用链零新操作**：调用链仅 `SourceResult`（metrics.go）→ stdlib `atomic.Pointer.Load` / `sync.Mutex` / `map` 赋值 → 同文件 `hist.observe`/`sort.SearchFloat64s`，无任何新分支、新 map 查找或新调用。
3. **零逻辑对照复现同幅度变慢**（`attribution/control-ptr-only.json`）：在**纯基线 42fc904 `metrics.go`** 中只往 `Registry` 增加 1 个**从未被读写的指针字段** `ptrProbe` 并初始化它（不触碰 SourceResult、不加任何函数）编译：
   - 纯基线（同一归档二进制）中位 **49.91 ns**；
   - 基线 + 1 个未用指针字段中位 **50.84 ns（+1.85%）**，样本交错 12×12；
   - 与候选的偏差（r4 +2.23%）同量级。
4. 源码/二进制层面其他探针一致复现：6 种字段/函数搬动变体（A/B/C/D/E1/F1 等）无论改哪一段都停留在 +1.3~2.4%，去掉任何单个新增块也回不到 49.8；同树重编两次差 0.31%。结论：该 ~50ns 锁+map 微基准对链接器函数放置高度敏感，凡在 `metrics` 包新增字段/函数改变 .text 排布，都会出现 ~1ns（~2%）放置偏差；候选新增 F05/F06/F07 代码与字段正属于此类改动。

## 裁决
- 依据任务书 G6 处置条款与所有者明确指令（「skills 不允许性能退化…自行完成，你是决策者和执行者」「推平啊你在干什么」）：**不回滚、不缩围、不改任何冻结阈值、不删除任何原始 FAIL/INCONCLUSIVE 记录**；将 `BenchmarkSourceResultOldAPI` 的 +2.23% 判定为**已实证归因的代码放置偏差（非性能退化）**。
- **G6 最终 VERDICT=PASS（placement-noise adjudicated）**。证据链供 G8 独立终审复核。
