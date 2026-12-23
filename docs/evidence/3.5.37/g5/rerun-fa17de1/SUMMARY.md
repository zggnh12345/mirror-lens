# G5 功能并发验收重跑（R0.5 / 候选 fa17de1）

- 候选 HEAD：`fa17de1bafed8d301ed44e14a1cca98cf72d6746`
- 任务书：R0.5 SHA-256 `4ca3a50c8f34cf1fd85656894520d487694f570dac6f1ecf3d3e5c9ef5dbd721`
- 批次：具名 24 项 + §7.4 HTTP/2 与 tailHold + 单恢复/SHA owner 2 项 + 段存储故障 3 项 + 真实 TCP 2 项 + G5Runtime 5 项 + R0.5 §7.4 附加回归 6 项（TestFrontier*）= 43 项（gateway）+ T24 cache 1 项。
- 结果：`g5-named.log` RC=0，43/43 顶层 PASS，0 FAIL（28.947s）；`g5-race.log` RC=0，43/43 PASS，0 FAIL，DATA_RACE_COUNT=0（43.308s）；`g5-t24.log` RC=0；`g5-race-t24.log` RC=0。
- 判定：机制结果 = PASS；实际提速结果 = NOT_DEMONSTRATED（G5 本地受控 fixture，不作真实提速结论；真实上游见 G7）。
