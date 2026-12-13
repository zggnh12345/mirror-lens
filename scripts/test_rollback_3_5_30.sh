#!/bin/sh
# test_rollback_3_5_30.sh — 离线验证 rollback-3.5.30.sh 的白名单与危险根防护。
# 不启动服务、不动真实数据：在临时目录构造合成 cache 树。
set -eu

HERE=$(cd "$(dirname "$0")" && pwd)
RB="$HERE/rollback-3.5.30.sh"
T=$(mktemp -d "${TMPDIR:-/tmp}/rb3530test.XXXXXX")
trap 'rm -rf "$T"' EXIT

fail() { echo "FAIL: $*" >&2; exit 1; }
pass() { echo "ok   $*"; }

ID=$(printf 'a%.0s' $(seq 1 64))
CACHE="$T/cache"
REC="$CACHE/blob-recovery-v1"
mkdir -p "$REC" "$CACHE/sha256"

# 合成内容
printf 'part-bytes' > "$REC/$ID.part"
printf '{"version":2}' > "$REC/$ID.json"
printf 'tmp' > "$REC/$ID.json.tmp"
printf 'lock' > "$REC/.lock-ab"
printf 'decoy' > "$REC/notes.txt"
printf 'not-hex' > "$REC/zzz.part"
printf 'blob' > "$CACHE/sha256/deadbeef"
printf 'db' > "$CACHE/index.db"

# 1) dry-run 不删任何东西
"$RB" --cache-dir "$CACHE" > "$T/dry.out" 2>&1 || fail "dry-run 退出码非 0"
grep -q 'result=DRY_RUN' "$T/dry.out" || fail "dry-run 未标记 DRY_RUN"
[ -f "$REC/$ID.part" ] || fail "dry-run 删了文件"
[ -f "$REC/notes.txt" ] || fail "dry-run 动了非白名单"
grep -q 'skip  notes.txt' "$T/dry.out" || fail "未报告跳过 decoy"
grep -q 'skip  zzz.part' "$T/dry.out" || fail "未报告跳过非 hex 名"
grep -q 'files=3 ' "$T/dry.out" || fail "白名单计数应为 3（不含 lock）"
pass "dry-run 只列不删、decoy 跳过"

# 2) apply 只删白名单，lock 保留
"$RB" --cache-dir "$CACHE" --apply > "$T/apply.out" 2>&1 || fail "apply 退出码非 0"
[ ! -f "$REC/$ID.part" ] || fail "part 未删除"
[ ! -f "$REC/$ID.json" ] || fail "json 未删除"
[ ! -f "$REC/$ID.json.tmp" ] || fail "json.tmp 未删除"
[ -f "$REC/.lock-ab" ] || fail "未带 --purge-locks 却删了 lock"
[ -f "$REC/notes.txt" ] || fail "apply 删了非白名单"
[ -f "$CACHE/sha256/deadbeef" ] || fail "apply 动了 blob 缓存"
[ -f "$CACHE/index.db" ] || fail "apply 动了索引/DB"
grep -q 'result=APPLIED remaining_files=3' "$T/apply.out" || fail "APPLIED 汇总不符（应为 3 个跳过项）"
pass "apply 只清新 namespace 文件"

# 3) --purge-locks 才删锁
"$RB" --cache-dir "$CACHE" --apply --purge-locks > "$T/lock.out" 2>&1 || fail "purge-locks 退出码非 0"
[ ! -f "$REC/.lock-ab" ] || fail "--purge-locks 未删锁"
pass "purge-locks 删除分片锁"

# 4) 危险根拒绝
mkdir -p "$T/empty"
if "$RB" --cache-dir / > "$T/root.out" 2>&1; then
  fail "应拒绝根目录"
fi
grep -q '拒绝' "$T/root.out" || fail "根目录拒绝理由缺失"
pass "拒绝 / 作为 cache 根"

# 5) config 解析（cache.dir 与 data 回退）
mkdir -p "$T/cfgcache/blob-recovery-v1"
printf 'part' > "$T/cfgcache/blob-recovery-v1/$ID.part"
cat > "$T/cfg.yaml" <<EOF
data: $T/data
cache:
  dir: $T/cfgcache
EOF
"$RB" --config "$T/cfg.yaml" > "$T/cfg.out" 2>&1 || fail "config 解析失败"
grep -q "cache_root=$T/cfgcache" "$T/cfg.out" || fail "config cache.dir 未采用"
pass "config cache.dir 解析"

cat > "$T/cfg2.yaml" <<EOF
data: $T/data2
EOF
mkdir -p "$T/data2/cache/blob-recovery-v1"
"$RB" --config "$T/cfg2.yaml" > "$T/cfg2.out" 2>&1 || fail "data 回退失败"
grep -q "cache_root=$T/data2/cache" "$T/cfg2.out" || fail "data/cache 回退未生效"
pass "config data 回退为 <data>/cache"

echo "ALL_ROLLBACK_TESTS_PASS"
