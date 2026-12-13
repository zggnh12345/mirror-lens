# G6 正式性能对照判定标准 r3

## 版本与适用范围

- 本轮运行前冻结；数值门槛逐项沿用 `ml3530-g6f/CRITERIA-r2.md`，不得根据结果移动。
- r1 因恢复 meta 键形态错误作废；r2 保留为性能失败证据。r3 纠正执行方式描述、落实原规定 getrusage 与 120 秒总请求期限、修正原始吞吐字段；不将 r2 改判 PASS。
- 基线：`/opt/data/cache/scratch/ml3529`，HEAD `1ee450b69646d431ca5576302d59941d8a7ca963`。
- 候选：`/opt/data/cache/scratch/ml3530-g6opt/candidate`；运行记录绑定全部 Go/mod/sum 内容摘要和二进制摘要。
- 两树使用同一 server 源码，`go build -overlay` 注入独立程序；`net.Listen` + `http.Server` 监听真实 TCP；Python http.client 流式读取，非 ResponseRecorder。
- 上游维持 r2 的相同确定性稀疏对象；冷缓存指网关逻辑冷缓存，不声称驱逐操作系统页缓存或物理磁盘冷态。
- 运行过程中不并行执行构建、测试、race；记录运行前后及各 cell 的进程/负载快照。两树请求逐 cell 交替顺序，不能同时压测。

## 矩阵及计量

- 对象：31B 补充项 C=1；8MiB、64MiB、256MiB，各 C=1/3/8。
- 每 cell 24 个正式样本：C1=24 bursts，C3=8 bursts，C8=3 bursts；每 cell 一个预热 burst 丢弃；两树各240个正式样本。
- burst 内每 worker 不同 digest/key；同 key 合并另做功能验证，不混入性能统计。
- 每 burst 清网关 DB 索引、完整 blobs、legacy partial、tmp、恢复内容；稳定 .lock-* 保留。清理后必须实际验证为空，无活跃 handler/锁 FD。
- 客户端单调时钟分别记录响应头、首正文、客户端正文 EOF；另记录 handler 返回。单请求总期限 120 秒，非只设置每次 socket read 超时。
- 每样本 200、长度与 SHA256 完全正确，上游实际发送字节恰好等于对象大小，无错误。若保留恢复 meta，Have=total 且 prefix_sha256=完整 digest；不保留 meta 的已完成对象必须存在正确的完整缓存索引与等长 blob 文件。该替代是 r2 原文“若留下恢复 meta”的落实，不允许以丢恢复能力绕过校验。
- CPU 使用被测服务端 `getrusage(RUSAGE_SELF)` 的用户+系统微秒差；IO 使用 /proc/PID/io；每 burst 记录资源差值，并按请求均分。
- 吞吐使用每 cell 总正文字节 / 各 burst 实际墙钟之和；按 burst 去重，不能重复累加共享字段。
- RSS记录 VmRSS/VmHWM；正式结束等待5秒后记录回落。锁FD只匹配恢复锁文件路径，排除HTTP连接池；记录 active/session 相关实际状态。
- 分位统一 nearest-rank：p50=排序后ceil(0.5*n)-1，p95同理；max单列。CPU资源用同一分位口径。预热不混入，SKIP不能计PASS。

## 必须全部满足的原数值门槛

1. 正确性100%，无失败、无120秒超时；长度、SHA、上游字节、保留meta全部匹配。
2. 读放大：每对象候选 rchar/请求 ≤ 1.30×基线+8MiB；候选256/64MiB读量比≤5.0。
3. C1延迟：每对象 client_last p50≤2.00×基线p50+100ms；256/64MiB延迟比≤5.0；body_first p50≤基线+15ms；client_last p95≤2.50×基线p95+200ms。最大值必须报告；max>5×本cell p50必须单列解释。
4. C1/3/8：全部正确无超时；client_last p50≤2.50×同并发基线p50+200ms；吞吐≥0.60×同并发基线；每级结束恢复锁FD=0，含31B。
5. 资源：CPU/请求≤3.50×基线+5ms（相同大小下等价CPU/字节）；末尾5秒 VmRSS≤1.50×各自跑前VmRSS+64MiB。VmHWM只报告。不得把已消除O(n²)当作性能恢复。
6. 31B补充项：body_first p50≤基线+15ms；client_last p50≤2.00×基线+50ms；正确性100%。

任一硬门槛失败即G6 FAIL。性能不加race；最终候选全仓race独立串行执行。FAIL只作归因继续修复，不能移动数值门槛、偷偷关闭恢复/校验/fsync、覆盖历史失败。PASS后才新建版本化证据包；本轮不commit/push/tag/部署。

## v4 工具纠错附录（原 r3 正文逐字保留）

- 原第3项标题“C1延迟”约束 body_first 的适用范围：仅 C1（含31B补充项）；旧分析器无条件扩到 C3/C8 属工具错误，不是新增门槛。所有原数值、样本数、fixtures、客户端吞吐定义均保持原文；C3/C8仍完整报告 body_first，不对此另加硬门槛。
- 冻结标准、客户端、服务端、上游、当前分析器、当前 runner、身份模块、binary、构建清单原字节及 Go/mod/sum code identity；逐一重算核对，不接受历史 hash 白名单。原路径仅是历史说明，新入口要求 CLI 显式指定 base/cand 树、bin、Go、输出位置。
- 冷态清点增加 tmp 及恢复命名空间全部非稳定 lock 内容（含非 json 文件、目录、symlink）；枚举/删除/DB错误均 fail closed。恢复元信息按 CacheKey/host/repo/digest 的 UTF-8 字节数加8字节 big-endian长度前缀重算 SHA256，同时绑定实际请求身份；最终lock=-1或任何非零值均失败。
- 正式重复测量运行前预声明固定两轮；每轮完整原矩阵，每树各240个正式样本，预热独立丢弃且另存记录。支持 burst 级交错 AB/BA，第二轮反转先手；仅变更执行顺序，不变更门槛或样本。任一轮失败（含缺失/中止/身份不符）即整体 FAIL，不允许挑绿或补跑替代失败轮。
- 新分析器只读输入，必须以 --output 指定输入目录外的新报告；已有报告或运行目录拒绝覆盖。历史 r3/r7 原始数据及 analysis 不改写；重算历史数据不补造 v4 采集身份，也不使旧证据自动升级为正式通过。

### v4 独立复核后的证据收紧（正式运行前冻结）

- 正式单轮判定无条件要求完整 campaign、执行记录、独立预热、结束身份与可确认的进程退出；缺失证据只能得到 FAIL。报告绑定 round_id、campaign_sha256 和完整冻结身份，整体汇总仅接受同一身份、同一 campaign 的唯一第1轮与第2轮，不能提交同一轮两次。
- sample、final、预热逐行绑定所属树；burst 必须精确覆盖该 cell 的声明索引，sample=burst×并发+worker，并与执行记录逐组对应。缺失/非法类型、非有限数值、未知恢复状态、枚举错误均不允许作为成功数据。
- 完整缓存替代校验同时核对实际请求的 CacheKey、SHA、大小、文件长度与条目唯一性，不允许错误 Key 或折叠重复条目后通过。正文长度、客户端 SHA、实际上游字节校验保持原样。
- RSS 记录实际 /proc 读取前后时间，两者均须在共享结束锚点后的5.0–5.2秒内；控制端清点移到读取之后，不把请求发起时刻伪装成读取时刻。RSS/HWM/跑前RSS 必须是正整数，清点错误须保存且为空。
- 原文“CPU资源用同一分位口径”落实为 burst CPU 按并发均分到请求后，以24个正式请求计算 nearest-rank p50、p95、max；p50、p95分别比较相应基线的3.50倍+5ms，max只报告。同时保留旧工具的CPU均值门，不删除原守卫、不降低任何数值。
- 两轮汇总除相互一致外，还必须等于执行器实际冻结的身份与实际 campaign 字节摘要；调用方不得以报告自带值充当预期值。两树 final 的 ended_ns 必须共同等于控制器记录的 formal_ended_ns，不能各自平移时间轴。启动就绪行的总期限覆盖首字节至完整换行，不因输出半行而无限等待。这些证据收紧不改变采集热路径或任何性能数值。

