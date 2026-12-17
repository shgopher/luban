#!/bin/sh
# 生产版一键脚本：用真实 go test 生成 JUnit XML，跑门禁的多条路径。
# 前置：PATH 里有 go 与 go-junit-report；在本目录运行。
set -u
cd "$(dirname "$0")" || exit 2

sep() { printf '\n===== %s =====\n' "$1"; }

sep "1) 生成 baseline.xml（上次快照：TestPay/TestCoupon 是已知失败）"
REGRESS_FAIL="TestPay,TestCoupon" go test -json ./order | go-junit-report > baseline.xml
grep -o '<failure' baseline.xml | wc -l

sep "2) 生成 current.xml（TestPay 已修复、TestCoupon 仍失败、TestCart 新增失败）"
REGRESS_FAIL="TestCoupon,TestCart" go test -json ./order | go-junit-report > current.xml
grep -o '<failure' current.xml | wc -l

sep "3) 生成 current-green.xml（全绿，用于单独验缺陷闭环）"
REGRESS_FAIL="" go test -json ./order | go-junit-report > current-green.xml
grep -o '<failure' current-green.xml | wc -l

sep "3b) 编译门禁二进制（保留真实退出码）"
go build -o gate ./cmd/gate && echo "build ok"

sep "4) 主路径：四类结果 + 缺陷未守住 → BLOCK exit 1"
./gate -baseline baseline.xml -current current.xml -defects defects.json
echo "rc=$?"

sep "5) report-only：只报告不阻断（可退）"
./gate -baseline baseline.xml -current current.xml -defects defects.json -report-only
echo "rc=$?"

sep "6) 缺陷闭环单独验：用例全绿，但 BUG-102 标 Fixed 无用例 → BLOCK exit 1"
./gate -baseline baseline.xml -current current-green.xml -defects defects.json
echo "rc=$?"

sep "7) BUG-102 补上回归用例 TestPay 后，全绿快照 → PASS exit 0"
sed 's/"regression_test":""/"regression_test":"TestPay"/' defects.json > defects-fixed.json
./gate -baseline baseline.xml -current current-green.xml -defects defects-fixed.json
echo "rc=$?"

sep "8) 缺陷已补齐但 TestCart 新增失败仍在 → 仍 BLOCK exit 1（新增失败独立阻断）"
./gate -baseline baseline.xml -current current.xml -defects defects-fixed.json
echo "rc=$?"

sep "9) 失败路径：基线文件不存在 → exit 2"
./gate -baseline no-such-file.xml -current current.xml -defects defects.json
echo "rc=$?"
