#!/bin/sh
# 建一个真实 Git 仓库：初始 core/order.go + 依次应用 testdata/f1..f4.patch 的四个提交。
# 四个补丁与原理版同源，所以生产版与原理版的四行分数必须逐项相等。
set -eu
RUN="${1:?用法: seed-repo.sh <目录>}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
rm -rf "$RUN"
mkdir -p "$RUN"
git init -q --bare "$RUN/core-order.git"
git init -q "$RUN/dev"
git -C "$RUN/dev" config user.name "luban"
git -C "$RUN/dev" config user.email "luban@example.com"
mkdir -p "$RUN/dev/core"
cp "$ROOT/production/base/core/order.go" "$RUN/dev/core/order.go"
git -C "$RUN/dev" add core/order.go
git -C "$RUN/dev" commit -q -m "core: 最小订单核心（34 行）"
for spec in f1:优惠券 f2:税 f3:物流费 f4:风控打点; do
  id="${spec%%:*}"
  title="${spec#*:}"
  git -C "$RUN/dev" apply --unidiff-zero "$ROOT/testdata/$id.patch"
  git -C "$RUN/dev" commit -q -am "feat: $id $title"
done
git -C "$RUN/dev" remote add origin "$RUN/core-order.git"
git -C "$RUN/dev" push -q origin HEAD:main
git -C "$RUN/dev" log --oneline --reverse