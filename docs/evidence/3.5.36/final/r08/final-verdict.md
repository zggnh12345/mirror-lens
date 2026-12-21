# 3.5.36 无人值守交付 R0.8 最终结论

结论：**NOT CANDIDATE_READY**（存在 G4 首次门禁失败与 G7 未触发/提速未证明；不得宣称生产全量验证）

- 任务书 R0.8：docs/3.5.36-unattended-delivery-R0.8.md，SHA-256 23d73326f9858abee84e1deefb4dbe87119696e7e8d77eb7911a20b9e591a960；R0.7 原稿 SHA 不变。
- 候选代码提交：c006448459e07c20e4332d98cbba8fbbee5cb7f9（P4a 631de32、P4b f15df56 保留在 3.5.36）；当前 HEAD 554f1783ff0deca79e71264cb24af479e1ab8d3b（后续仅 docs/evidence 提交）。
- G4：gofmt/vet/build/full-test/race-all RC=0；定向重复首跑 RC=1（TestG5Runtime185MiBFourConcurrent 偶发 recovery artifacts left: parts=1 metas=1），gateway 包 -count=20 复跑 PASS；switch-config 脚本断言正则缺陷已记录，未改脚本。G4 首跑失败如实保留。
- G5：6/6 PASS，RC=0（g5/r08/g5-all.log）。
- G6：A/A base/cand PASS、诊断预算 3/3 PASS、正式 9/9 PASS（g6/r08/PERFORMANCE.md、summary.json）；仅本地 benchmark，不宣称提速。
- G7：源池矩阵 96 源与 staging 真实 HTTP 实测已归档；后续受控真实子集观测到一次 `后台交接接管 source=dockerproxy.cool`（见 `g7/handover-on3.log`），G7-2 由 NOT_TRIGGERED 更新为单次触发；但 G7-8 的 N=3 配对因真实源波动未形成有效证据，仍为 **NOT_DEMONSTRATED**，G7-evidence 未全 PASS。
- 外部授权边界：未 push/tag/Release/镜像发布/合并 main；未部署/重启/写生产 DB/配置/密钥/DNS/真实源配置；生产仍 ghcr.io/zggnh12345/mirror-lens:3.5.35。
