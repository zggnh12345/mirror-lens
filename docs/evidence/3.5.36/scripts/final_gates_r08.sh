#!/bin/bash
# G4 门禁（R0.8）：全部门禁在提交后的干净候选 HEAD 上执行；日志逐条记录 HEAD/命令/RC。
set -u
REPO=/opt/data/cache/scratch/ml-3.5.36/repo
EVID=$REPO/docs/evidence/3.5.36/g4/r08
export PATH=/opt/data/cache/scratch/toolchain/go/bin:$PATH
export GOTOOLCHAIN=local
export TMPDIR=/tmp
export GOPATH=/opt/data/cache/scratch/ml-3.5.36/gopath
export GOCACHE=/opt/data/cache/scratch/ml-3.5.36/gocache
export GOMODCACHE=/opt/data/cache/scratch/g0-gomodcache
export GOFLAGS=-buildvcs=false
unset GODEBUG || true
mkdir -p "$EVID"
cd "$REPO" || exit 1

RC_FILE=$EVID/rcs.txt
: > "$RC_FILE"

run_gate() {
  name=$1; shift
  log=$EVID/$name.log
  start=$(date -Is)
  t0=$(date +%s)
  {
    echo "HEAD: $(git rev-parse HEAD)"
    echo "BRANCH: $(git branch --show-current)"
    echo "ARGV: $*"
    echo "CWD: $(pwd)"
    echo "START: $start"
    echo "TMPDIR=$TMPDIR GOTOOLCHAIN=$GOTOOLCHAIN GOFLAGS=$GOFLAGS"
    echo "----- output -----"
  } > "$log"
  "$@" >> "$log" 2>&1
  rc=$?
  t1=$(date +%s)
  {
    echo "----- end -----"
    echo "END: $(date -Is)"
    echo "DURATION_S: $((t1-t0))"
    echo "RC: $rc"
  } >> "$log"
  echo "$name RC=$rc duration=$((t1-t0))s"
  echo "$name RC=$rc" >> "$RC_FILE"
  return $rc
}

# 1. gofmt：输出必须为空
run_gate gofmt "$(go env GOROOT)/bin/gofmt" -l .
if grep -q '.*' "$EVID/gofmt.log" 2>/dev/null; then
  # 粗过滤：仅检查输出文件里 gofmt 报告的路径行（非横幅/元数据）
  bad=$(grep -E '^[^ ]+\.go$' "$EVID/gofmt.log" || true)
  if [ -n "$bad" ]; then echo "gofmt NONEMPTY" | tee -a "$RC_FILE"; fi
fi
run_gate vet go vet ./...
run_gate build go build ./...
run_gate full-test go test -count=1 ./...
run_gate race-all go test -race -count=1 ./...
run_gate targeted-repeat go test -count=20 -timeout 120m ./internal/gateway/... ./internal/scheduler/... ./internal/cache/... ./internal/store/... ./internal/adapter/... ./internal/safehttp/...

TB=docs/3.5.36-unattended-delivery-R0.8.md
{
  echo "HEAD: $(git rev-parse HEAD)"
  echo "ARGV: named-tests from $TB"
  echo "START: $(date -Is)"
  echo "----- named-expected -----"
  grep -oE '^- `Test[A-Za-z0-9_]+`' "$TB" | sed -E 's/^- `(Test[A-Za-z0-9_]+)`$/\1/' | sort -u > "$EVID/named-expected.txt"
  wc -l "$EVID/named-expected.txt"
  echo "----- test-names (go test -list) -----"
  go test -list '^Test' ./... 2>/dev/null | grep '^Test' | sort -u > "$EVID/test-names.txt"
  wc -l "$EVID/test-names.txt"
  echo "----- missing (expected - actual) -----"
  comm -23 "$EVID/named-expected.txt" "$EVID/test-names.txt" | tee "$EVID/named-missing.txt"
  echo "EXPECTED_COUNT: $(wc -l < "$EVID/named-expected.txt")"
  echo "TEST_NAMES_COUNT: $(wc -l < "$EVID/test-names.txt")"
  echo "MISSING_COUNT: $(wc -l < "$EVID/named-missing.txt")"
  echo "END: $(date -Is)"
} > "$EVID/named-tests.log" 2>&1
echo "named-tests MISSING_COUNT=$(wc -l < "$EVID/named-missing.txt")"

{
  echo "HEAD: $(git rev-parse HEAD)"
  echo "ARGV: switch config mechanical checks (R0.8 §13.1)"
  echo "START: $(date -Is)"
  echo "----- config.example.yaml -----"
  grep -n 'seamless_switch' config.example.yaml
  echo "----- internal/config/config.go -----"
  grep -n -B2 -A2 'SeamlessSwitch' internal/config/config.go
  echo "----- internal/api/config.go -----"
  grep -n -B1 -A2 'SeamlessSwitch\|seamless_switch' internal/api/config.go
  echo "----- internal/config/docs.go -----"
  grep -n 'seamless' internal/config/docs.go || true
  echo "----- main.go -----"
  grep -n 'SeamlessSwitch\|ZeroStallBlobHandoverEnabled' main.go
  echo "----- go test TestSeamlessSwitchConfigLoad -----"
  go test -count=1 -run '^TestSeamlessSwitchConfigLoad$' -v ./internal/config
  echo "CONFIG_TEST_RC: $?"
  echo "----- go test TestMainWiresSeamlessSwitch -----"
  go test -count=1 -run '^TestMainWiresSeamlessSwitch$' -v .
  echo "WIRING_TEST_RC: $?"
  echo "----- assertions -----"
  if grep -q 'seamless_switch: false' config.example.yaml && grep -q 'SeamlessSwitch bool' internal/config/config.go && grep -q 'ZeroStallBlobHandoverEnabled:[[:space:]]*cfg.Parallel.SeamlessSwitch' main.go; then echo "SWITCH_CONFIG_ASSERT=0"; else echo "SWITCH_CONFIG_ASSERT=1"; fi
  echo "END: $(date -Is)"
} > "$EVID/switch-config.log" 2>&1
echo "switch-config done"


{
  echo "HEAD: $(git rev-parse HEAD)"
  echo "ARGV: grep -rnE 'ZeroStallBlobHandoverEnabled[[:space:]]*[:=][[:space:]]*true' --include='*.go' . | grep -v '_test[.]go'"
  echo "START: $(date -Is)"
  set +e
  grep -rnE 'ZeroStallBlobHandoverEnabled[[:space:]]*[:=][[:space:]]*true' --include='*.go' . | grep -v '_test[.]go'
  echo "GREP_RC: $?"
  echo "----- all occurrences -----"
  grep -rn 'ZeroStallBlobHandoverEnabled' --include='*.go' . || true
  echo "END: $(date -Is)"
} > "$EVID/switch-default.log" 2>&1
echo "switch-default done"

{
  echo "HEAD: $(git rev-parse HEAD)"
  echo "ARGV: grep -rn '3\\\\.5\\\\.35' --include='*.go' --include='*.yaml' --include='*.sh' . | grep -v '^./docs/evidence'"
  echo "START: $(date -Is)"
  grep -rn '3\.5\.35' --include='*.go' --include='*.yaml' --include='*.sh' . | grep -v '^./docs/evidence' || true
  echo "END: $(date -Is)"
} > "$EVID/versions.txt" 2>&1
echo "versions done"

run_gate check-version scripts/check-version.sh --ref-type branch --tag main

STATIC=/tmp/mirror-lens-3.5.36
{
  echo "HEAD: $(git rev-parse HEAD)"
  echo "ARGV: CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags ... -o $STATIC ."
  echo "START: $(date -Is)"
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w -X github.com/zggnh12345/mirror-lens/internal/version.Commit=$(git rev-parse HEAD) -X github.com/zggnh12345/mirror-lens/internal/version.BuildDate=$(date -u +%Y-%m-%dT%H:%M:%SZ)" -o "$STATIC" .
  echo "BUILD_RC: $?"
  if command -v file >/dev/null 2>&1; then file "$STATIC"; else echo "file: command not found (环境无 file(1)，改用 readelf 验证)"; fi
  readelf -h "$STATIC" | head -20
  readelf -d "$STATIC"
  "$STATIC" --version
  sha256sum "$STATIC"
  echo "END: $(date -Is)"
} > "$EVID/static-binary.log" 2>&1
echo "static-binary done"

{
  echo "BASE: 89b077a31f0a483de9c39e6dd25c10cf2ebc8786"
  echo "HEAD: $(git rev-parse HEAD)"
  echo "START: $(date -Is)"
  echo "--- schema ---"
  echo "\$ git diff 89b077a..HEAD --stat -- internal/store/schema cmd/db-migrate"
  git diff 89b077a31f0a483de9c39e6dd25c10cf2ebc8786..HEAD --stat -- internal/store/schema cmd/db-migrate
  echo "--- config ---"
  echo "\$ git diff 89b077a..HEAD --stat -- internal/config config.example.yaml internal/api/web"
  git diff 89b077a31f0a483de9c39e6dd25c10cf2ebc8786..HEAD --stat -- internal/config config.example.yaml internal/api/web
  echo "--- deps ---"
  echo "\$ git diff 89b077a..HEAD --stat -- go.mod go.sum"
  git diff 89b077a31f0a483de9c39e6dd25c10cf2ebc8786..HEAD --stat -- go.mod go.sum
  echo "--- all ---"
  echo "\$ git diff 89b077a..HEAD --stat"
  git diff 89b077a31f0a483de9c39e6dd25c10cf2ebc8786..HEAD --stat
  echo "END: $(date -Is)"
} > "$EVID/diffs.log" 2>&1
echo "diffs done"

{
  set +e
  bad=0
  echo "HEAD: $(git rev-parse HEAD)"
  echo "BASE: 89b077a31f0a483de9c39e6dd25c10cf2ebc8786"
  echo "START: $(date -Is)"
  echo "----- schema/db-migrate must be empty -----"
  out=$(git diff --name-only 89b077a31f0a483de9c39e6dd25c10cf2ebc8786..HEAD -- internal/store/schema cmd/db-migrate); echo "$out"; [ -n "$out" ] && bad=1
  echo "----- go.mod/go.sum must be empty -----"
  out=$(git diff --name-only 89b077a31f0a483de9c39e6dd25c10cf2ebc8786..HEAD -- go.mod go.sum); echo "$out"; [ -n "$out" ] && bad=1
  echo "----- seamless additions outside allowlist -----"
  allowed='^(config\.example\.yaml|internal/config/config\.go|internal/config/docs\.go|internal/api/config\.go|internal/api/config_test\.go|internal/config/config_test\.go|internal/gateway/gateway\.go|main\.go|main_wiring_r4_test\.go|docs/.*)$'
  while IFS= read -r f; do
    [ -z "$f" ] && continue
    if git diff -U0 89b077a31f0a483de9c39e6dd25c10cf2ebc8786..HEAD -- "$f" | grep -qE '^\+.*(Seamless|seamless_switch)'; then
      if echo "$f" | grep -qE "$allowed"; then echo "ALLOWED $f"; else echo "NOT_ALLOWED $f"; bad=1; fi
    fi
  done < <(git diff --name-only 89b077a31f0a483de9c39e6dd25c10cf2ebc8786..HEAD)
  echo "DIFFS_BAD: $bad"
  echo "END: $(date -Is)"
} > "$EVID/diffs-check.log" 2>&1
echo "diffs-check done"

{
  echo "HEAD: $(git rev-parse HEAD)"
  echo "R0.8 G4 门禁汇总（逐条 RC 见同目录 *.log）"
  echo "START: $(date -Is)"
  cat "$RC_FILE"
  echo "named-tests MISSING_COUNT: $(wc -l < "$EVID/named-missing.txt")"
  echo "switch-config: $(grep -o 'SWITCH_CONFIG_ASSERT=[01]' "$EVID/switch-config.log" | tail -1)"
  echo "diffs-check: $(grep -o 'DIFFS_BAD: [01]' "$EVID/diffs-check.log" | tail -1)"
  echo "static-binary SHA256: $(sha256sum /tmp/mirror-lens-3.5.36 2>/dev/null | awk '{print $1}')"
  echo "END: $(date -Is)"
} > "$EVID/gates-r08.txt" 2>&1
if grep -q 'SWITCH_CONFIG_ASSERT=1' "$EVID/switch-config.log"; then echo "switch-config-assert RC=1" >> "$RC_FILE"; fi
if grep -q 'DIFFS_BAD: 1' "$EVID/diffs-check.log"; then echo "diffs-check RC=1" >> "$RC_FILE"; fi
echo "gates-r08.txt written"
if grep -q 'RC=1' "$RC_FILE"; then exit 1; fi
