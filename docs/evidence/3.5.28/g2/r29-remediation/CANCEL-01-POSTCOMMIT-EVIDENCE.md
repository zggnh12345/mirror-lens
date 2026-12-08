# CANCEL-01 修复提交后运行证据

被测代码提交：`add6e609832caabf74e4452a325cef151bc5464b`。本记录不把静态独立复核扩成动态独立执行，也不声称整项 finding/技术 G1/G3/G4 已关闭。

命令（与提交前同 Go 环境，TMPDIR=/tmp）：

```text
go test -race ./internal/gateway -run '^TestGW01_' -count=20 -timeout=10m
ok  	github.com/zggnh12345/mirror-lens/internal/gateway	1.132s
```

执行工具返回退出码 0；随后 `git diff --check` 无输出。定向重复结果绑定上述代码提交；整包 race 的 183.883s 结果是提交前诊断，详见 CANCEL-01-RACE-PRECOMMIT.md，不用定向测试替代正式全仓 G4。

原始先红后绿输出：
- CANCEL-01-RED-PRECOMMIT.log：`9bc24937bb6915e4f53c4d4e9058d3da944f8540c5bcba59732e4a17a3a3bec0`；针对前三路径12个子例与阶段间取消的旧行为断言失败，实测 go test 退出1。
- CANCEL-01-GREEN-PRECOMMIT.log：`3c40af6d27df8856d2c63931bd8352ca408cded4515e79a6a4d1d4efd086c53c`；GW01目标集实测 go test 退出0（此日志生成在预取消指标断言补充前，补充后的断言由本次提交后重复测试覆盖）。

独立静态审查报告原文保留。GAP-01 作者动态结果已补，但 Reviewer 未运行测试的事实不变；GAP-02 未穷举边界与 GAP-03 HEAD/Redirect范围缺口保持明确，不冒称它们已补齐。下一轮全量复核仍须针对最终SHA决定 finding 的关闭资格。
