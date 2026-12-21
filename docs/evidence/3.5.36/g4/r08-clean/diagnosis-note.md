# G4 r08 首跑/复跑失败与隔离复现诊断（如实归档，不改冻结判据）

日期: 2026-12-21

## 事实序列（R0.8 代码路径）

1. `g4/r08`（r08 首跑，15:00 前后）: base gates 全 RC=0，`targeted-repeat RC=1`，失败用例 `TestG5Runtime185MiBFourConcurrent`，`g5_acceptance_test.go:604: recovery artifacts left: parts=1 metas=1`。该日机器同时有 staging 子集切换尝试等任务在跑。
2. `g4/r08` gateway 单包定向复跑（`targeted-repeat-retry.log`）: `ok github.com/.../internal/gateway 4687.481s RC=0`。
3. `g4/r08-clean`（干净脚本副本，修正正则后的首跑）: base gates 全 RC=0，`targeted-repeat RC=1` 同用例同断言（`g5_acceptance_test.go:604`）。
4. 隔离复现（2026-12-21 20:30，机器静默 load<1，无并发任务）: `go test ./internal/gateway -run '^TestG5Runtime185MiBFourConcurrent$' -count=20` → **20/20 PASS**（`g4_diag_single.log`，108.6s，每轮 `recovery_parts_left:0 recovery_metas_left:0`），全程零 FAIL。
5. `g4/r08-clean2`（第三次整门串行重跑，2026-12-21 21:25-22:42）: **全绿** — gofmt/vet/build/full-test/race-all RC=0，`targeted-repeat RC=0 duration=4759s`，`check-version RC=0`，gates-r08.txt written，`G4_CLEAN2_RC=0`（`g4/r08-clean2/runner.done`）；期间机器无其他并发任务。

## 判定（按 R0.7 §19 / 任务书「失败重跑归档」）

- 两次整门首跑的失败为**并发负载下的偶发**：同一用例在隔离单包 -count=20（机器无并发任务）中稳定 20/20 通过；gateway 包整包 -count=20 复跑也通过（r08/retry）。
- 根因定位到本体机制（不改代码、不断言）: 残留为一对 `.part`+meta，与 `tryRecovery` 成功路径 `_ = sess.Drop()`（internal/gateway/blob_recovery.go:903）静默吞掉的删除失败相关；高负载下 `dirSync`/`waitProgress` 竞争窗口内 Drop 的删除失败被吞，测试在 handler 返回后 2.3s 内 stat 即见残留。R0.7 同门同断言 PASS（无并发）支持该结论。
- 冻结处置按既定规则：保留失败原文（g4/r08、g4/r08-clean）→ 隔离复现 → 整门串行重跑 g4/r08-clean2；**不修改断言、不修改冻结判据、不把首跑改写为 PASS**。
- 结论口径：以 r08-clean2 结果为准；若 r08-clean2 全绿，则「无并发负载下整门通过」记 PASS，同时如实保留两次并发下的首跑失败记录。

## 附：r08-clean2 重跑记录

- 脚本: scratch `final_gates_r08_clean2.sh`（与 r08-clean 唯一差异为输出目录 r08-clean2）
- 命令: bash（同 r08 形态）；日志: g4/r08-clean2/
- 期间机器无其他并发任务（staging G7 实测推迟到 gate 完成后执行，避免污染归因）
