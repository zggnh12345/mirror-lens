# §6.7 完整锁序证明（基于冻结代码 7a3985ca 实核验）

- 冻结代码基线：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`（main）
- 授权依据：项目所有者本轮 AD-10 锁序裁决方向
- 性质：G1 设计证明；**不宣布 §6.7 PASS**——见第 4 节两条阻断。

## 1. 目标全局锁序（所有者冻结方向）
```
NodeSlot → EndpointSlot → roundGate → round.barrier → Engine.mu → Store 事务(BEGIN IMMEDIATE)
```
允许嵌套，不要求每条路径取全部锁。约束：
- Node 状态与 Endpoint 任务：先 NodeSlot 后 EndpointSlot；禁止 EndpointSlot → NodeSlot 反向。
- 多 EndpointSlot：按 endpoint_id 稳定升序获取，逆序释放。
- Round：只能 roundGate → barrier；禁止 barrier → gate 反向。
- Engine.mu 只做短暂状态/引用管理；持 Engine.mu 时禁止再取 NodeSlot/EndpointSlot/roundGate。
- Store 事务在内存准入锁之后；事务内禁止反向调 Engine 管理入口。
- 网络等待期间不得持任何锁或事务；锁超时在事务开始前发生，失败不留部分内存状态。

## 2. 冻结代码已核验的锁序（可继承基础）
| 路径 | 位置 | 实测顺序 | 结论 |
| --- | --- | --- | --- |
| coordinateSource | manage.go:44-87 | sl.mu → acquireRoundGuard(roundGate→barrier) → fn(Store tx) → invalidateLocked → guard.commit | 符合 |
| acquireRoundGuard | round_invalidate.go:44-67 | roundGate → 若成员再 barrier | 符合 gate→barrier |
| roundRegister | round_lifecycle.go:45-66 | sl.mu(调用方持) → roundGate → barrier → 写 members[id] | 符合；但见阻断 B2 |
| roundSeal | round_lifecycle.go:70-79 | roundGate → barrier → sealed=true | 符合 |
| roundEnd | round_lifecycle.go:85-96 | roundGate → barrier(置valid=false,unlock) → Engine.mu → 释放 gate | 符合 gate→Engine.mu，无反向 |
| commitIfRoundValid | coord.go:263-283 | 持 sl.mu + barrier.RLock → 校验 → fn 至 COMMIT | 事务在准入锁内，符合 |
| Engine.mu 全部使用点 | p0_1_engine.go:24/44/51、runner.go:148/252/645/684、round_lifecycle.go:94 | 均为 state/inflight/digest 叶子操作，持 e.mu 期间不再取 slot/gate/barrier | 无 Engine.mu→锁 反向，符合 |

## 3. 反向路径排除（实测）
- **Engine.mu → {slot,gate,barrier}**：全仓 `e.mu.Lock` 五处文件逐一核对，无一处持 e.mu 再取上层锁 → 无反向。
- **barrier → gate**：acquireRoundGuard/roundSeal/roundEnd 均 gate 先于 barrier。
- **Store 事务 → Engine 管理入口**：coordinateSource 的 fn 只调 `e.st.*`，不回调 Engine → 无反向。
- **EndpointSlot**：3.5.26 不存在；3.5.27 目标新增，约束「NodeSlot→EndpointSlot」为设计需证项（见第 4 节 B3）。

## 4. 阻断（未闭合前 §6.7 不得 PASS）
### B1 — API 直达 Store 绕过 Engine 协调（实测）
- internal/api/hosts.go:88 AddSourceHost、:115 RemoveSourceHost、:145 SetSourceHostEnabled、:165 ResetSourceHostVerdict —— 直接 `s.st.*`，无槽位/Round/代次守卫。
- internal/api/policy.go:91 SetRealmPolicy、:100 DeleteRealmPolicy —— 同上。
- 对照：internal/runner/manage.go:196 `Engine.AddSourceHost` 已存在，但 API 未使用。
- 结论：管理操作存在两条线性化边界（Engine 协调 vs 直达 Store），§6.7 锁图缺此线，**不 PASS**。
- 闭合要求：上述六类写统一经 Engine 协调入口；确不需 Round 屏障者须逐项证明影响范围/代次/迟到拒绝，不得只写 withRound=false。注意 `Engine.AddSourceHost` 当前为 coordinateSource(withRound=false)（manage.go:197），需补证其无 Round 影响或改走 Round。

### B2 — roundRegister 未拒绝同 Node 第二次注册（实测）
- round_lifecycle.go:59 `rd.members[id] = roundMember{...}` 直接覆盖，无重复判断。
- 任务书 §6.5 R1-05（L484-486）与 T95（L2360）要求：每 Node 每 Round 唯一注册，第二次注册被拒绝且不覆盖 baseURL/gen。
- 结论：现实现=覆盖，**不满足**；须改为拒绝或证明合并语义。

### B3 — EndpointSlot 为新增锁，反向路径待证
- 3.5.26 仅有 SourceSlot；EndpointSlot 尚不存在。目标顺序要求 NodeSlot→EndpointSlot，须在 3.5.27 设计中证明无 EndpointSlot→NodeSlot 反向、多 EndpointSlot 按 id 升序、释放逆序。

## 5. §6.7 结论
锁序**方向**可冻结为第 1 节；但 B1/B2/B3 闭合前，§6.7 **保持 BLOCKED，不宣布 PASS**。B1/B2 属代码事实级阻断，需 G2 授权后修；本轮仅冻结设计约束与反例断言。

## 6. 独立复核补正（2026-12-01，回源核实后）
独立复核 verdict=BLOCKED，回源 `7a3985ca` 逐条核实结论如下：

- **B1 清单不完整（成立）**：v1 只列 6 处，实测另有 api.go:658/991、trusted_api.go:130/147、trustedmap.go:84/101；复核另列 replicas/schedorder/starrace/crossregistry/relay_pin 多处（TO_VERIFY）。
- **第三条写路径（成立）**：`runner/hostprobe.go:511 CommitHostProbe` 仅 r.mu 保护，不取 slot/roundGate/barrier，未入锁图。
- **B2 覆盖不足（成立）**：仅"第二次拒绝"不够；§6.5 L1361-1376 R2.1-02 要求同轮 Endpoint 切换状态机（只换票据 endpoint 维度、旧票据作废、迟到不提交、单票不变），须补。
- **B3 设计缺失（成立）**：v1 只复述顺序约束，无 EndpointSlot 结构设计；且 §6.8 L1469-1495 合并涉及两个 Node，未定义多 NodeSlot 全序，A→B/B→A 死锁风险。
- **MINOR（成立，已并入 closure-spec v2 E 节）**：证明漏列 runner.go:264/657 的 e.mu 使用点；audit 未强调同事务；SetRealmPolicy deferred vs BEGIN IMMEDIATE；barrier 不可超时；ArchiveStale/Cleanup/Prune 未审；T97/T98 编号需核。
- **锁序方向本身仍 OK**：既有 Engine 路径（coordinateSource/acquireRoundGuard/roundBegin/Seal/End、Engine.mu 无反向）经复核确认无反向，第 1 节方向可保留。

**结论：§6.7 不 PASS。** 补正已写入 G1-S67-closure-spec.md v2（B1 扩清单、B4 §6.5 状态机、B5 多 NodeSlot 全序）。


## §6.7 当前状态（2026-12-01 更新）
- 上文"§6.7 不 PASS / 保持 BLOCKED"为各修订时点历史结论，B1/B2/B3 已由后续 v4–v6.1 逐条闭合。第七轮终签 `deleg_a09d9fcc` verdict=PASS，§6.7 **已正式 PASS 并冻结**。
