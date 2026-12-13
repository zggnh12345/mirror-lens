#!/usr/bin/env python3
"""3.5.30 G4 候选身份 manifest 生成器（任务书 R5 §7 可重放算法）。

manifest 逐行: <relpath> <mode> <file_sha256>；删除项: <relpath> D -（不参与聚合）
按 relpath 字节序排序；candidate_code_digest = SHA256(逐行以 "\n" 结尾拼接)
排除集合固定: docs/evidence/**, .git/**, 构建产物（二进制/缓存/镜像 tar）。

候选树无 .git（隔离交付副本），删除项由 <baseline> 的 git ls-files 与候选
实际存在文件求差得出，可重放。

用法: gen_candidate_identity.py [--tree DIR] [--baseline DIR] [--out DIR] [--tag NAME]
"""
import argparse
import hashlib
import os
import subprocess

EXCLUDE_DIRS = {".git"}
EXCLUDE_PREFIXES = ("docs/evidence/",)
EXCLUDE_SUFFIX = (".tar", ".tar.gz", ".tgz", ".bin", ".exe", ".test")
INCLUDE_BASENAMES = {
    "Dockerfile",
    "Dockerfile.local",
    "go.mod",
    "go.sum",
    "Makefile",
    "LICENSE",
    ".gitignore",
    ".dockerignore",
}
INCLUDE_SUFFIX = (
    ".go",
    ".mod",
    ".sum",
    ".sh",
    ".py",
    ".sql",
    ".html",
    ".css",
    ".js",
    ".svg",
    ".sha256",
    ".yaml",
    ".yml",
    ".md",
    ".json",
    ".txt",
)


def included(rel: str) -> bool:
    parts = rel.split("/")
    if parts[0] in EXCLUDE_DIRS:
        return False
    if any(rel.startswith(p) for p in EXCLUDE_PREFIXES):
        return False
    if rel.endswith(EXCLUDE_SUFFIX):
        return False
    base = parts[-1]
    if base in INCLUDE_BASENAMES:
        return True
    return rel.endswith(INCLUDE_SUFFIX)


def sha256_file(path: str) -> str:
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--tree", default=".")
    ap.add_argument("--baseline", default="/opt/data/cache/scratch/ml3529")
    ap.add_argument("--out", required=True)
    ap.add_argument("--tag", default="3.5.30")
    a = ap.parse_args()

    tree = os.path.realpath(a.tree)
    existing = []
    for dirpath, dirnames, filenames in os.walk(tree):
        rel_dir = os.path.relpath(dirpath, tree)
        rel_dir = "" if rel_dir == "." else rel_dir.replace(os.sep, "/") + "/"
        dirnames[:] = sorted(d for d in dirnames if d not in EXCLUDE_DIRS)
        for name in sorted(filenames):
            rel = rel_dir + name
            if not included(rel):
                continue
            full = os.path.join(dirpath, name)
            if os.path.islink(full) or not os.path.isfile(full):
                continue
            existing.append(rel)
    existing_set = set(existing)

    tracked = subprocess.check_output(
        ["git", "-C", a.baseline, "ls-files"], text=True
    ).splitlines()
    baseline_commit = subprocess.check_output(
        ["git", "-C", a.baseline, "rev-parse", "HEAD"], text=True
    ).strip()

    deleted = sorted(
        rel for rel in tracked if included(rel) and rel not in existing_set
    )

    rows = []
    for rel in sorted(existing):
        full = os.path.join(tree, rel)
        # 稳定编码：按可执行位映射为 git 风格 100755/100644，避免 umask/检出
        # 权限影响摘要；可独立由干净 clone 复现。
        mode = "100755" if os.stat(full).st_mode & 0o111 else "100644"
        rows.append(f"{rel} {mode} {sha256_file(full)}")
    for rel in deleted:
        rows.append(f"{rel} D -")

    manifest = "\n".join(rows) + ("\n" if rows else "")
    digest = hashlib.sha256(manifest.encode()).hexdigest()

    os.makedirs(a.out, exist_ok=True)
    with open(os.path.join(a.out, "candidate-manifest.txt"), "w") as f:
        f.write(manifest)
    with open(os.path.join(a.out, "candidate-digest.txt"), "w") as f:
        f.write(digest + "\n")
    with open(os.path.join(a.out, "candidate-identity.json"), "w") as f:
        import json
        json.dump(
            {
                "tag": a.tag,
                "tree": tree,
                "baseline": a.baseline,
                "baseline_commit": baseline_commit,
                "candidate_code_digest": digest,
                "files_in_manifest": len(existing),
                "deleted_entries": len(deleted),
                "deleted": deleted,
            },
            f,
            ensure_ascii=False,
            indent=2,
        )
        f.write("\n")

    print(f"files_in_manifest={len(existing)}")
    print(f"deleted_entries={len(deleted)}")
    print(f"baseline_commit={baseline_commit}")
    print(f"candidate_code_digest={digest}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
