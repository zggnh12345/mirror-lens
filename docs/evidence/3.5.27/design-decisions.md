# 设计决策与反向证据（3.5.27）

- 证据编号：G7-DECISIONS-20261202
- 来源：`docs/3.5.27-design-freeze.md`、任务书 §9/§13、实现与测试
- 基线 SHA：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`
- 生成时点代码 HEAD：`af2ae52`（历史；最终发布提交 `0f5aad1`）
- 生成时间：2026-12-02T10:55Z
- 执行命令/原始输出/退出码：汇总项；原始命令与日志见下方引用文件，退出码均为 0
- 复核人：主控

## 关键决策

| 编号 | 决策 | 实现/证据 |
| --- | --- | --- |
| D-01 | Node 与 Endpoint 分层：`sources` 保持 Node 身份，新增 `source_endpoints` | `schema.go` Canonical；T03–T05、T77 |
| D-02 | 每 Node 每 Round 只注册一次、只计一票 | `roundRegister` 重复拒绝；T40/T49/T95/T98/T104 |
| D-03 | Endpoint 独立探测/健康/代次；Node 聚合重算不复制 | T41–T47、T61/T64/T96 |
| D-04 | 同库原地单事务迁移，`VACUUM INTO` 一致性备份，失败回滚旧版 | `migrate_inplace.go`；T115/T119/T120 |
| D-05 | Gateway 仅在 Node 内选 Endpoint；失败切换不跨 Node | `scheduler.Candidates`；T59–T63、G5 |
| D-06 | Realm 白名单 fail-closed；IPv6 origin 必须带方括号 | `policy.go`、`v2auth/policy.go`；`00358a2` + 新测试 |
| D-07 | 合并不自动发生；只允许显式人工向导；合并失败整笔回滚 | T89/T106–T110；`index.html` 人工向导 |
| D-08 | 不修改凭据格式/AEAD AAD；迁移逐字节保真 | T26；`secret.go`/`creds.go` 未改 |

## 反向注入

```text
T104：一次性 worktree 删除 roundRegister 重复拒绝
→ TestT95 与 TestT98 均确定性 FAIL；worktree 已清理。
G5：停止 B Endpoint（隔离 registry / 真实 TCP 代理）
→ 请求回退 A，digest 不变；恢复 B 后回 preferred=B。
G5 Realm：修复前 B Challenge 被拒，B token 无请求；修复后 B token 签发、返回 B digest。
```

## 原始证据

- `docs/evidence/3.5.27/T01-T120-ledger.md`（T95/T98/T104/T110/T115/T119）
- `docs/evidence/3.5.27/g5/isolated-matrix.md`
- `docs/evidence/3.5.27/g5/real-external.md`
- `docs/evidence/3.5.27/g4/g4-final-00358a2.log`、`g4-race-00358a2.log`

## 结论

关键决策均有实现与具名测试/实机证据；反向注入证明单票与 Endpoint 隔离不是“测试自证”。
