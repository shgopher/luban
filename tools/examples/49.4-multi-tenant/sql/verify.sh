#!/usr/bin/env bash
# 49.4 多租户权限模型：PostgreSQL 16 RLS 会话验证
# 依赖：Docker；镜像 postgres:16-alpine（本机已存在，无需联网）
# 宿主机没有 psql，全部走 docker exec。
set -u

CONTAINER=${CONTAINER:-pg49-4}
PORT=${PORT:-15432}
DB=${DB:-tenantdb}

if ! docker ps --format '{{.Names}}' | grep -qx "$CONTAINER"; then
  echo "启动 PostgreSQL 16 容器 $CONTAINER（$PORT -> 5432）"
  docker run -d --name "$CONTAINER" \
    -e POSTGRES_PASSWORD=pgpass -e POSTGRES_DB="$DB" \
    -p "$PORT:5432" postgres:16-alpine >/dev/null
  for _ in $(seq 1 30); do
    docker exec "$CONTAINER" pg_isready -U postgres -d "$DB" >/dev/null 2>&1 && break
    sleep 1
  done
fi

echo "== 环境"
docker exec "$CONTAINER" psql -U postgres -d "$DB" -qtA -c "select 'PostgreSQL ' || current_setting('server_version');"

echo
echo "== 会话记录（psql -f rls.sql）"
docker exec -i "$CONTAINER" psql -U postgres -d "$DB" -f - < "$(dirname "$0")/rls.sql"
