#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

IMAGE=prom/prometheus:v2.54.1

echo "== promtool check config =="
docker run --rm -v "$PWD":/work -w /work --entrypoint /bin/promtool \
  "$IMAGE" check config prometheus.yml

echo "== promtool check rules =="
docker run --rm -v "$PWD":/work -w /work --entrypoint /bin/promtool \
  "$IMAGE" check rules rules.yml

echo "== promtool test rules（同源数据：120->106、8->12、12->34、3.0->1.1）=="
docker run --rm -v "$PWD":/work -w /work --entrypoint /bin/promtool \
  "$IMAGE" test rules rules_test.yml