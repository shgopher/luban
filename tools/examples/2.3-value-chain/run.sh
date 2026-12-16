#!/bin/sh
# 一键跑齐原理版与生产版所有路径。用编译后的二进制取真实退出码（go run 会把子程序退出码包成 1）。
# 用法：在 2.3-value-chain 目录执行 sh run.sh
set -u
ROOT=$(pwd)
echo "### ENV"
go version
echo "uname=$(uname -srm)"
echo

echo "### 1 原理版"
cd "$ROOT/principle" && go run .
echo

echo "### 2 生产版编译"
cd "$ROOT/production" && go build -o vc .
echo "built vc"
echo

echo "### 3 report 模式（基线评分卡，HR 申报自建与判据冲突）"
./vc -csv scorecard.csv -lock scorecard.sha256 -mode report
echo "rc=$?"
echo

echo "### 4 gate 模式 · 正常评分卡（应被冲突拒绝）"
./vc -csv scorecard.csv -lock scorecard.sha256 -mode gate
echo "rc=$?"
echo

echo "### 5 gate 模式 · 篡改文件（HR 合规 1→2，锁不匹配）"
./vc -csv scorecard-tampered.csv -lock scorecard.sha256 -mode gate
echo "rc=$?"
echo

echo "### 6 gate 模式 · 非法行（定价只有 3 列；先封存让锁匹配，才轮到行校验）"
./vc -csv scorecard-badrow.csv -lock badrow.sha256 -mode seal >/dev/null
./vc -csv scorecard-badrow.csv -lock badrow.sha256 -mode gate
echo "rc=$?"
rm -f badrow.sha256
echo

echo "### 7 回滚：改用修正评分卡（HR 申报改为买）→ 重新封存锁 → gate 放行"
cp scorecard-fixed.csv scorecard-active.csv
./vc -csv scorecard-active.csv -lock active.sha256 -mode seal
echo "seal rc=$?"
./vc -csv scorecard-active.csv -lock active.sha256 -mode gate
echo "rc=$?"
echo

echo "### 8 清理临时产物"
rm -f "$ROOT/production/vc" "$ROOT/production/scorecard-active.csv" "$ROOT/production/active.sha256"
echo "done"
