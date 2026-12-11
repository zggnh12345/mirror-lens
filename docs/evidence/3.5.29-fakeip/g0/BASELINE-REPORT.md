# G0 基线测试与源码初查收口

代码基线：ee9afa9964e02e76f716dbf246ea2d5b907ba60f；candidate工作树实测干净。
工具链：Go 1.27.3 linux/amd64，已有本地toolchain；gcc可用。未修改候选源码/配置/分支/提交/生产环境。

## 真实运行结果

后台session proc_634b2091a06e已由运行时回报正常完成，exit0，BASELINE_BATCH_COMPLETE。
各原始日志均记录独立EXIT_CODE=0：environment、format、diff、build、vet、test、race。
format.log第3行HEAD后直接到第4行EXIT_CODE，无文件列表，故gofmt格式门PASS，不只靠退出码。
全仓test与race每包结果在test.log/race.log；race最终完成时间2026-12-10T15:30:57+08:00。
日志字节SHA256、完整性、独立退出码见baseline-results.json和SHA256SUMS；collect-baseline.py可机械复算。

旧wrapper的run内return使单日志之后的索引写入不可达，exit-codes.tsv缺失不是测试未运行或失败；原日志保存时间与EXIT_CODE。已修wrapper为子shell，未覆盖或伪造原运行结果，未无故重跑长测试。

## 当前事实和设计映射

source-inventory.txt实际收集62行生产匹配（含注释），不是62个独立问题或入口；G2按真实调用关系去重，不以该数字宣称全范围已验收。
- SafeHTTP与Store各自有两个FakeIP CIDR字面量，G2需统一ClassifyIP/IsFakeIP。
- 生产Gateway尚无Resolver/Canary/授权Dial，属于本轮新实现，不将守卫测试绿当功能已有。
- Probe/Pin API/SafeHTTP仍有DefaultResolver，各自隔离，不全仓替换。
- AddSource/Add/Batch/Replace/Merge/迁移已有CheckEndpointAdmission，必须保留事务与身份语义。
- 上报点横跨gateway.go/midparallel/parallel/registry/registryrace/stream/unifiedwire，需逐路径保留本地出站typed error，避免bool化后惩罚源；精确行号见清单。

## 未关闭门禁

本报告仅关闭基线命令执行与初查，不单独宣布G0所有调用链设计冻结：详细生产装配、字段所有权和测试映射在R2及后续实现台账补齐。G1两独立Reviewer复审运行中，未PASS；G2未启动。
RELEASE_READY=false。真实网络拦截E3、容器候选构建、性能与新功能全量验收均未执行。
