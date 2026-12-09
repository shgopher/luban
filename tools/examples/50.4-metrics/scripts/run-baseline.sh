#!/usr/bin/env bash
# 第一轮：分位数怎么算才对（A/B 正常实例 + C 粗桶实例）
set -euo pipefail
q() { echo "### $1"; python3 scripts/query.py "$1"; echo; }

q 'up{job="checkout"}'
q 'prometheus_tsdb_head_series'
q 'sum by (instance) (rate(http_requests_total{route="/checkout"}[1m]))'
q 'scrape_duration_seconds{job="checkout"}'

echo "== 每台实例各算各的 P99（Histogram）"
q 'histogram_quantile(0.99, sum by (le,instance) (rate(http_request_duration_seconds_bucket{route="/checkout"}[1m])))'
echo "== 错误做法：把每台的 P99 取平均"
q 'avg(histogram_quantile(0.99, sum by (le,instance) (rate(http_request_duration_seconds_bucket{route="/checkout"}[1m]))))'
echo "== 正确做法：先逐桶相加，再算 P99（A+B）"
q 'histogram_quantile(0.99, sum by (le) (rate(http_request_duration_seconds_bucket{route="/checkout",instance=~"a|b"}[1m])))'
echo "== 粗桶实例 C 的 P99（与 A 同分布，桶比值 2.5）"
q 'histogram_quantile(0.99, sum by (le) (rate(http_request_duration_seconds_bucket{route="/checkout",instance="c"}[1m])))'

echo "== Summary：每台实例一个数"
q 'http_request_duration_seconds_summary{quantile="0.99",route="/checkout"}'
echo "== Summary 取平均（错）"
q 'avg(http_request_duration_seconds_summary{quantile="0.99",route="/checkout"})'
echo "== Summary 能不能按 le 合并？没有 le 标签，这个查询直接为空"
q 'histogram_quantile(0.99, sum by (le) (http_request_duration_seconds_summary_bucket{route="/checkout"}))'

echo "== 预先算好的 recording rule"
q 'route:http_request_duration_seconds:p99{route="/checkout"}'
