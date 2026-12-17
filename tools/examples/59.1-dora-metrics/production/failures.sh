#!/usr/bin/env bash
# 59.1 生产版 · 三条真实失败路径（都在真实 git 仓库与同一份 schedule 数据上跑）。
# 前置：先跑过 production/run-remote.sh（$WORK 里有 repo、deploy.jsonl、dora_exporter）。
# 用法：bash production/failures.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORK="${WORK:-/tmp/luban591}"
IMG=golang:1.27.1-bookworm
V="$WORK/variants"
mkdir -p "$V"

run() {  # run <相对 /data 的文件> [额外参数…]：跑一次 -once，只留关键指标行
  local f="$1"; shift
  docker run --rm -v "$WORK":/data:ro "$IMG" /data/dora_exporter \
    -repo /data/repo -deploys "/data/$f" -once "$@" \
    | grep -E '^dora_(deployment_frequency|change_failure|failed_deployment_recovery|rework_rate|recovered_samples)'
}

cat > "$V/_mutate.py" <<'PY'
import json, sys

src, mode, dst = sys.argv[1], sys.argv[2], sys.argv[3]
rows = [json.loads(l) for l in open(src) if l.strip()]

if mode == "dup":            # 流水线重跑：同一个 sha 又写了一条部署记录
    last = rows[-1]
    dup = dict(last, id=last["id"] + "-retry", ts="2026-09-24T16:20:00+08:00")
    rows.append(dup)
elif mode == "norec":        # 一次失败部署忘了写 recovered_at
    for d in rows:
        if d["id"] == "P16":
            d["recovered_at"] = None
elif mode == "hotfix":       # 把 6 条计划外的热修标成 planned=true
    for d in rows:
        if not d["planned"]:
            d["planned"] = True

with open(dst, "w") as f:
    for d in rows:
        f.write(json.dumps(d, ensure_ascii=False) + "\n")
PY

mut() { python3 "$V/_mutate.py" "$WORK/deploy.jsonl" "$1" "$V/$2"; }

{
  echo "### 正常基线（deploy.jsonl 原样）"
  run deploy.jsonl

  echo
  echo "### 失败路径 1：流水线重试，同一 sha 多写一条部署 → 部署频率虚高"
  mut dup deploy-dup.jsonl
  echo "-- 重试后（不去重）"
  run variants/deploy-dup.jsonl
  echo "-- 同一份数据加 -dedupe（按变更集去重）"
  run variants/deploy-dup.jsonl -dedupe
  echo "-- 原数据加 -dedupe（对照：40 条计划内里只有 18 个不同 sha）"
  docker run --rm -v "$WORK":/data:ro "$IMG" /data/dora_exporter \
    -repo /data/repo -deploys /data/deploy.jsonl -dedupe -once \
    | grep -E '^dora_(deployment_frequency|deploys)'

  echo
  echo "### 失败路径 2：一次失败部署（P16）漏写 recovered_at → 恢复时长悄悄变了"
  mut norec deploy-norec.jsonl
  run variants/deploy-norec.jsonl

  echo
  echo "### 失败路径 3：把计划外热修标成 planned=true → 返工率归零、部署频率虚高"
  mut hotfix deploy-hotfix.jsonl
  run variants/deploy-hotfix.jsonl
} | tee "$ROOT/production/raw/production-failures.txt"