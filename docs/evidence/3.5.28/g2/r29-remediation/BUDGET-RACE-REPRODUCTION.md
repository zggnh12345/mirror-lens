# G2-GATE-FLAKE-01 本轮复现

- 被测 HEAD：`40a6e182cdbcc8cb21754d98a52ea70e14ec0f5f`。测试时生产代码与 HEAD 一致，仅有新增授权文档未跟踪。
- 本轮诊断测试，不是 G4 阶段通过证据。
- 环境：PATH=/opt/data/cache/tools/go/bin:$PATH；GOPATH=/opt/data/cache/scratch/g0-gopath；GOCACHE=/opt/data/cache/scratch/g0-gocache；GOTOOLCHAIN=local；GOFLAGS=-buildvcs=false；TMPDIR=/tmp。
- 命令：`go test -race ./internal/unified -run '^TestT52ReserveRCommitRace$' -count=20 -timeout=10m`
- 退出码：1。
- 实际输出含 8 次失败：成功预留数依次为 17、17、18、18、17、18、17、17，期望均为 16；包级 FAIL，耗时 0.018s。

## 静态根因

`internal/unified/budget.go` 的 `ReserveR` 在 138–143 行分两次 Load 读取 used/reserved 后只 CAS reserved；`Commit` 在 163–164 行先减 reserved、后加 used。因此转账中间窗口或跨时点读取可低估总占用，让第 17 个及后续预留越过 16 上限。race detector 不必报 DATA RACE，因为字段均为原子操作；这是复合不变量的逻辑竞态，不只是测试等待时序问题。

修复候选为单一 outstanding 额度权威，与已存在 PBudget 的预留语义一致，或用同一互斥锁串行化 Reserve/Commit/Release；具体方案须独立审查后实施。不通过调小并发、减少次数、放宽断言或重跑挑绿消除此阻断。
