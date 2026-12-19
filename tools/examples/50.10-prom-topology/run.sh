#!/usr/bin/env bash
set -euo pipefail
C="curl --noproxy '*' -sS"
q() { python3 -c 'import json,sys; d=json.loads(sys.argv[1]); print("status="+d["status"]+" series="+str(len(d["data"]["result"]))); [print(" ", r["metric"], "=>", r["value"][1]) for r in d["data"]["result"]]' "$1"; }
echo "=== 1) HA 两个 Prometheus 各自抓取同一组目标（2s 一次） ==="
echo "--- prom1 up ---"; q "$($C 'http://127.0.0.1:9091/api/v1/query?query=up')"
echo "--- prom2 up ---"; q "$($C 'http://127.0.0.1:9092/api/v1/query?query=up')"
echo
echo "=== 2) remote_write：VictoriaMetrics 收到来自两个副本的样本 ==="
q "$($C 'http://127.0.0.1:8428/api/v1/query?query=up')"
echo "--- prom1 远端写队列状态 ---"
$C 'http://127.0.0.1:9091/api/v1/query?query=prometheus_remote_storage_samples_total' | python3 -c 'import json,sys; d=json.load(sys.stdin); [print(" ", r["metric"]["__name__"], r["metric"].get("url",""), r["value"][1]) for r in d["data"]["result"]]'
echo
echo "=== 3) federation：promfed 从 prom1/prom2 /federate 拉取匹配序列 ==="
q "$($C 'http://127.0.0.1:9093/api/v1/query?query=prometheus_build_info')"
q "$($C 'http://127.0.0.1:9093/api/v1/query?query=up')"
