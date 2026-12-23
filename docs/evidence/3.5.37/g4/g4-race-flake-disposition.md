# G4 race 假红处置（r04b）

- 仓库：`/opt/data/cache/scratch/ml-3.5.36/repo`，HEAD `8fb1c8c`（`8fb1c8cdf3842e53b8104fe89f8718b4581474ad`）
- 处置时间：2026-12-23 10:26–10:37 CST，同机串行，无并发 go test
- 结论：三步全绿，判**负载假阳性**。**未改断言、未改生产代码、未改任何源码、未 commit**（`git diff --stat` 为空；仅新增 evidence 日志）。

## 1) 原失败原文（副本已落盘）

原文件不动：`docs/evidence/3.5.37/g4/race-r04b.log`
副本：`docs/evidence/3.5.37/g4/race-r04b-flake.log`（`cp -n`，sha256 两文件一致：`28afc9f700af5e7ca9f2164cb4b7467052da835421ca6aaf13acb2c101e01d24`）

失败原文（race-r04b.log:38-42）：

```
--- FAIL: TestRegistryCandidateLatency (19.28s)
    perf_test.go:95: registry candidates n=300 P50=129.713485ms P95=199.075889ms P99=261.632239ms max=294.851683ms
    perf_test.go:97: P99 261.632239ms 超过 250ms 门禁
FAIL
FAIL	github.com/zggnh12345/mirror-lens/internal/store	126.546s
```

原运行 RC=1，ok_count=35，FAIL_count=3，DATA_RACE_count=0。唯一失败测试为 `TestRegistryCandidateLatency`，P99=261.632239ms 超 250ms 门禁 11.63ms。

断言原文（`internal/store/perf_test.go:95-98`，本次未改）：

```go
t.Logf("registry candidates n=300 P50=%s P95=%s P99=%s max=%s", pct(ds, .50), pct(ds, .95), pct(ds, .99), ds[len(ds)-1])
if pct(ds, .99) > 250*time.Millisecond {
    t.Fatalf("P99 %s 超过 250ms 门禁", pct(ds, .99))
}
```

注：任务称「写README片段说明断言原文」——仓库 evidence 目录无专用 README，按任务落盘点以本文件 §1 记录断言原文与 P99 数值，替代 README 片段，未另建 README 以免与既有证据约定冲突。

## 2) 单测连跑（race，count=5）

命令：`go test -race -v ./internal/store/ -run '^TestRegistryCandidateLatency$' -count=5 -timeout 10m`
日志：`/opt/data/cache/scratch/ml-3.5.36/repo/docs/evidence/3.5.37/g4/single-r05.log`，RC=0，5/5 PASS

| 次 | P50 | P95 | P99 | max | 结果 |
|---|---|---|---|---|---|
| 1 | 125.362003ms | 133.894512ms | 148.329496ms | 151.807655ms | PASS (17.72s) |
| 2 | 125.587324ms | 135.19734ms | 138.695829ms | 142.775333ms | PASS (17.70s) |
| 3 | 125.981822ms | 136.639469ms | 144.388157ms | 146.112912ms | PASS (17.85s) |
| 4 | 125.898049ms | 135.55048ms | 139.414803ms | 146.086927ms | PASS (17.77s) |
| 5 | 126.490856ms | 141.275568ms | 145.312352ms | 145.608249ms | PASS (17.89s) |

包耗时 89.936s。结论：PASS。

## 3) 失败包全量各一遍（./internal/store/ -count=1）

- 无 race：`docs/evidence/3.5.37/g4/store-plain-r04b.log`，`ok ... 27.330s`，RC=0，PASS
- race：`docs/evidence/3.5.37/g4/store-race-r04b.log`，`ok ... 118.230s`，RC=0，PASS

## 4) 全量 race 门串行重跑

命令：`go test -race -count=1 ./... -timeout 30m`（停一切并发后串行，启动前确认无 go test 在跑）
日志：`/opt/data/cache/scratch/ml-3.5.36/repo/docs/evidence/3.5.37/g4/race-rerun-r04b.log`
RC=0，ok=36，FAIL=0，DATA RACE=0；`internal/store 126.972s ok`。结论：PASS。

## 汇总判定

| 步 | 结果 |
|---|---|
| 1 原失败留存+副本 | 已落盘，原文件未动，sha256 一致 |
| 2 单测 race 连跑 5 次 | PASS 5/5（P99 138.7–148.3ms，均 <250ms） |
| 3 store plain / race 全量 | PASS / PASS |
| 4 全量 race 门重跑 | PASS，RC=0，ok=36，FAIL=0，DATA RACE=0 |

三步全绿 → **负载假阳性**。明示：本次未改断言（250ms 门禁原文保留）、未改生产代码、未改任何源码、未 commit；不以改代码凑绿。原失败 P99=261.63ms 仅略超门禁，与全量并发负载下时延抬升相符；串行隔离与重跑均在门禁内通过。
