#!/bin/sh
# 59.1 生产版造数脚本：在容器里建一个真实 git 仓库（120 个提交），再按 schedule.tsv 写 deploy.jsonl。
# 用法（在 golang:1.27.1-bookworm 里跑，本目录挂到 /work，输出目录挂到 /out）：
#   sh production/seed-repo.sh /out
set -eu

OUT=${1:-/out}
ROOT=$(cd "$(dirname "$0")/.." && pwd)
REPO="$OUT/repo"
TAB=$(printf '\t')

rm -rf "$REPO" "$OUT/deploy.jsonl" "$OUT/shas.txt"
mkdir -p "$REPO"
cd "$REPO"
git init -q
git config user.name "DORA Sample"
git config user.email "dora@example.com"

# 1) 120 个提交：时间取自 testdata/commits.tsv，内容每次追加一行
n=0
while IFS="$TAB" read -r _sha ts; do
  echo "change $n" >> app.txt
  git add app.txt
  GIT_AUTHOR_DATE="$ts" GIT_COMMITTER_DATE="$ts" git commit -q -m "commit $n"
  n=$((n + 1))
done < "$ROOT/testdata/commits.tsv"
git rev-list --reverse HEAD > "$OUT/shas.txt"
echo "git: $(git --version)"
echo "commits: $(wc -l < "$OUT/shas.txt")"

# 2) deploy.jsonl：schedule.tsv 里记的是「提交序号」，这里换成真实 sha
while IFS="$TAB" read -r id ts idx status planned rec; do
  sha=$(sed -n "$((idx + 1))p" "$OUT/shas.txt")
  if [ "$rec" = "-" ]; then rec_json=null; else rec_json="\"$rec\""; fi
  printf '{"id":"%s","ts":"%s","sha":"%s","status":"%s","planned":%s,"recovered_at":%s}\n' \
    "$id" "$ts" "$sha" "$status" "$planned" "$rec_json" >> "$OUT/deploy.jsonl"
done < "$ROOT/production/schedule.tsv"
echo "deploys: $(wc -l < "$OUT/deploy.jsonl")"