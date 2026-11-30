# 3.5.27 SQLite 迁移事务边界实测证据

> 性质：G1 冻结文本 §9.3.1 的技术证据归档（任务书 R2.3-13 后续修订）。
> 环境：Python 3.14.9，SQLite 3.53.1（完整 `compile_options` 见原始日志）。
> 脚本：`docs/evidence/3.5.27/sqlite-migration-probe.py`（只读探测，不接触任何生产库）。
> 原始输出：`docs/evidence/3.5.27/sqlite-migration-probe.log`。
> 复现：在任意装有 Python 3 的机器上执行 `python3 docs/evidence/3.5.27/sqlite-migration-probe.py`，所有用例在临时目录完成并自动清理。

## 一、证据等级说明

本目录归档的是**完整原始测试记录**：含 SQLite 版本、全部编译选项、每个用例的实际 SQL 与实际输出（不是 PASS/FAIL 摘要）。`foreign_key_check` 检测到违规时保留了具体返回行，例如 CASE 5 的 `[('ch', 1, 'pa', 0)]`、CASE 9 的 `[('ch', 1, 'pp', 0)]`。

该证据用于支撑 §9.3.1 的事务边界判断，**不替代 G0/G1 在真实旧库副本上对项目实际表结构的取证**；它证明的是 SQLite 引擎能力边界，不是本项目迁移方案已经验证通过。

## 二、实测结论汇总

| 用例 | 实测输出 | 支撑 §9.3.1 的判断 |
| --- | --- | --- |
| CASE 1 DDL 事务回滚 | rollback 后表清单 `[]` | DDL 可参与事务原子性 |
| CASE 2 `foreign_keys` 事务内切换 | 设为 ON 后实际仍 `0` | 该 pragma 只能在事务外设置；不否定单事务，只限定准备阶段 |
| CASE 3 ATTACH / DETACH | ATTACH 可读（rows=1）；DETACH 报 `database src is locked` | 禁止跨库 ATTACH 复制；事务内不可 DETACH |
| CASE 4 `journal_mode` 切换 | 报 `cannot change out of wal mode from within a transaction` | 事务内不切换 journal mode |
| CASE 5 事务内 `foreign_key_check` | 返回违规行 `[('ch',1,'pa',0)]` | 提交前可校验外键，且必须检查返回集 |
| CASE 6 `ALTER TABLE RENAME` 对照 | 默认（读回 legacy=0）：子表 FK、视图、触发器（定义含 `SELECT id FROM parent`）引用均被改写为 `"parent_new"`；`legacy=ON`（读回实际值 1）：三者引用均保持 `parent` 不变 | 两种表重建算法都经实测：默认需显式恢复引用，`legacy_alter_table=ON` 可保留引用；G0/G1 据此二选一冻结 |
| CASE 7 WAL 写事务与读连接 | writer=99，reader=1；reader 写入报 `database is locked` | 必须停服务、确认无并发读写 |
| CASE 8 `foreign_keys` 连接级 | 新连接 0 → ON 后 1 → 重开 0 | 提交后须重开/验证连接，防连接池复用 |
| CASE 9 `integrity_check` vs `foreign_key_check` | integrity=`ok`，fk_check=`[('ch',1,'pp',0)]` | 两者不可互相替代，必须都执行 |
| CASE 10 WAL 直接 cp vs `VACUUM INTO` | cp 后 `no such table: t`；VACUUM INTO 完整 | 备份必须是 SQLite 一致性备份 |

## 三、对冻结文本的约束推导

1. **单事务可行**：DDL 可回滚、外键可在事务内校验（CASE 1、5）。因此 §9.3.1 旧文本「实现方式不冻结为单事务」无技术依据，删除。
2. **事务外准备**：`foreign_keys=OFF`、`journal_mode` 保持原值均在事务外完成（CASE 2、4）。
3. **单库原地重建**：禁止 staging、`ATTACH` 跨库复制、`DETACH` 与文件系统发布替代事务（CASE 3）。
4. **提交前校验**：`foreign_key_check`（查返回集）+ `integrity_check` + 行数/ID 映射/唯一性/目标 Schema 比对（CASE 5、9）。
5. **停服务**：WAL 下事务不阻塞其他读连接（CASE 7），迁移窗口必须独占。
6. **表重建算法冻结**：CASE 6 用两个独立库对照并读回 `PRAGMA legacy_alter_table` 实际值（默认 0、开启 1），触发器定义含 `SELECT id FROM parent WHERE id = NEW.pid`，确实引用被重命名的 parent 表。默认情况下 FK OFF 的 RENAME 把子表/视图/触发器引用都改写为 `"parent_new"`，须显式恢复；开启 `legacy_alter_table=ON` 后三者引用均保持 `parent` 不变。两条路径都已实测有效，G0/G1 须据此二选一冻结，不得笼统写"关闭外键即可"。注意 CASE 6 只测单纯 RENAME 的引用行为，不是完整父表重建；完整重建算法仍须 G0/G1 用真实父子表组合验证。
7. **连接状态与备份**：提交后重开连接验证外键已启用；备份用 `VACUUM INTO` 或 SQLite backup API，禁止 cp 主库文件（CASE 8、10）。
