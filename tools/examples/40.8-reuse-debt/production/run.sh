#!/bin/bash
set -eu
cd "$(dirname "$0")"
DIR=/tmp/luban-40.8-repo
rm -rf "$DIR" /tmp/luban-40.8-shallow /tmp/luban-40.8-gitdebt
/opt/homebrew/bin/go build -o /tmp/luban-40.8-gitdebt .
mkdir -p "$DIR" && cd "$DIR"
git init -q
git config user.email alice@example.com; git config user.name Alice
printf 'a\nb\n' > order.go; git add .; git commit -qm 'init order'
printf 'a\nb\nc\n' > order.go; git add .; git commit -qm 'change order 1'
git config user.email bob@example.com; git config user.name Bob
printf 'x\n' > pay.go; git add .; git commit -qm 'add pay'
printf 'x\ny\n' > pay.go; git add .; git commit -qm 'change pay'
git config user.email alice@example.com; git config user.name Alice
printf 'a\nb\nc\nd\n' > order.go; git add .; git commit -qm 'change order 2'
printf 'z\n' > misc.go; git add .; git commit -qm 'add misc'

echo "== 1. 正常仓库 =="
/tmp/luban-40.8-gitdebt "$DIR"

echo "== 2. 失败路径：路径不是 git 仓库 =="
set +e
/tmp/luban-40.8-gitdebt /tmp >/tmp/luban-40.8-err.txt 2>&1
echo "退出码=$?"; cat /tmp/luban-40.8-err.txt
set -e

echo "== 3. 失败路径：浅克隆只有 1 个提交（历史不足应告警）=="
git clone -q --depth 1 "file://$DIR" /tmp/luban-40.8-shallow
/tmp/luban-40.8-gitdebt /tmp/luban-40.8-shallow
rm -rf "$DIR" /tmp/luban-40.8-shallow /tmp/luban-40.8-err.txt /tmp/luban-40.8-gitdebt
