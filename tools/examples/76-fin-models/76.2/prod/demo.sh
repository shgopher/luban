#!/usr/bin/env bash
set -euo pipefail

APP=./app
BATCH=20261218-01
DRAFT=20261218-draft

echo "== 1. 受理 10 笔交易（重复提交只记一次）=="
$APP accept
$APP accept

echo
echo "== 2. T 日清算（同一批次重跑幂等）=="
$APP clear -batch "$BATCH"
$APP clear -batch "$BATCH"

echo
echo "== 3. T+1 结算：净付方 B 头寸不足，整批中止 =="
$APP settle -batch "$BATCH"

echo
echo "== 4. 未发送批次可回退：draft 批次 rollback =="
$APP clear -batch "$DRAFT"
$APP rollback -batch "$DRAFT"

echo
echo "== 5. 调入头寸后重新结算 =="
$APP fund -member B -add-cents 2000000
$APP settle -batch "$BATCH"

echo
echo "== 6. 幂等与不可逆边界 =="
$APP settle -batch "$BATCH"
$APP rollback -batch "$BATCH" 2>&1 || true
$APP clear -batch "$BATCH" 2>&1 || true

echo
echo "== 7. 最终报告 =="
$APP report -batch "$BATCH"