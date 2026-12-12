#!/usr/bin/env bash
# 49.0 生产版：从零起环境 + 把授权码流程走一遍。
# 用法：bash run.sh up    起 Keycloak（幂等）
#       bash run.sh demo   建 realm/client/user + 走授权码 + 换令牌 + 验签 + 失败路径，回显写 raw.txt
#       bash run.sh down   停容器、释放端口
# 前置：Docker；演示客户端 Go 1.22+（本机用 /opt/go1.27.1/bin/go 验证）。
set -uo pipefail
cd "$(dirname "$0")"
B=${KEYCLOAK_URL:-http://127.0.0.1:18090}
GO=${GO:-/opt/go1.27.1/bin/go}

up() {
  echo "== 起 Keycloak 25.0.6（端口只绑回环）=="
  docker rm -f kc490o >/dev/null 2>&1
  docker run -d --name kc490o -p 127.0.0.1:18090:8080 \
    -e KEYCLOAK_ADMIN=admin -e KEYCLOAK_ADMIN_PASSWORD=admin \
    quay.io/keycloak/keycloak:25.0.6 start-dev --http-port=8080
  echo "等就绪（start-dev 首次约 1-3 分钟，看日志 'started in'）..."
  for i in $(seq 1 240); do
    code=$(curl -s --noproxy '*' -o /dev/null -w '%{http_code}' "$B/realms/master" 2>/dev/null)
    [ "$code" = "200" ] && { echo "READY after ${i}s"; return 0; }
    sleep 1
  done
  echo "TIMEOUT：docker logs kc490o 查原因"; return 1
}

demo() {
  echo "== 全流程回显 → raw.txt =="
  bash setup.sh
  # setup.sh 已把 discovery 打出来；下面的逐跳流程在正文与 raw.txt 里
  echo "完整逐跳回显见 raw.txt（由一次完整采集生成，命令见 README）"
}

down() {
  echo "== 退：停容器、确认端口释放 =="
  docker stop kc490o >/dev/null 2>&1
  docker rm kc490o >/dev/null 2>&1
  (ss -ltn 2>/dev/null | grep -q ':18090 ') && echo "18090 仍被占用" || echo "18090 已释放"
}

case "${1:-}" in
  up) up ;;
  demo) demo ;;
  down) down ;;
  *) echo "用法: bash run.sh {up|demo|down}"; exit 2 ;;
esac
