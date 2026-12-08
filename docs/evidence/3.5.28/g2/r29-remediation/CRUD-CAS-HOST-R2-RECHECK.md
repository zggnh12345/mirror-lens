# CRUD 窄批补修复检与提交后记录

- 原阻断报告见 `CRUD-CAS-HOST-R2.md`，原负面结论保留。
- 实际复检批次 `deleg_44b38be2`，Reviewer `sa-0-4c0290e6`。
- 新结论：本窄批可提交，未发现剩余阻断。入口显式 ParseQuery，解析失败立即400，不再把非法代次降级为无条件删除；已核对 %ZZ、1;bad 独立红测及 r29-crud-r2-green.log。精确trigger错误、冲突六表不变、成功CAS后策略删除断言已落实。DELETE事务边界、兼容包装及GET快照通过。
- Reviewer只读未运行测试，不代表原始全CRUD finding关闭或最终验收。
- 仍未解决：PUT请求体与查询Host冲突、PUT/PATCH显式负代次绕过CAS、Node不存在/退役映射400、PUT提交后重读返回代次。
- 证据仅支持事件插入失败回滚、CAS冲突无副作用及成功删除，不扩称COMMIT失败回滚或确定性并发交错。

## 实施及提交后执行

代码提交 `50b195f8d68310dac44e557bd18e49c940ff0e88`。严格串行运行，三个日志均包含HEAD、命令、起止、EXIT=0：

- `CRUD-50b195f-named.log` SHA-256 `f80ee871d503005999237dbb051faf1a6ae1490b1cbaddd062a185938e428e69`。
- `CRUD-50b195f-store-race.log` SHA-256 `4d15b195649fb381475e9aff0393f6574413647d24b7939d1ec84e93093cfb84`。
- `CRUD-50b195f-api.log` SHA-256 `eececf60429f6b08a63946557e044e34f4468c790222985457cf99e4738d9ab8`。

PRE_GATE_DIAGNOSTIC / NOT_G4_ACCEPTANCE；RELEASE_READY=false。未推送、合并、部署。四份旧台账尚待整批同步，不据旧COVERED/CLOSED自动继承R29验收。
