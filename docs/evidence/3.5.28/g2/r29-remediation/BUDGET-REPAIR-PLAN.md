# G2-GATE-FLAKE-01 修复方案裁定（尚未实施）

## 输入与独立性

- 代码基线：`40a6e182cdbcc8cb21754d98a52ea70e14ec0f5f`。
- 真实红测见 `BUDGET-RACE-REPRODUCTION.md`，不是 G4 正式证据。
- 双只读顾问平台批次：`deleg_43e8e909`。
- A：`sa-0-701d1d08`，原转录 `/opt/data/cache/delegation/live/deleg_43e8e909/task-0.log`。
- B：`sa-1-56ebac08`，原转录 `/opt/data/cache/delegation/live/deleg_43e8e909/task-1.log`。
- 两者同一基础模型 gpt-6.1-sol、独立会话；本次均只读同一工作树，不声称工作区隔离，咨询结论不能代替最终独立关闭审查。

## 主控回源与方案选择

主控已直接读取 `internal/unified/budget.go:1-240` 与 `budget_test.go:15-85`，并运行原 T52 红测。根因确认：ReserveR 分读 used/reserved 但仅 CAS reserved；Commit 先 reserved-- 再 used++，可让满额状态暂时显示少一个占位。即使交换两行，先读取旧 used、再在完整 Commit 后读取新 reserved 的跨时点组合仍可放行。

选单一 `outstanding atomic.Int64` 权威 CAS，沿用同文件 PBudget 的占位模式，不新增预算锁，不修改冻结值和调用接口。共享 mutex 是可行备选，但影响方法和锁序审计更多，本项不采用。

- ReserveR：保留父 context 预检查，以 outstanding 的单一 CAS 作为占位线性化点；成功后更新 reserved，再返回凭证。
- Commit：保留凭证 once 仲裁，仅将 reserved 转为 used；不减少 outstanding。
- Release：仅 once 竞争胜者减少 reserved，最后减少 outstanding，恰返还一个未提交占位。
- 静止时满足 outstanding=used+reserved≤max；不声称并发读取多个 getter 能得到联合快照。

## 影响面与禁止顺手变更

只改 budget.go 的 R 部分和必要回归测试；不改 PBudget、RangeLedger、Chain/Attempt 状态机、Claim、发送边界、RMax/PMax、Schema、配置、依赖。RReservation 不照抄 PReservation 的 Commit context 语义。

## 验证要求

保留原 T52 断言及红测输出；实现后先重跑原 -race -count=20，再做多 CPU 压力和统一预算调用链回归。补同凭证 Commit/Release 竞争一次性、Release 只重开一个槽、取消父 context 不占位等测试。需要可控交错接缝时仅限内部测试且单独审查，禁止用 sleep 冒称确定性证明。最后按最终代码提交重跑完整门禁，并交未参与实施的 Reviewer 关闭；本文件不将该 finding 标 CLOSED。

## 当前实施停点

待 R0.29 文档双预检查与身份登记收口；本文件仅固定已回源方案，不提前宣称生产实现、G1/G3/G4 通过。
