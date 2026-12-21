# 3.5.36 无人值守交付 R0.8 最终结论

结论：**CANDIDATE_READY**（R0.8 全部门禁与 G7 实机验收完成；仅代表本地候选与隔离 staging，不代表生产部署/生产全量验证）

- 任务书 R0.8：docs/3.5.36-unattended-delivery-R0.8.md，SHA-256 23d73326f9858abee84e1deefb4dbe87119696e7e8d77eb7911a20b9e591a960；R0.7 原稿 SHA 不变。
- 候选代码提交：c006448459e07c20e4332d98cbba8fbbee5cb7f9（P4a 631de32、P4b f15df56 保留在 3.5.36）；后续仅 docs/evidence 提交。
- G4：gofmt/vet/build/full-test/race-all RC=0；`g4/r08-clean2` 整门串行无并发重跑全绿（targeted-repeat RC=0 duration=4759s，G4_CLEAN2_RC=0）。r08 与 r08-clean 两次并发负载下的 targeted 失败（g5_acceptance_test.go:604）如实归档，隔离单测 -count=20 20/20 PASS；判定为并发负载偶发，不改判据、不改断言（见 `g4/r08-clean/diagnosis-note.md`）。
- G5：6/6 PASS，RC=0（g5/r08/g5-all.log）。
- G6：A/A base/cand PASS、诊断预算 3/3 PASS、正式 9/9 PASS（g6/r08/PERFORMANCE.md、summary.json）；仅本地 benchmark，不宣称提速。
- G7：**整体 PASS**（隔离 staging，非生产）。
  - G7-1 源池矩阵 v2：n=96，重定向链/range_cap_db/preferred_db 齐全，redaction 干净（g7/G7-1-matrix-v2.md、source-matrix-v2.jsonl）。
  - G7-2 真实接管：g7b on3 一次、g7c attempt-1 一次、block2 三轮 on 均观测 `后台交接接管 source=dockerproxy.cool`（g7/switch-on-timeline.jsonl、speed-pairs.jsonl）。
  - G7-3 off 对照：off 539.146s / baseline 188.651s，均 200/29795825 B/SHA 一致/零接管（g7/G7-3-off-comparison.md）。
  - G7-4 配置路径：nokey 默认 false → PUT 200 → 回读 true → 落盘 → 重启回读 true（g7/G7-4-config-path.md）。
  - G7-5 拒绝分类：真实源 OBSERVED 各类 + digest 不匹配类 NOT_OBSERVED 引用 G5 fixture（g7/G7-5-rejection-classes.md）。
  - G7-6 D-7 资源：191,418,254 B 全量 SHA 一致，VmHWM 峰值 37.2MB ≤64MiB，fd delta 1 ≤2（g7/G7-6-d7-resources.md）。
  - G7-7 生产隔离：staging 进程 fd/mountinfo 零生产路径引用，生产容器 3.5.35 未重启（g7/G7-7-isolation.md、isolation-proof.txt）。
  - G7-8 实际提速：block2 amendment-2 三对有效（pair5 18.888s vs 233.111s、pair6 22.622s vs 56.020s、pair7 20.267s vs 213.343s），median 提速 90.5% ≥10%，无单轮劣化 >5%，三轮 on 均真实接管（g7/speed-pairs.jsonl）。block1 pairs1-3 无效已如实保留。
- 外部授权边界：未 push/tag/Release/镜像发布/合并 main；未部署/重启/写生产 DB/配置/密钥/DNS/真实源配置；生产仍 ghcr.io/zggnh12345/mirror-lens:3.5.35。
- 边界声明：G7 全部结果仅代表隔离 staging；生产默认开启后的真实生产行为仍不在本次验证范围；本结论不构成生产部署授权。
