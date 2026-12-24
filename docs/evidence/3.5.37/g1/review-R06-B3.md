VERDICT=PASS
审查范围: B终线短回线只读核查（未读A线报告；未改仓库/scratch脚本或证据，未提交，未起进程，未联网；仅落盘本报告）
runner: `/opt/data/cache/scratch/g7-r05-run/g7r05.py`；正式文本: `/opt/data/cache/scratch/ml-3.5.36/repo/docs/3.5.37-unattended-delivery-taskbook-R0.6.md`；证据: `/opt/data/cache/scratch/g7-r05-run/evidence/g7-6-r06.json`

## 身份实测
- HEAD=`b788e0248dd88a01e56ee682bdddc1a45b2926a8`（git rev-parse 与 JSON:1 一致）
- R0.6.md sha256=`4408dae0f906e3a85cce1c414bac609b0eddd14f0de36873aa3f062e925a95b5`，blob=`876a919ca02d3d86eb249f827e098fa2d0105efe`，与委托值一致
- runner sha256=`8991d59621dfe93ac88f8400162d835b6b81c368d466e830ae3e9eb0d3ceb9b2`，blob=`8056974badc2178601305a63f1171a01c6538ded`

## 逐项表
| 项 | 结论 | 回源（文件:行号 / JSON字段） |
|---|---|---|
| A1 RSS超限不再错误PASS | 闭合 | `g7r05.py:599-600` rss_delta缺失→rss_ok=False、超65536→False；`:607-612` 总verdict三元：fd≠PASS原样、fd=PASS且非rss_ok→FAIL、其余PASS；`g76_decide:505-507` 测量无效先于fd_pass给INCONCLUSIVE。反例 fd=PASS,rss_ok=False 现得FAIL |
| A2 socket 120s终点独立强制 | 闭合 | `g7r05.py:499` sock_end_ok、`:497` ns_end_ok；`:506` fd_pass=c1∧ns_end∧sock_end∧c2，两类终点均独立成员，与R0.6:353/431「任一类120s终点>地板+2记FAIL」一致 |
| A3 场景失败/退出/残缺fail-closed | 闭合 | `:601` dl_ok(http200∧sha∧bytes==SIZE:26)；`:602` proc_alive_all=全样本alive∧counts无error∧before无error（fd_classify:482-483保留error、残缺计0不再冒充）；`:541-543` floor任一点error→stable=False；`:505,507` dl_ok/alive/error/stop/prod_same/floor_stable/quiet_ok任一假→INCONCLUSIVE，不得PASS |
| A4 「此前」收紧s30/s60 | 闭合 | `g7r05.py:500-501` reached仅(s30,s60)，注释明示严于末两点(90/120)之前，排除s90 |
| A5 floor实际offset_s | 闭合 | `g7r05.py:538-539` 每点记录round(now-t0f,3)实际offset_s；JSON floor.series offset_s=0,15,…,180，相邻间隔实测全15.0≤15s，末点180.0覆盖≥180s窗 |
| A6 stop返回值/生产快照/回收 | 闭合 | `g7r05.py:545-546,593-594` 两实例try/finally中floor_stop_ok/load_stop_ok=bool(stop())；`:596-597` prod_after快照+prod_same比较；两者纳入:505 measure_bad |
| B1 quiet严格递增60..360步15 | 闭合 | `g7r05.py:557` offsets_q=[60+15j,21点]，:559-563 按绝对目标时刻睡后记实际off；JSON quiet_series off=60.001,75,90,105,120,135严格递增、间隔≈15s |
| B2 quiet相等带≥60门 | 闭合 | `g7r05.py:564` prev_q非空∧(now-t_start)≥60∧socket==prev_q才quiet_ok=True（首点60.0s、次点75s） |
| B3 未quiet→INCONCLUSIVE | 闭合 | 循环走满360s未相等则quiet_ok保持False(:556-567)，经:603传入g76_decide:505→INCONCLUSIVE |
| B4 make_config三项86400仅fixture | 闭合 | `g7r05.py:79,81` interval_sec/host_probe_interval_sec/host_probe_scan_sec=86400；唯一调用:107 Inst staging配置。实物g76-loaded config.yaml:30,37,38三项86400。R0.6:353「probe.interval_sec/host_probe_interval_sec/host_probe_scan_sec置86400」、:431「fixture探针周期86400s，生产默认不变」与代码一致 |
| C 地板稳定重放 | 一致 | JSON floor.last socket=1/non_socket=10，末2及末3点逐类全等、stable=true；floor_lim_socket=3、floor_lim_ns=12 |
| C quiet重放 | 一致 | quiet_series 31,18,12,11,1,1：120s与135s两点相等且≥60，quiet_ok=true、quiet_wait_s=135.0 |
| C before重放 | 一致 | before socket=1/non_socket=10，与地板last逐类相等 |
| C 轨迹/c1/c2重放 | 一致 | 2s:6/10→c1(10≤10+2)=true、sock_at2(6≤3)=false；30s:6、60s:1→reached(30/60)=true；90s:1=120s:1且≤3→strict_flat=true；c2_ok=true（经reached@30/60+90/120相等路径） |
| C 120s终点重放 | 一致 | socket_end120(1≤3)=true、ns_end120(10≤12)=true |
| C RSS重放 | 一致 | rss_delta_kib=1356≤65536→rss_ok=true（JSON仅存delta字段，无before/after HWM原值字段可另核） |
| C 总判定重放 | 一致 | components_ok七项全true→measure_bad=false；fd_pass=true→fd_g7_verdict=PASS；fd=PASS∧rss_ok→verdict=PASS，与JSON:519,542一致。另各点non_socket=子类和、total=socket+non_socket逐点自洽，prod_before=prod_after，dl http200/bytes29795825=SIZE/sha_ok=true |

## P0/P1/P2
- P0=0
- P1=0（B2遗留N-P1-1/N-P1-2/N-P1-3全部闭合）
- P2=0（B2新增N-P2-1/N-P2-2/N-P2-3全部闭合）
- 合计 P0=0 P1=0 P2=0
