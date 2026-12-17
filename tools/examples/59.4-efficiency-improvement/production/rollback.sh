#!/usr/bin/env bash
# 可退：停掉 DevLake，不删数据；加 --purge 才删数据卷和镜像。
# 用法：bash rollback.sh           -> docker compose down（容器+网络删除，卷保留）
#       bash rollback.sh --purge   -> 再删卷与 4 个镜像
set -u
DEVLAKE_DIR=${DEVLAKE_DIR:-/opt/devlake}
cd "$DEVLAKE_DIR"

echo "== 回退前 =="
docker compose ps

echo
echo "== docker compose down（保留数据卷）=="
docker compose down

echo
echo "== 回退后：容器与网络 =="
docker compose ps
echo "容器数: $(docker ps -aq --filter name=devlake | wc -l)"
echo "数据卷仍在（下次 up 数据不丢）: $(docker volume ls --format '{{.Name}}' | grep devlake | tr '\n' ' ')"

if [ "${1:-}" = "--purge" ]; then
  echo
  echo "== --purge：删数据卷 + 4 个镜像 =="
  docker compose down -v
  docker rmi mysql:8 \
    devlake.docker.scarf.sh/apache/devlake:v1.0.3-beta19 \
    devlake.docker.scarf.sh/apache/devlake-dashboard:v1.0.3-beta19 \
    devlake.docker.scarf.sh/apache/devlake-config-ui:v1.0.3-beta19
  echo "清理后残留卷: $(docker volume ls --format '{{.Name}}' | grep devlake | wc -l)"
fi