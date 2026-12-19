#!/usr/bin/env bash
set -euo pipefail
export PATH=/opt/homebrew/bin:/Users/shgopher/.docker/bin:$PATH
docker rm -f blackbox50 >/dev/null 2>&1 || true
docker run -d --name blackbox50 --network obs50 -p 9115:9115 prom/blackbox-exporter:v0.25.0 >/dev/null
for i in $(seq 1 30); do curl --noproxy '*' -fsS http://127.0.0.1:9115/-/healthy >/dev/null 2>&1 && break; sleep 0.3; done
