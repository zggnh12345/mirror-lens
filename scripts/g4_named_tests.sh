#!/bin/sh
# g4_named_tests.sh — §8 测试矩阵核验：-list 落位检查 + R 集 -count=20 -v 实跑。
# 用法: g4_named_tests.sh [OUTDIR]
set -eu
OUT=${1:-/opt/data/cache/scratch/ml3530-g6slots/g4-ms}
cd "$(dirname "$0")/.."
export PATH=/opt/data/cache/scratch/toolchain/go/bin:$PATH
export GOTOOLCHAIN=local GOPATH=/opt/data/cache/scratch/g0-gopath \
  GOCACHE=/opt/data/cache/scratch/g0-gocache \
  GOMODCACHE=/opt/data/cache/scratch/g0-gomodcache \
  TMPDIR=/tmp GOFLAGS=-buildvcs=false CGO_ENABLED=1
mkdir -p "$OUT"

if go test -list '^TestR(0[1-9]|1[0-9]|2[0-4])' ./internal/gateway ./internal/cache \
  > "$OUT/named-list.log" 2>&1; then LIST_RC=0; else LIST_RC=$?; fi
echo "LIST_RC=$LIST_RC"

if go test -run '^TestR(0[1-9]|1[0-9]|2[0-4])' -count=20 -v ./internal/gateway \
  > "$OUT/named-count20-gateway.log" 2>&1; then G=0; else G=$?; fi
if go test -run '^(TestRecoveryLocks|TestRecoveryCheckpointCrashPoints|TestRecoverySweep|TestRecoveryLoad|TestRecoveryMetaSizeBoundV2)' \
  -count=20 -v ./internal/cache > "$OUT/named-count20-cache.log" 2>&1; then C=0; else C=$?; fi
# R7 增量回归：进度点阈值（Byte/Time）、热路径无屏障、丢尾回退续传、短 EOF 最终 checkpoint。
# 不用 $ 锚点，才能匹配带后缀的 TestColdRecoveryProgressPointAt{Byte,Time}Threshold。
if go test -run '^(TestColdStreamNoPersistenceBarrierDuringBody|TestColdRecoveryProgressPointAt|TestRecoveryRewindAfterTruncatedTailServesFull|TestRecoveryInterruptedTailFinalCheckpoint)' \
  -count=20 -v ./internal/gateway > "$OUT/named-count20-gateway-delta.log" 2>&1; then D=0; else D=$?; fi
echo "GATEWAY_RC=$G CACHE_RC=$C DELTA_RC=$D"
grep -c '^=== RUN' "$OUT/named-count20-gateway.log" "$OUT/named-count20-cache.log" "$OUT/named-count20-gateway-delta.log" || true
grep -E '^(FAIL|--- FAIL)' "$OUT/named-count20-gateway.log" "$OUT/named-count20-cache.log" "$OUT/named-count20-gateway-delta.log" | head -20 || true
if [ "$G" -eq 0 ] && [ "$C" -eq 0 ] && [ "$D" -eq 0 ]; then
  echo NAMED_COUNT20_PASS
  exit 0
fi
echo NAMED_COUNT20_FAIL
exit 1
