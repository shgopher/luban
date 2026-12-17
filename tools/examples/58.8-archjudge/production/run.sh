#!/bin/sh
# 容器内一条命令跑完：编译计分器 → 建真实 Git 仓库 → 对 4 个提交逐个数。
set -eu
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

echo "== 环境 =="
go version
git --version
echo

echo "== 编译计分器 =="
go build -o /tmp/luban588-archjudge ./production
echo "go build ./production OK"
echo

echo "== 建真实 Git 仓库（1 个初始提交 + 4 个功能提交）=="
sh production/seed-repo.sh /tmp/run
echo

echo "== 对 4 个提交逐个数（与原理版同一组改动）=="
for c in HEAD~3 HEAD~2 HEAD~1 HEAD; do
  /tmp/luban588-archjudge -repo /tmp/run/dev -old "$c^" -new "$c" -path core -mode warn -threshold 5
done