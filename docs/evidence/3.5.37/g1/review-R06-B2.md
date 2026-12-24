VERDICT=CHANGES_REQUIRED
审查范围: B4 短回线只读复核（未读 A 线报告；未改仓库/脚本/证据，未提交、未起服务进程、未联网；仅落盘本报告）
正式文本: `/opt/data/cache/scratch/ml-3.5.36/repo/docs/3.5.37-unattended-delivery-taskbook-R0.6.md`
runner: `/opt/data/cache/scratch/g7-r05-run/g7r05.py`
实跑证据: `/opt/data/cache/scratch/g7-r05-run/evidence/g7-6-r06.json`（下简称 `g7-6-r06.json`）

## 身份实测
- `sha256sum` 实测：`2bc8f02cb733035ffdbbd945ad8b7d007619dab660d1bed42f3d99baa376c0a5`，与委托值一致。
- `git hash-object` 实测：`32be51414c2b12b3e125f07aaad850e60127c695`，与委托值一致。

## 逐条状态表（遗留项与新增核查）
| 项 | 状态 | 回源证据（文件:行号）与核验说明 |
|---|---|---|
| P1-1 分类/地板/轨迹/`fd_g7_verdict` 进入正式 g76 | 闭合 | `g7r05.py:461-486` 实现逐 fd `fd_classify`；`:488-489` 实现 `fd_cls_key`；`:491-589` 实现 `phase_g76` 与 `fd_g7_verdict`（`:571-583`）；主入口 phase 调度表 `g7r05.py:626-627` 将 `"g76"` 映射到 `phase_g76`。`g7-6-r06.json:11-12` 记录该 runner，实测 floor/before/after_samples 与判定字段齐全（`:13-324,325-343,351-467,476-499`）。 |
| P1-2 轨迹逐点逐类 classify；socket 用分项；non_socket 聚合 | 闭合 | `g7r05.py:541-548` 的 `s2/s30/s60/s90/s120` 均经 `sample_at` 调 `fd_classify(lpid)`，`:524` before 亦分类。`:484` `non_socket=file+pipe+anon+dev+unknown`；socket 判定 `:560-568` 全用 `counts["socket"]`，未用 total；total 仅出现在旧口径对照字段 `:584`，不进 `fd_verdict`。实跑各点 socket/non_socket/total 自洽（如 `g7-6-r06.json:356-372,378-395,401-418,424-441,447-464`）。 |
| P1-3 地板逐类相等；不收敛进 INCONCLUSIVE 并传 verdict | 闭合 | `g7r05.py:507` `floor_stable` 与 `:509` `floor_last3` 均用含 `unknown` 的 `fd_cls_key`（`:488-489`）逐类比较。`:571-572` `not (floor_stable and floor_last3)` 在 `stable_last2` 或 `stable_last3` 任一不成立时给 `INCONCLUSIVE`；`:586` 在 `fd_verdict != "PASS"` 时原样返回 `fd_verdict`，故 `INCONCLUSIVE` 正确传到 `out["verdict"]`。多稳定窗（last3）加严与 R0.6 `:4`“须与地板实例自身多次稳定窗交叉一致”一致。 |
| P2-1 非 socket 单侧 ≤基线+2 口径统一 | 闭合 | R0.6 `:353`、`:431` 均为单侧 `≤基线+2`；代码 `g7r05.py:559` 为 `ns_2 <= ns_base + 2`（无 `abs`）。全文 grep `±`：`:351`（G5 goroutine ±4）、`:352`（G5 FD ±2）、`:310`（G5/goroutine 说明）、`:636`（历史关闭表括注）均非 G7 新判据残留；`:4` 仍写“维持 ±2 上限单独判”，但紧接括号明确“（单侧 ≤基线+2，堵掩盖）”，语义已锁定为单侧。 |
| P2-2 计时锚 `t_end`、offset 覆盖与实值 | 闭合 | `g7r05.py:527-534` 在 `download` 返回后立即取 `t_end=time.time()`；`:536-541` `sample_at` 以 `target=t_end+at_s` sleep，并在 `fd_classify` 前记录实际 `now_off=time.time()-t_end`（非相对 2s 点重置，亦无累计漂移）。采样 `:543-547` 为 2/30/60/90/120s（首间隔 2→30s 为 28s，其后 30s，满足每 ≤30s 轨迹至 120s）。`g7-6-r06.json` 实测 `offset_s` 依次为 `2.0`（:354）、`30.0`（:377）、`60.0`（:400）、`90.0`（:423）、`120.0`（:446）。 |
| P2-3 round2/3 Δ、readlink/地板 socket=1 限制与 unknown 一致性 | 闭合 | R0.6 `:4` 已补 `Δ−19（after2 −63）` 与 `Δ−12（after2 −29）`。源证据核实：`docs/evidence/3.5.37/g7/round2-official/G7-round2.md:39` `delta=-19`、`:40` `delta=-63`（另见 `:56,:63`）；`docs/evidence/3.5.37/g7/round3-original-config/G7-round3.md:44` `delta=-12`、`:45` `delta=-29`（另见 `:46,:47`）。R0.6 `:4`“实施限制登记”已文字写明：readlink 失败计入未知类并按非 socket 从严（或整次 INCONCLUSIVE），以及地板 socket=1 不证明为 listener、须多次稳定窗交叉一致。代码 `g7r05.py:468-470` 将 readlink 异常计入 `unknown` 而不丢弃，`:484` 把 `unknown` 并入 `non_socket`，`:488-489` 纳入逐类 key，与文字允许的首选项一致。 |
| `ns_end_ok` 是否有文本依据 | 有依据（但只覆盖非 socket，见 N-P1-2） | R0.6 `:3`、`:353`、`:431` 均明写“任一类 120s 终点仍 > 地板+2 记 FAIL”，故 `g7r05.py:557-558` 的 `ns_end_ok = ns_120 <= floor_last["non_socket"] + 2` 进入总判定 `:572` 有明确文本支持；缺陷是对称的 socket 120s 终点未独立强制（N-P1-2）。 |
| 本次实跑 `g7-6-r06.json` verdict 是否按 R0.6 文本算出 | 是，FAIL 正确（不证明代码无其它分支 bug） | 独立按 JSON 原数重算：地板 165/180s（及 135s）逐类全同（`g7-6-r06.json:214-299,321-323`），`floor_stable=true`、`floor_last3=true`；地板 `socket=1`、`non_socket=10`，故 socket 限值 `1+2=3`、非 socket 限值 `10+2=12`。2s 非 socket `10≤12` 为真（`:481-484`），非 socket 120s `10≤12` 为真（`:485-486`）；但 socket 2s=`72>3`（`:487,489`），轨迹 30/60/90/120s socket 为 `69/7/7/7`（`:379,402,425,448`），从未达到 `≤3`，`reached=false`、`strict_flat=false`（`:492-493`）。socket 120s=`7>3` 触发“任一类 120s 终点”FAIL；且回收路径亦不成立。故 `fd_g7_verdict=FAIL`（`:496`）严格符合 R0.6。RSS `VmHWM` `38124−28052=10072 KiB ≤65536`（`:468-470,498`），`rss_ok=true`；`out.verdict` 因 `fd_verdict=FAIL` 落为 `FAIL`（`:499`），与 `g7r05.py:572,585-586` 一致。 |

## P0/P1/P2 问题清单（遗留与新发现分列）

### P0
- 遗留：0 条开放。
- 新发现：0 条。
- 小计：P0=0。

### P1
- 遗留：0 条开放（原 P1-1/P1-2/P1-3 均已闭合，见上表）。
- 新发现：3 条。
  1. **N-P1-1（RSS 超限可错误返回 PASS）**：`g7r05.py:586` `out["verdict"] = "PASS" if (fd_verdict == "PASS" and out["rss_ok"]) else fd_verdict`。当 `fd_verdict=="PASS"` 且 `rss_ok==False` 时，条件为假走 `else fd_verdict`，结果仍是 `"PASS"`。纯表达式反例已复核：`fd_verdict=PASS, rss_ok=False → out.verdict=PASS`。违反 R0.6 `:354`（RSS ≤64 MiB）、`:356`（任一类超阈值记 FAIL）及 `:431`（RSS 增量 ≤64 MiB）。应显式在 `fd_verdict=="PASS"` 且非 `rss_ok` 时返回 `FAIL`（非全新/干扰情形按文本为 `INCONCLUSIVE`）。
  2. **N-P1-2（socket 120s 终点超地板+2 可绕过 FAIL）**：`g7r05.py:558` 只计算了 `ns_end_ok`（非 socket 120s），`:572` 的条件 `c1_ok and ns_end_ok and (c2_at2_ok or c2_rec_ok)` 在 `c2_at2_ok=True`（2s socket ≤地板+2）时不经 `strict_flat`，也没有任何独立的 `s120.socket ≤ sock_floor_lim` 检查。反例：`floor.socket=1`、2s socket=`3`（`c2_at2_ok=True`）、之后 socket 再涨到 120s=`10`（`10>3`），只要 `c1_ok/ns_end_ok` 为真即得 `fd_verdict=PASS`（已用 `:572` 原式验证输出 PASS），违反 R0.6 `:353/:431`“任一类 120s 终点仍 >地板+2 记 FAIL”。须增加独立的 socket 120s 终点门（或等价并入总判定）。
  3. **N-P1-3（场景失败、进程退出或 `/proc` 读取失败时 FD 门可 fail-open 成 PASS）**：`g7r05.py:530-531` 吞掉 `download` 异常只记 `dl={"error":...}`，`:533-534` 亦不校验 `http/bytes/sha_ok/len_ok` 进 verdict；`fd_classify` 外层异常在 `:482-483` 仅写 `out["error"]`，随后 `:484-485` 仍按残缺（进程不存在时全 0）计数返回。若采样时实例已死，`s2/s120` 的 `socket/non_socket` 均可为 0，`:556-561` 算出 `c1_ok/ns_end_ok/c2_at2_ok` 全 True；`:549-551` 因 `vmhwm_kb` 为 None 用 `before_hwm` 兜底使 `rss_delta_kib=0`、`rss_ok=True`，最终 `:572,586` 可判 PASS。文本 R0.6 `:424,431` 要求真实场景满足且干扰无法排除记 `INCONCLUSIVE`、不得 PASS。须将场景成功、进程存活、`error` 字段/样本完整性纳入 fail-closed（干扰/测量无效记 `INCONCLUSIVE`，超阈值记 `FAIL`）。

### P2
- 遗留：0 条开放（原 P2-1/P2-2/P2-3 均已闭合，见上表）。
- 新发现：3 条。
  1. **N-P2-1（`reached` 的“此前”范围与代码注释自述不一致）**：`g7r05.py:566` 注释把文本口径明确写为“此前 30/60s 内已至少一个点达到 ≤地板+2”，但 `:567` 代码为 `any(... for x in (s30, s60, s90))`，把末两个采样点之一的 `s90` 也算入“此前”。当 30/60s 均高于限值、而 90s 与 120s 首次降到限值且相等时，代码判 `strict_flat=True`，若严格按“末两个点（90/120s）**此前**轨迹”解释文本 R0.6 `:353` 则会判不满足。建议明确文本“此前”是否含 `s90`；若指末两点之前，代码应改为 `(s30, s60)`。
  2. **N-P2-2（地板只记录名义 `at_s`，≤15s 间隔与实际窗长缺实测时间戳佐证）**：`g7r05.py:500-504` 13 点目标时刻确为 `t0f+0,15,...,180`（0→180s 设计窗满 180s，最后采样点不早于 `t0f+180`），这点满足；但写入 JSON 的 `at_s` 是硬编码 `i*15`，未记录每次采样实际墙钟偏移。sleep-until-target 的调度抖动及前一次 `fd_classify` 耗时差可使相邻实际间隔略大于 15s，事后仅凭证据无法验证“末两个 ≤15s 采样点”的实际间隔。建议为每个 floor 点同样记录实测 `offset_s`。
  3. **N-P2-3（stop 本身实现安全，但调用方未对清理失败/异常退出 fail-closed）**：`Inst.stop`（`g7r05.py:126-138`）先查 `poll()`、再 `terminate→wait(12)→kill→wait(5)`、最后关闭 `logf` 并返回进程已退出布尔值，方法本身安全。但 `floor_inst.stop()`（`:512`）丢弃返回值、未记录 floor 已停；`loaded.stop()`（`:552`）虽写入 `out["stopped"]`，`:571-586` 的 verdict 不检查它；`:497-552` 也无 `try/finally`，断言失败或中途异常会直接抛出并遗留子进程。若 floor 停不掉即进入 loaded 场景（`:512-516`），残余实例可造成干扰，违反 R0.6 `:356,431`“干扰无法排除记 INCONCLUSIVE”。建议检查两次 `stop()` 返回值与前后生产快照一致，并用 `try/finally` 兜底回收实例。

## 计数与结论
- 遗留开放问题：P0=0，P1=0，P2=0（上一轮 P1-1..3、P2-1..3 全部闭合）。
- 新发现问题：P0=0，P1=3（N-P1-1..3），P2=3（N-P2-1..3）。
- 本次实跑证据 `g7-6-r06.json` 的 `fd_g7_verdict=FAIL` 与总 `verdict=FAIL` 经按 R0.6 文本重算无误；但 runner 其它输入分支仍存在上述 3 个可误判 PASS 的 P1 缺陷，故整体结论为 `CHANGES_REQUIRED`。
- 合计：P0=0 P1=3 P2=3。
