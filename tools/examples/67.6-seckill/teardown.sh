#!/usr/bin/env bash
set -euo pipefail
docker rm -f luban676-redis luban676-mysql >/dev/null 2>&1 || true
docker network rm luban676-net >/dev/null 2>&1 || true
rm -f /tmp/luban676-*.txt
if docker ps -a --format '{{.Names}}' | grep -q '^luban676-'; then
  docker ps -a --format '{{.Names}}' | grep '^luban676-'
else
  echo "no luban676 containers left"
fi
docker network ls --format '{{.Name}}' | grep -q '^luban676-net$' && echo "network still exists" || echo "network luban676-net removed"