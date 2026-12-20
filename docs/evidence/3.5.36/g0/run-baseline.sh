#!/bin/bash
cd /opt/data/cache/scratch/ml-3.5.36/repo
export GO=/opt/data/cache/scratch/toolchain/go/bin/go
export GOPATH=/opt/data/cache/scratch/ml-3.5.36/gopath
export GOCACHE=/opt/data/cache/scratch/ml-3.5.36/gocache
export GOTOOLCHAIN=local
export TMPDIR=/tmp
export GOFLAGS=-buildvcs=false
OUT=/opt/data/cache/scratch/ml-3.5.36/g0
echo "HEAD=$(git rev-parse HEAD)" > $OUT/baseline-gates.txt
$GO version >> $OUT/baseline-gates.txt
for cmd in "gofmt -l ." "vet" "build" "test" "race"; do
  case $cmd in
    "gofmt -l .") echo "=== gofmt" >> $OUT/baseline-gates.txt; $GO run cmd/gofmt 2>/dev/null; gofmt_out=$(/usr/bin/env gofmt -l . 2>/dev/null || true); echo "gofmt:${gofmt_out:-<none>}" >> $OUT/baseline-gates.txt;;
  esac
done
echo "=== vet" >> $OUT/baseline-gates.txt; $GO vet ./... >> $OUT/baseline-gates.txt 2>&1; echo "RC=$?" >> $OUT/baseline-gates.txt
echo "=== build" >> $OUT/baseline-gates.txt; $GO build ./... >> $OUT/baseline-gates.txt 2>&1; echo "RC=$?" >> $OUT/baseline-gates.txt
echo "=== test" >> $OUT/baseline-gates.txt; $GO test -count=1 ./... > $OUT/baseline-test.log 2>&1; echo "RC=$?" >> $OUT/baseline-gates.txt
echo "=== race" >> $OUT/baseline-gates.txt; $GO test -race -count=1 ./... > $OUT/baseline-race.log 2>&1; echo "RC=$?" >> $OUT/baseline-gates.txt
echo DONE >> $OUT/baseline-gates.txt
