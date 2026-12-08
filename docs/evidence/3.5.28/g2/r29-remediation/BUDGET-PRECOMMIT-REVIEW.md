# G2-GATE-FLAKE-01 修复预审与证据缺口

- 平台批次：`deleg_4b862a0e`；独立只读 Reviewer `sa-0-3949747f`。
- 所审基础 HEAD：`d324130e366c72c61665dddefdc02ac61ad1e506`，叠加 `internal/unified/budget.go` 工作树 diff 和新增 `r29_budget_test.go`。该预审不是提交 SHA 上的最终关闭复核。
- 原 verdict：`PASS_WITH_EVIDENCE_GAPS`。静态代码审查未发现新增代码缺陷；Reviewer 按只读约束未运行测试。

## R-EVIDENCE-01（未关闭）

新增 Commit/Release 竞争测试在双方完成后才申请替代预留，验证一次性仲裁和结算后容量；旧实现也能满足这些新断言。它们不应被宣传为原超额缺陷的定向检出器。原 T52 已在旧实现真实失败，修复后重复通过，但仍是依赖调度的证据。

独立关闭前应补：受控交错覆盖原 Commit 转账窗口、Reserve 跨时点读取以及 Release 与新 Reserve 交错；旧实现定向失败与修复实现通过的成对证据。禁止使用 sleep 代替确定性调度，不为测试新增公开配置。

## 当前可确认部分

Reviewer 已静态核对：outstanding CAS 是准入线性化点；Commit 不释放占位；Release 先结算 reserved 再释放 outstanding，once 仲裁保证只有一次返还；原接口、上限、预算错误和取消语义未变化。

作者执行：原 `TestT52ReserveRCommitRace` 的 `-race -count=20` 通过；unified 全包 `-race -count=1` 通过；R 预算测试 `-race -count=100 -cpu=1,2,4,8` 通过。均为提交前诊断，不是正式 G4，不冒称 Reviewer 独立运行。

当前仅达到修复可提交、证据待补；`G2-GATE-FLAKE-01` 不标 CLOSED。
