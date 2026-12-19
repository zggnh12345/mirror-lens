#!/usr/bin/env bash
set -euo pipefail
ROOT=/opt/data/cache/scratch/ml-3.5.34
LOG=$ROOT/g6-logs
export TMPDIR=/tmp
BASE_DIR=$ROOT/perf-base/.bench
CAND_DIR=$ROOT/perf-cand/.bench
AA2_DIR=$ROOT/perf-base/.bench-aa2-r03
rm -rf "$AA2_DIR"; cp -a "$BASE_DIR" "$AA2_DIR"

STORE_RE='^(BenchmarkAddSourceHostG6|BenchmarkDockerCandidates300|BenchmarkLegacyPerSourceSamples300|BenchmarkRegistryCandidates300)$'
GW_RE='^(BenchmarkRegistryAnonymousCacheHit|BenchmarkRegistryPrivateBypass|BenchmarkReplicaTargetsFourReplicas)$'
RUN_RE='^BenchmarkG6RoundLifecycle100$'

run_side() {
  local side=$1 dir=$2 round=$3 tag=$4
  for spec in "store.test:$STORE_RE" "gateway.test:$GW_RE" "runner.test:$RUN_RE"; do
    local bin=${spec%%:*} re=${spec#*:}
    echo "=== ROUND=$round SIDE=$side TAG=$tag BIN=$bin"
    echo "CMD=$dir/$bin -test.run ^\$ -test.bench $re -test.benchtime=1s -test.benchmem -test.count=1 -test.cpu=1"
    (cd "$dir" && "./$bin" -test.run '^$' -test.bench "$re" -test.benchtime=1s -test.benchmem -test.count=1 -test.cpu=1)
  done
}

: > "$LOG/r03-aa.log"
for r in $(seq 1 7); do
  if (( r % 2 == 1 )); then
    run_side A "$BASE_DIR" "$r" aa >> "$LOG/r03-aa.log" 2>&1
    run_side A2 "$AA2_DIR" "$r" aa >> "$LOG/r03-aa.log" 2>&1
  else
    run_side A2 "$AA2_DIR" "$r" aa >> "$LOG/r03-aa.log" 2>&1
    run_side A "$BASE_DIR" "$r" aa >> "$LOG/r03-aa.log" 2>&1
  fi
done

: > "$LOG/r03-formal.log"
for r in $(seq 1 7); do
  if (( r % 2 == 1 )); then
    run_side BASE "$BASE_DIR" "$r" formal >> "$LOG/r03-formal.log" 2>&1
    run_side CAND "$CAND_DIR" "$r" formal >> "$LOG/r03-formal.log" 2>&1
  else
    run_side CAND "$CAND_DIR" "$r" formal >> "$LOG/r03-formal.log" 2>&1
    run_side BASE "$BASE_DIR" "$r" formal >> "$LOG/r03-formal.log" 2>&1
  fi
done
