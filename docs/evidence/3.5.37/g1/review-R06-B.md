VERDICT=CHANGES_REQUIRED
审查对象: docs/3.5.37-unattended-delivery-taskbook-R0.6.md (B线=可实现性与数据核验, 只读独立审查, 未读A线报告)
身份复算: HEAD=6a03cdbf19bf1927520f6ad412ba2e9909d49a43 (实测一致); R0.6 sha256sum=74b12f21687faa24a00990adfe569a26f3fdbfc6d20d2d97ef29be03e3aef3a7 与委托值一致; git hash-object=33e021bfea7f23b179bd9c91502e135a58853705 与委托值一致; R0.5 sha256sum=4ca3a50c8f34cf1fd85656894520d487694f570dac6f1ecf3d3e5c9ef5dbd721 一致 (R0.6.md:3)

## 逐项核验表

| # | 项 | 结论 | 数值/证据 (文件:行号或JSON字段) |
|---|---|---|---|
| 1 | G7双条件可否被现有staging脚本真实执行 | 不可直接执行 (P1-1,P1-2) |resource7.py:52-61 仅总量fd_list+2s单点,fd_pass=abs(fd_after_vs)<=2,无分类/地板/轨迹; g7r05.py:443-504(phase_g76)同为总量2s,498-500旧±2判; fdrow.py:6-28有分类但64-73轨迹仅总量(len listdir),84的socket_recovered用traj总量比地板总量而非socket分项,82-83非socket只查n_file而非file+pipe+anon+dev之和; §7.3表(R0.6.md:353)要求轨迹逐fd分类,fdrow未达 |
| 1a | 分类枚举覆盖/proc fd全部类型 | 基本覆盖 | fdrow.py:14-23 socket:/pipe:/anon_inode:/dev/五类,else归file,total=五类和(26-28); 实测地板11=1+7+0+2+1(fd-row-recheck.json:24-29); 缺陷:readlink失败continue(fdrow.py:12-13)静默丢弃,竞态下total可低估 |
| 1b | 采样间隔与地板触发 | 文本与脚本各有缺口(P1-3,P2-2) | 文本(R0.6.md:353)地板≥180s窗内末两≤15s点相等; fdrow.py:41-47为12×15s=180s,stable仅判总量series[-1]==[-2]而非逐类相等,且49行未用stable门控(不稳定亦采地板); fdrow.py:64 t0在+2s之后重置,traj at_s=120实为结束后约122s |
| 2 | 地板值回放 | 满足 | 地板total=11,socket1/文件7/pipe0/anon2/dev1(fd-row-recheck.json:24-29); series末四点11,11,11,11(:8-21) |
| 2 | 2s非socket基线差 | 满足(聚合与逐类均Δ0) | before非socket=7+0+2+1=10(:43-46),after2=7+0+2+1=10(:66-69),Δ0≤+2; verdict_inputs.file_delta_2s=0(:108) (仅file口径,聚合需自算,结果同) |
| 2 | socket 2s值 | 超地板+2,走回收路径 | before socket=37(:42),after2 socket=72(:65)>地板socket1+2=3 |
| 2 | 30/60/90/120s轨迹 | 总量满足,逐类NOT_VERIFIED | traj总量30s=73,60s=11,90s=11,120s=11(:74-87); fdrow.py:70轨迹只记总量,60/90s无分类计数→socket/非socket逐类轨迹无法回放,标NOT_VERIFIED |
| 2 | 末两采样不再下降 | 总量满足 | 90s=11→120s=11(fd-row-recheck.json:83,87)相等不下降; 逐类NOT_VERIFIED(同上) |
| 2 | 120s终点分项 | 满足 | end120=socket1/文件7/pipe0/anon2/dev1/total11(:91-96)与地板逐项相同(:24-29); file_list同(:before_file_list/end_file_list,7文件) |
| 3 | 47→80 Δ+33 | 准确 | g7-6-resource.json fd_before=47(:19),fd_after=80(:21),fd_after_vs_before/baseline=33(:395-396) |
| 3 | RSS +6.08 MiB | 准确 | g7-6-resource.json:393 rss_delta_mib=6.08; 复算(34740-28516)/1024=6.078→6.08(:18-20) |
| 3 | 91→79→61→14→14轨迹 | 准确 | fd-trace.json fd_idle=48(:8),fd=91@2s(:18),79@15s(:64),61@45s(:110),14@90s(:156),14@150s(:161); R0.6.md:4引用一致 |
| 3 | 四轮Δ值 | 部分核实,round2/3=NOT_VERIFIED | R0.6.md:4仅明列round1 Δ+9与g4 Δ−18: round1 fd_before74→fd_after83(round1-empty-db/runtime-d7.txt:10-11)✓; g4 fd_delta_after1=-18(round4-slow-target/resource.json:658)✓; round2/round3的Δ未在R0.6.md:4给出数值,亦未在本次限定证据(fd-row-recheck/fd-trace/g7-6)内,标NOT_VERIFIED |
| 3 | pin.go:239,250与safehttp.go:46 | 准确 | 实测HEAD pin.go:239 IdleConnTimeout=90s,pin.go:250同,MaxIdleConnsPerHost=8在238/249; safehttp.go:46 IdleConnTimeout=60s,:47 MaxIdleConnsPerHost=8 |
| 3 | fd-row分项轨迹引用(R0.6.md:4) | 准确 | 地板11分项、2s非socketΔ0、socket37→72、30=73→120=11、终点与地板相同均见第2项行号 |
| 4a | socket回收抵消文件增长逃逸 | 文本不成立/脚本实现成立 | 文本双端分类(2s非socket单独判+任一类120s终点回地板,R0.6.md:353)可堵持续增长; 但fdrow.py:70中间轨迹仅总量,30-90s内文件+5/socket-5式抵消在轨迹层不可见,仅2s/120s两端可检→瞬时增长后回落者逃逸(P1-2) |
| 4b | 地板本身含残留连接 | 条件性成立 | 地板socket=1(fd-row-recheck.json:24)仅有计数无端点清单,无法证为listener而非残留(NOT_VERIFIED); 文本仅要求末两点总量相等,15s间距下探针周期间隙的平台可误判,地板被抬高k则门槛地板+2同步放宽k; ≥180s窗>90s超时(fdrow series峰75→11)部分缓解但非证明 |
| 4c | 采样错过峰值后下降假象 | 部分成立 | 30s间隔(fdrow.py:65)可漏60/90s超时边界附近的瞬时峰/谷,轨迹"回收时刻"可被采样相位左右; 但持续泄漏由120s逐类终点兜底,仅短暂churn型泄漏逃逸,风险低于4a |
| 5 | 与G5行/RSS行边界 | 清晰 | G5行逐字不变:合计回基线±2、2s单点(R0.6.md:352),§7.1:310明示G5行不变、G7双条件仅G7; RSS行不变≤64MiB(:354),§9.2-6:431只引用不另立数值,goroutine仅G5(:351,431); G7双条件不回灌G5单点合计 |

## P0/P1/P2问题清单

### P0 (0条)
- 无。哈希实测与委托值全等; §3所列数值引用逐项存在且准确(round2/3 Δ除外,见P2-3)。

### P1 (3条)
- P1-1 现行runner不能执行新G7行: resource7.py:60与g7r05.py:498-500仍是旧总量2s±2判,无分类/地板/120s轨迹; fdrow.py为独立临时脚本未接入§9.2-6的phase_g76/resource7流程。复核依据:resource7.py:52-61,g7r05.py:461-504,R0.6.md:353,431。须将fdrow逻辑(修正后)合入正式G7-6 runner并以其字段判§7.3 G7行。
- P1-2 轨迹取总量+派生字段口径错位: fdrow.py:70轨迹仅len(listdir); :84 socket_recovered判定用总量11≤13而非socket分项1≤3(巧合同为真); :82-83非socket只比n_file。30-90s逐类轨迹NOT_VERIFIED,文本"任一类"轨迹判无法按现证据复核。复核依据:fdrow.py:64-85,fd-row-recheck.json:72-110,R0.6.md:353。须轨迹点逐点classify并以socket分项、非socket聚合(文件+pipe+anon+dev)分别判。
- P1-3 地板触发条件未闭合: 文本要求"末两≤15s点相等时的分类计数"(R0.6.md:3,353),脚本仅总量相等(fdrow.py:47)且相等不成立时无FAIL/INCONCLUSIVE处置、仍采地板(48-49); 总量相等掩盖分项互换(socket+1/文件-1)。复核依据:fdrow.py:41-49,R0.6.md:353。须逐类相等+不稳定即不可判地板的明文。

### P2 (3条)
- P2-1 ±2与≤基线+2不一致: R0.6.md:4称非socket"维持±2单独判",§7.3表:353为单侧"≤请求前基线+2",fdrow.py:83用abs≤2。负向大Δ(基线文件关闭)下三者判定不同,须统一。
- P2-2 轨迹计时偏移: fdrow.py:61-64在已sleep(2)+分类后才置t0,at_s=120实测点在结束后约122s,超出文本"≤120s"(:353); 30/60/90点同偏+2s。
- P2-3 交叉引用缺口: R0.6.md:4称"G7四轮…均为同型字面FAIL"但文本内仅round1(74→83,runtime-d7.txt:10-11)与round4(Δ-18,resource.json:658)给了Δ值,round2/round3 Δ在本线证据范围内NOT_VERIFIED; 另fdrow.py:12-13 readlink失败静默丢计数、地板socket=1无端点清单(4b)未在文本中登记为限制。

计: P0=0 P1=3 P2=3
