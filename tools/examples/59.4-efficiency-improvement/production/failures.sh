#!/usr/bin/env bash
# 失败路径：在 DevLake 已经 up 起来之后执行，展示两条真实会踩到的坑 + 内存水位。
# 用法：cd /opt/devlake && bash /路径/production/failures.sh
set -u
DEVLAKE_DIR=${DEVLAKE_DIR:-/opt/devlake}
cd "$DEVLAKE_DIR"

echo "== 失败路径一：depends_on 只等容器启动，不等 MySQL 就绪 =="
echo "-- devlake 容器重启次数（compose up 之后第一次查）--"
docker inspect -f '{{.Name}} RestartCount={{.RestartCount}} Status={{.State.Status}}' devlake-devlake-1
echo "-- 重启原因（docker logs 里的 panic 第一行 + 根因）--"
docker logs devlake-devlake-1 2>&1 | grep -m1 -A4 'panic: attached stack trace' || echo "(日志已被轮转或本次没有 panic)"
docker logs devlake-devlake-1 2>&1 | grep -m1 'connection refused' || true

echo
echo "== 失败路径二：REST 路由在根路径，不在 /api/* =="
for p in /blueprints /api/blueprints; do
  printf '%-16s -> %s\n' "$p" "$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 http://localhost:8080$p)"
done

echo
echo "== 内存水位：1.9GB 主机靠 swap 才稳 =="
docker stats --no-stream --format 'table {{.Name}}\t{{.MemUsage}}\t{{.MemPerc}}'
for c in devlake-mysql-1 devlake-grafana-1 devlake-devlake-1 devlake-config-ui-1; do
  id=$(docker inspect -f '{{.Id}}' "$c")
  for p in "/sys/fs/cgroup/system.slice/docker-$id.scope/memory.peak" "/sys/fs/cgroup/memory/docker/$id/memory.max_usage_in_bytes"; do
    if [ -r "$p" ]; then echo "$c 峰值 $(cat "$p") 字节（$(basename "$p")）"; break; fi
  done
done
free -m | head -2