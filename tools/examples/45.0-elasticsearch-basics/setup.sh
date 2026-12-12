#!/usr/bin/env bash
# 从零起一个 Elasticsearch 8.15.3 单节点实验环境，并装中文分词插件。
# 在远程 Linux 服务器的 /root/es450-demo 目录下执行：bash setup.sh
set -uo pipefail

NAME=es450
VOL=es450-data
PORT=9200
IMAGE=docker.elastic.co/elasticsearch/elasticsearch:8.15.3

echo "== 清掉同名实验容器与数据卷（只针对 $NAME / $VOL） =="
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker volume rm "$VOL" >/dev/null 2>&1 || true

echo "== 起容器：端口只绑回环，单节点，堆固定 512 MB，实验关安全 =="
docker run -d --name "$NAME" \
  -p 127.0.0.1:${PORT}:${PORT} \
  -e discovery.type=single-node \
  -e 'ES_JAVA_OPTS=-Xms512m -Xmx512m' \
  -e xpack.security.enabled=false \
  -v ${VOL}:/usr/share/elasticsearch/data \
  "$IMAGE"

echo "== 等 HTTP 端口起来 =="
for i in $(seq 1 60); do
  if curl --noproxy '*' -sf "http://127.0.0.1:${PORT}/" >/dev/null 2>&1; then
    echo "9200 已响应，等待第 ${i} 次探测"
    break
  fi
  sleep 2
done

echo "== 等集群变黄或绿 =="
curl --noproxy '*' -sS "http://127.0.0.1:${PORT}/_cluster/health?wait_for_status=yellow&timeout=90s"
echo

echo "== 装中文分词插件（低熵机器上指向 urandom，装完必须核对插件列表） =="
for i in $(seq 1 10); do
  if docker exec "$NAME" elasticsearch-plugin list 2>/dev/null | grep -q '^analysis-smartcn$'; then
    echo "analysis-smartcn 已安装，第 ${i} 次核对通过"
    break
  fi
  docker exec -e ES_JAVA_OPTS='-Djava.security.egd=file:/dev/./urandom' \
    "$NAME" elasticsearch-plugin install --batch analysis-smartcn 2>&1 || true
  sleep 2
done
if ! docker exec "$NAME" elasticsearch-plugin list 2>/dev/null | grep -q '^analysis-smartcn$'; then
  echo '错误：analysis-smartcn 没装上，停止后续步骤'
  exit 1
fi

echo "== 重启使插件生效（给足 300 秒停机时间，1 核机器启动慢） =="
docker restart -t 300 "$NAME" >/dev/null

ok=0
for i in $(seq 1 90); do
  if curl --noproxy '*' -sf "http://127.0.0.1:${PORT}/" >/dev/null 2>&1; then
    ok=$((ok + 1))
    if [ "$ok" -ge 3 ]; then
      echo "重启后 9200 连续 3 次响应，等待第 ${i} 次探测"
      break
    fi
  else
    ok=0
  fi
  sleep 2
done
if [ "$ok" -lt 3 ]; then
  echo "错误：重启后 9200 仍未稳定响应"
  docker logs --tail 30 "$NAME" 2>&1
  exit 1
fi
curl --noproxy '*' -sS "http://127.0.0.1:${PORT}/_cluster/health?wait_for_status=yellow&timeout=120s"
echo
echo "== 已装插件 =="
docker exec "$NAME" elasticsearch-plugin list
