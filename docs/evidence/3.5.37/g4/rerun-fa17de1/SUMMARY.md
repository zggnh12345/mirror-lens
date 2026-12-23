# G4 全量门禁重跑（R0.5 / 候选 fa17de1）

- 候选 HEAD：`fa17de1bafed8d301ed44e14a1cca98cf72d6746`（工作树干净，仅未跟踪本证据目录）
- 任务书：R0.5 `docs/3.5.37-unattended-delivery-taskbook-R0.5.md` SHA-256 `4ca3a50c8f34cf1fd85656894520d487694f570dac6f1ecf3d3e5c9ef5dbd721`
- 环境：go1.27.3、GOPATH/GOCACHE/GOMODCACHE=g0-*、`TMPDIR=/tmp`、`GOTOOLCHAIN=local`、`GOFLAGS=-buildvcs=false`；串行执行。
- 结果：G4-01 gofmt RC=0（无输出）；G4-02 vet RC=0；G4-03 build RC=0；G4-04 test ./... RC=0（36 包 ok，0 FAIL，gateway 261.680s）；G4-05 race ./... RC=0（36 包 ok，0 DATA RACE，gateway 375.599s）；G4-06 单轮 gateway 257s → 20×257+600=5740≤7200，六包 ×20 `-timeout 120m` RC=0（23:12:01–00:38:48）；G4-07 named-count=24、COUNT_OK、DIFF_EMPTY=OK；G4-08 grep 无输出、TestSeamlessSwitchConfigLoad PASS、TestMainWiresSeamlessSwitch PASS；G4-09 版本门 RC=0（3.5.37，常量唯一）；G4-10 静态二进制 BUILD_RC=0、NO_NEEDED、`--version` = `mirror-lens 3.5.37 commit=fa17de1… built=2026-12-23T15:07:13Z`、sha256 `52237da3a984bc22231f485ce7d8d9d382cf4a8c13f4b8762bc0588bc4ba1b76`；G4-11 schema/依赖/配置 diff 空。
- G4-12 回滚演练：§5 P1–P4 提交未变（历史 `g4/rollback.log` 仍适用）；新增提交 `fa17de1` 为 T17+§3.7 修复，非 §5 包提交。
- 日志均以 `HEAD=fa17de1…` 开头，原样保存于本目录。
