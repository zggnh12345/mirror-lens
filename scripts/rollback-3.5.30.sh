#!/bin/sh
# rollback-3.5.30.sh — 3.5.30 → 3.5.29 隔离回滚：只清理恢复新 namespace。
#
# 依据任务书 §11：解析真实 CacheDir（可用隔离 config）、canonical 根、白名单扫描，
# 列出候选文件的 SHA/容量供人工核对（脚本不校验预期哈希），只删本版新增的
# blob-recovery-v1 文件；blob 缓存与索引不动。
#
# 用法：
#   rollback-3.5.30.sh --config /path/config.yaml [--apply]
#   rollback-3.5.30.sh --cache-dir /path/cache  [--apply] [--purge-locks]
#
# 默认 dry-run，只列文件与 SHA；--apply 才删除。--purge-locks 额外删除
# .lock-XX 分片锁（仅在服务已停止时使用）。
set -eu

CONFIG=""
CACHE_DIR=""
APPLY=0
PURGE_LOCKS=0

die() { echo "rollback: $*" >&2; exit 1; }
usage() { sed -n '2,14p' "$0" | sed 's/^# //'; exit 0; }

while [ $# -gt 0 ]; do
  case "$1" in
    --config) CONFIG=$2; shift 2 ;;
    --cache-dir) CACHE_DIR=$2; shift 2 ;;
    --apply) APPLY=1; shift ;;
    --purge-locks) PURGE_LOCKS=1; shift ;;
    -h|--help) usage ;;
    *) die "未知参数 $1" ;;
  esac
done

# ---- 解析 CacheDir：显式参数优先，否则读 config ----
if [ -z "$CACHE_DIR" ]; then
  [ -n "$CONFIG" ] || die "需要 --cache-dir 或 --config"
  [ -r "$CONFIG" ] || die "config 不可读: $CONFIG"
  DATA=$(awk '/^data[[:space:]]*:/{ sub(/^data[[:space:]]*:[[:space:]]*/,""); print; exit }' "$CONFIG" | sed "s/[\"']//g")
  CDIR=$(awk '
    /^[[:space:]]*#/ {next}
    /^[^[:space:]].*:/ { inblk = ($0 ~ /^cache[[:space:]]*:/); next }
    inblk && /^[[:space:]]+dir[[:space:]]*:/ { sub(/^[[:space:]]+dir[[:space:]]*:[[:space:]]*/,""); print; exit }
  ' "$CONFIG" | sed "s/[\"']//g")
  if [ -n "$CDIR" ]; then
    CACHE_DIR=$CDIR
  elif [ -n "$DATA" ]; then
    CACHE_DIR="${DATA%/}/cache"
  else
    die "config 未给出 cache.dir 或 data"
  fi
fi

[ -n "$CACHE_DIR" ] || die "CacheDir 为空，拒绝执行"
[ -d "$CACHE_DIR" ] || die "CacheDir 不存在: $CACHE_DIR"

# canonical 根（解析符号链接，得到物理路径）
ROOT=$(cd "$CACHE_DIR" && pwd -P) || die "无法规范化 $CACHE_DIR"
case "$ROOT" in
  /|//|"") die "拒绝在根目录上操作" ;;
esac

REC="$ROOT/blob-recovery-v1"
echo "cache_root=$ROOT"
echo "recovery_dir=$REC"

if [ ! -d "$REC" ]; then
  echo "result=NOTHING_TO_DO（无 blob-recovery-v1，3.5.29 数据可直接使用）"
  exit 0
fi

TMP=$(mktemp "${TMPDIR:-/tmp}/rb3530.XXXXXX")
trap 'rm -f "$TMP"' EXIT

# ---- 白名单扫描：只认 64hex.part / 64hex.json / 64hex.json.tmp / .lock-XX ----
find "$REC" -mindepth 1 -maxdepth 1 -type f ! -type l -print | sort > "$TMP" || true

COUNT=0; BYTES=0; SKIP=0
echo "--- 白名单命中文件（size sha256 path） ---"
while IFS= read -r f; do
  base=$(basename "$f")
  keep=0
  case "$base" in
    .lock-??) [ "$PURGE_LOCKS" -eq 1 ] && keep=1 ;;
    *.part|*.json|*.json.tmp)
      stem=${base%%.*}
      # 校验 stem 是 64 位小写十六进制
      if [ ${#stem} -eq 64 ] && ! printf '%s' "$stem" | grep -qv '^[0-9a-f]\{64\}$'; then
        keep=1
      fi
      ;;
  esac
  if [ "$keep" -eq 0 ]; then
    echo "skip  $base（不在白名单）"
    SKIP=$((SKIP+1))
    continue
  fi
  size=$(wc -c < "$f" | tr -d ' ')
  sha=$(sha256sum "$f" | awk '{print $1}')
  echo "$size $sha $f"
  COUNT=$((COUNT+1))
  BYTES=$((BYTES+size))
  if [ "$APPLY" -eq 1 ]; then
    rm -f -- "$f"
  fi
done < "$TMP"

echo "--- 汇总 ---"
echo "files=$COUNT bytes=$BYTES skipped=$SKIP apply=$APPLY purge_locks=$PURGE_LOCKS"

if [ "$APPLY" -eq 0 ]; then
  echo "result=DRY_RUN（加 --apply 才会删除）"
  exit 0
fi

LEFT=$(find "$REC" -mindepth 1 -maxdepth 1 -type f ! -type l | wc -l | tr -d ' ')
echo "result=APPLIED remaining_files=$LEFT"
[ "$LEFT" -eq "$SKIP" ] || echo "warn: 剩余文件数($LEFT) != 跳过数($SKIP)，请人工确认" 
exit 0
