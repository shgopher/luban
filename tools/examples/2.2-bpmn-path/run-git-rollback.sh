#!/bin/bash
# 远程 Ubuntu 原生：git 三步走证明门禁可退；只操作自建目录 /root/luban22-20261216/gitdemo。
set -u
ROOT=/root/luban22-20261216/gitdemo
GATE=/root/luban22-20261216/luban22-gate
rm -rf "$ROOT"
mkdir -p "$ROOT"
cd "$ROOT" || exit 9
git init -q
git config user.email luban22@example.com
git config user.name luban22
cp /root/luban22-20261216/fixtures/fixed.bpmn process.bpmn
cp /root/luban22-20261216/fixtures/durations.csv .
git add . && git commit -qm "v1: fixed model" && echo "COMMIT1=$(git rev-parse --short HEAD)"
$GATE -bpmn process.bpmn -durations durations.csv > /root/luban22-20261216/raw/remote-git-v1.txt
echo "GATE_RC_V1=$?" >> /root/luban22-20261216/raw/remote-git-v1.txt
cp /root/luban22-20261216/fixtures/review.bpmn process.bpmn
git add . && git commit -qm "v2: add reminder task without lane" && echo "COMMIT2=$(git rev-parse --short HEAD)"
$GATE -bpmn process.bpmn -durations durations.csv > /root/luban22-20261216/raw/remote-git-v2-fail.txt
echo "GATE_RC_V2=$?" >> /root/luban22-20261216/raw/remote-git-v2-fail.txt
git revert --no-edit HEAD >/dev/null && echo "COMMIT3=$(git rev-parse --short HEAD)"
$GATE -bpmn process.bpmn -durations durations.csv > /root/luban22-20261216/raw/remote-git-v3-rollback.txt
echo "GATE_RC_V3=$?" >> /root/luban22-20261216/raw/remote-git-v3-rollback.txt
git log --oneline > /root/luban22-20261216/raw/remote-git-log.txt
cat /root/luban22-20261216/raw/remote-git-v1.txt /root/luban22-20261216/raw/remote-git-v2-fail.txt /root/luban22-20261216/raw/remote-git-v3-rollback.txt /root/luban22-20261216/raw/remote-git-log.txt
