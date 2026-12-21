#!/usr/bin/env python3
"""R0.7 证据清单生成：用法
python3 make_evidence_manifest_r07.py <CAND_HEAD> <TASKBOOK_SHA> "<VERDICT>"
"""
import os, sys, hashlib, datetime

REPO = "/opt/data/cache/scratch/ml-3.5.36/repo"
EV = os.path.join(REPO, "docs/evidence/3.5.36")
CAND = sys.argv[1]
TASK = sys.argv[2]
VERDICT = sys.argv[3]
BASE = "89b077a31f0a483de9c39e6dd25c10cf2ebc8786"
static = "/tmp/mirror-lens-3.5.36"
static_sha = hashlib.sha256(open(static, "rb").read()).hexdigest() if os.path.exists(static) else "MISSING"

files = []
for root, dirs, fs in os.walk(EV):
    for fn in fs:
        p = os.path.join(root, fn)
        rel = os.path.relpath(p, EV)
        if rel in ("SHA256SUMS", "MANIFEST.txt", "final/candidate-manifest.txt"):
            continue
        files.append(rel)
files.sort()
with open(os.path.join(EV, "SHA256SUMS"), "w") as f:
    for rel in files:
        h = hashlib.sha256(open(os.path.join(EV, rel), "rb").read()).hexdigest()
        f.write(f"{h}  {rel}\n")
sums_sha = hashlib.sha256(open(os.path.join(EV, "SHA256SUMS"), "rb").read()).hexdigest()

cand = f"""# 3.5.36 candidate manifest

candidate_head: {CAND}
evidence_head: 2aab7cd5b4742bfd33eea2ff8d2bf5b57181a2de
baseline_head: {BASE}
taskbook: docs/3.5.36-unattended-delivery-R0.7.md
taskbook_sha256: {TASK}
taskbook_r06_sha256: 722707d2b37a5c0d0d743f3b1d0265f95857cbc187855e5e4541dd64f7052993
taskbook_r05_sha256: 08c27405f2cf324dad66c34c5484e4c3245753b0213cb440fa5720e3faaa8252
version_constant: 3.5.36
toolchain: go1.27.3 linux/amd64
g6_sampling_tmpdir: /dev/shm (tmpfs)
static_binary_sha256: {static_sha}
static_binary_path: /tmp/mirror-lens-3.5.36 (构建产物，未发布)
sha256sums_sha256: {sums_sha}
zero_stall_blob_handover_enabled_default: false
image_identity: 未绑定（本版不要求镜像身份，发布授权前不做）
evidence_sha256sums: docs/evidence/3.5.36/SHA256SUMS
verdict: {VERDICT}
"""
open(os.path.join(EV, "final/candidate-manifest.txt"), "w").write(cand)

allrels = []
for root, dirs, fs in os.walk(EV):
    for fn in fs:
        p = os.path.join(root, fn)
        rel = os.path.relpath(p, EV)
        if rel == "MANIFEST.txt":
            continue
        allrels.append(rel)
allrels.sort()
with open(os.path.join(EV, "MANIFEST.txt"), "w") as f:
    f.write("Mirror Lens 3.5.36 evidence manifest\n")
    f.write("generated: " + datetime.datetime.now().astimezone().isoformat(timespec="seconds") + "\n")
    f.write(f"entries: {len(allrels)}\n")
    f.write("columns: sha256<TAB>bytes<TAB>stage<TAB>path\n")
    for rel in allrels:
        p = os.path.join(EV, rel)
        h = hashlib.sha256(open(p, "rb").read()).hexdigest()
        f.write(f"{h}\t{os.path.getsize(p)}\t{rel.split('/',1)[0]}\t{rel}\n")
print("files", len(files), "manifest", len(allrels), "sums_sha", sums_sha, "static", static_sha)
