#!/bin/bash
# G5 R0.8 原始证据采集：在最终候选 HEAD 上跑全部 6 个具名 G5 测试，原始日志落 g5/r08/。
set -u
REPO=/opt/data/cache/scratch/ml-3.5.36/repo
ROOT=/opt/data/cache/scratch/ml-3.5.36
EVID=$REPO/docs/evidence/3.5.36/g5/r08
export PATH=/opt/data/cache/scratch/toolchain/go/bin:$PATH
export GOTOOLCHAIN=local TMPDIR=/tmp GOFLAGS=-buildvcs=false
export GOPATH=$ROOT/gopath GOCACHE=$ROOT/gocache GOMODCACHE=/opt/data/cache/scratch/g0-gomodcache
mkdir -p "$EVID"
cd "$REPO" || exit 1
{
  echo "HEAD: $(git rev-parse HEAD)"
  echo "ARGV: go test ./internal/gateway -run '^TestG5' -count=1 -v -timeout 20m"
  echo "START: $(date -Is)"
  echo "ENV: TMPDIR=$TMPDIR GOTOOLCHAIN=$GOTOOLCHAIN GOFLAGS=$GOFLAGS"
  echo "----- output -----"
  go test ./internal/gateway -run '^TestG5' -count=1 -v -timeout 20m
  rc=$?
  echo "----- end -----"
  echo "END: $(date -Is)"
  echo "RC: $rc"
} > "$EVID/g5-all.log" 2>&1
cp "$EVID/g5-all.log" "$ROOT/g5-all.log"
grep 'G5JSON:' "$EVID/g5-all.log" | grep '120MiB' > "$ROOT/g5-120-final.log"
grep 'G5JSON:' "$EVID/g5-all.log" | grep '185MiB' > "$ROOT/g5-185-final.log"
echo "G5 RC: $(grep '^RC:' "$EVID/g5-all.log")"
grep -E '^--- (PASS|FAIL)' "$EVID/g5-all.log"
