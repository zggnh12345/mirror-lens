# G5-controlled（3.5.38，本地受控验收）

范围：httptest/受控夹具上的 F02/F03 行为验收（仅证明机制，不代表真机验收）。

- candidate: a318affba6e4acc9d2deaff56530891446f7130f（C1..C5 + G3/G4 证据提交）
- 运行：`go test -run '^(TestAuthFail|TestPruneSourceEvents|TestRunnerPruneSourceEventsLogsError|TestDailyMaintenanceCallsPruneSourceEvents|TestPrivateAuthWrongPasswordNegativeCache)' -count=1 -v ./internal/gateway ./internal/store ./internal/runner`
- 结果：25 项 PASS（17 F02 + 5 F03 store + 2 F03 runner + 1 既有私有认证负缓存），RC=0
- 日志：`controlled-tests.log`（含 HEAD/CMD/START/END/RC 头）

覆盖要点：
- F02：401+Challenge 不写失败状态；认证成功清除；抑制期内不重复上游预检；同 Host 不同 Repository/CredGen/PolicyGen 隔离；匿名与有凭据路径键分离；403 不归凭据无效；404/410 中性；408/429/5xx 仍源故障；并发 singleflight 仅 1 次上游认证；TTL/容量淘汰只重认证不绕过；日志/DB/指标无原始凭据；RangeCap 不被改写；realm 白名单拒绝抑制生效且不绕过、计数不双计不吞计、跨 realm 隔离。
- F03：7 天边界、幂等、返回 SQL 错误、锁竞争不误报成功、其他表不受影响、runner 每日维护调用并记录错误日志。
