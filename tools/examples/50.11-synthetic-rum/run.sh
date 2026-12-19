#!/usr/bin/env bash
set -euo pipefail
C="curl --noproxy '*' -sS"
B=http://127.0.0.1:9115
echo "=== 1) 拨测成功：目标 http://prom1:9090/-/healthy（容器网络内） ==="
$C --get --data-urlencode 'target=http://prom1:9090/-/healthy' --data-urlencode 'module=http_2xx' "$B/probe" > /tmp/bb_ok.txt
grep -E '^(probe_success|probe_http_status_code|probe_duration_seconds|probe_http_duration_seconds\{phase="connect"\}|probe_http_duration_seconds\{phase="request"\}|probe_dns_lookup_time_seconds) ' /tmp/bb_ok.txt || grep -E '^(probe_success|probe_http_status_code|probe_duration_seconds|probe_dns_lookup_time_seconds)' /tmp/bb_ok.txt
echo "--- probe_http_duration_seconds 各阶段 ---"
grep '^probe_http_duration_seconds{' /tmp/bb_ok.txt
echo
echo "=== 2) 拨测失败：端口未监听 http://prom1:9999/ ==="
$C --get --data-urlencode 'target=http://prom1:9999/' --data-urlencode 'module=http_2xx' "$B/probe" > /tmp/bb_fail.txt
grep -E '^(probe_success|probe_http_status_code|probe_duration_seconds) ' /tmp/bb_fail.txt
echo "--- probe_http_status_code / probe_success 均来自真实探测结果 ---"
echo
echo "=== 3) blackbox_exporter 暴露的模块列表（默认配置） ==="
docker exec blackbox50 /bin/blackbox_exporter --version 2>&1 | head -2 || true
$C "$B/-/healthy"; echo
