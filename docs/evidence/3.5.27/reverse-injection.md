# 反向注入证据（3.5.27）

- 证据编号：G7-REVERSE-INJECTION-20261202
- 来源：历史 T104 实跑记录、G5 真机故障注入、当前 HEAD `af2ae52`
- 基线 SHA：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`
- 生成时间：2026-12-02T10:56Z
- 执行命令/原始输出/退出码：见下方结果与引用原始记录；测试/请求退出码 0
- 复核人：主控

## T104：删除 Node 提交权校验

2026-12-02 在一次性 worktree 中删除 `roundRegister` 的重复 Node 拒绝逻辑，运行：

```text
TestT95_RoundRegisterRejectsDuplicateNode  -> FAIL
TestT98_EndpointsDoNotIncreaseRoundMembers  -> FAIL
```

失败断言证明：去掉重复拒绝后，多 Endpoint 会增加 Round 成员/票数，测试能捕获。该 worktree 已清理，生产树未改。

## G5：Endpoint 故障注入

隔离环境（双 Bearer Realm）：

```text
preferred=B 正常      -> B digest sha256:820724ab...
停 g5-reg-b，清缓存   -> A digest sha256:e9a13c57...，HTTP 200
恢复 g5-reg-b/token-b -> B digest 恢复
```

真实外部 Docker Hub（两个 TCP 透传 Endpoint）：

```text
双活 preferred=B -> 200 519.77 ms，digest sha256:d9e853e8...
停 B             -> 200 518.27 ms，回退 A，digest 不变
恢复 B           -> 200 513.72 ms
```

## G5 Realm 反例

修复前 B Endpoint 的 `primary_realm=https://[2001:db8::12]:5001` 被规范化/读回成无方括号值，`PolicySnapshot.Allows` 解析失败并 fail-closed，B token 服务无请求；修复 `00358a2` 后 B token 签发、B manifest 返回。

## 结论

关键安全/共识属性有反例注入证据，不是仅正向测试。详细原始记录见 `g5/isolated-matrix.md`、`g5/real-external.md`、`T01-T120-ledger.md`。

## 2026-12-02 二次反向注入（临时副本，已清理）

- 临时副本：`/opt/data/cache/scratch/reverse-inj-20261202`（从当前实现工作树复制，未改生产树）。
- 注入操作：删除 `internal/runner/round_lifecycle.go` 中 `rd.members[id]` 已存在时的 `return false`，保留其余代码。
- 运行命令：`go test ./internal/runner -run "TestT95_RoundRegisterRejectsDuplicateNode|TestT98_EndpointsDoNotIncreaseRoundMembers" -count=1 -v`
- 原始日志：`docs/evidence/3.5.27/reverse-injection-20261202-rerun.log`
- 退出码文件：`docs/evidence/3.5.27/reverse-injection-20261202-rerun.exit`（内容为 `1`，表示注入后测试按预期失败）
- 失败断言：
  - `t95_single_vote_test.go:45: 同一 Node 第二次 roundRegister 必须被拒绝`
  - `t95_single_vote_test.go:117: Node 1 的第二个 Endpoint 不得二次注册`
- 清理：临时副本已删除；生产工作树未应用注入。

该结果证明反向注入仍有效：删除 Node 单票守卫后，T95/T98 立即转红，不是只靠代码静态存在判定。
