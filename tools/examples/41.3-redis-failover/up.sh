#!/bin/bash
# 起一套 1 主 + 2 从 + 3 哨兵。
# 用法：./up.sh [down-after 毫秒] [failover-timeout 毫秒]
#   ./up.sh            # 哨兵默认值：30000 / 180000
#   ./up.sh 5000 10000 # 调优值
set -euo pipefail
cd "$(dirname "$0")"

DOWN_AFTER="${1:-30000}"
FAILOVER_TIMEOUT="${2:-180000}"

# app 在 profile 里，不带 --profile 的话 down 不会清掉它，下次 up 会撞上已删的网络
docker compose --profile app down -v >/dev/null 2>&1 || true
docker rm -f f413-app >/dev/null 2>&1 || true

# 三个哨兵各用一份配置（哨兵会往自己的配置文件里写 runid / config-epoch，不能共用）
for i in 1 2 3; do
  mkdir -p "conf/s$i"
  sed -e "s/__DOWN_AFTER__/$DOWN_AFTER/" \
      -e "s/__FAILOVER_TIMEOUT__/$FAILOVER_TIMEOUT/" \
      sentinel.conf.tpl > "conf/s$i/sentinel.conf"
  chmod 777 "conf/s$i"
  chmod 666 "conf/s$i/sentinel.conf"
done

docker compose up -d master replica1 replica2 sentinel1 sentinel2 sentinel3

# 等哨兵认到主库、并且两个从库都连上了
for _ in $(seq 1 60); do
  n=$(docker exec f413-sentinel1 redis-cli -p 26379 SENTINEL replicas mymaster 2>/dev/null | grep -c '^flags' || true)
  m=$(docker exec f413-sentinel1 redis-cli -p 26379 SENTINEL get-master-addr-by-name mymaster 2>/dev/null | head -1 || true)
  if [ "$n" = "2" ] && [ -n "$m" ]; then
    echo "就绪：master=${m}，从库 ${n} 个，down-after=${DOWN_AFTER}ms，failover-timeout=${FAILOVER_TIMEOUT}ms"
    exit 0
  fi
  sleep 0.5
done

echo "等待超时，哨兵还没认全拓扑" >&2
docker exec f413-sentinel1 redis-cli -p 26379 SENTINEL replicas mymaster || true
exit 1
