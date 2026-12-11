#!/usr/bin/env bash
# 47.5 南北向与东西向流量：Envoy 1.31 边缘 TLS 终结 + 内部 mTLS + 重试放大 + 降级演练
# 前置：Docker 可用；镜像 envoyproxy/envoy:v1.31-latest、alpine:3.20；Go 1.21+；openssl
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
NET=luban475
CERTS="$ROOT/certs"
ENVOY_IMG=envoyproxy/envoy:v1.31-latest

cleanup() {
  docker rm -f luban475-edge luban475-mesh luban475-backend >/dev/null 2>&1 || true
}

# ---------- 0. 证书：一个内部 CA，签入口服务端证书、入口客户端证书、内部网关服务端证书，外加一个野 CA ----------
gen_certs() {
  mkdir -p "$CERTS" && cd "$CERTS"
  [ -f ca.crt ] || {
    openssl req -x509 -newkey rsa:2048 -nodes -keyout ca.key -out ca.crt -days 2 \
      -subj "/CN=luban-internal-ca" 2>/dev/null
    printf "subjectAltName=DNS:api.luban.local\nextendedKeyUsage=serverAuth\n" > edge-server.ext
    printf "subjectAltName=URI:spiffe://luban/ns/default/sa/edge-gateway\nextendedKeyUsage=clientAuth\n" > edge-client.ext
    printf "subjectAltName=DNS:internal.luban.local\nextendedKeyUsage=serverAuth\n" > gw-server.ext
    for n in edge-server edge-client gw-server; do
      openssl req -newkey rsa:2048 -nodes -keyout "$n.key" -out "$n.csr" -subj "/CN=$n" 2>/dev/null
      openssl x509 -req -in "$n.csr" -CA ca.crt -CAkey ca.key -CAcreateserial -days 2 \
        -extfile "$n.ext" -out "$n.crt" 2>/dev/null
      rm -f "$n.csr" "$n.ext"
    done
    # 野 CA：模拟「另一个集群签发的证书」，本集群 CA 不认
    openssl req -x509 -newkey rsa:2048 -nodes -keyout rogue-ca.key -out rogue-ca.crt -days 2 \
      -subj "/CN=rogue-ca" 2>/dev/null
    printf "subjectAltName=URI:spiffe://luban/ns/default/sa/edge-gateway\nextendedKeyUsage=clientAuth\n" > rogue.ext
    openssl req -newkey rsa:2048 -nodes -keyout rogue-client.key -out rogue-client.csr \
      -subj "/CN=rogue-client" 2>/dev/null
    openssl x509 -req -in rogue-client.csr -CA rogue-ca.crt -CAkey rogue-ca.key -CAcreateserial \
      -days 2 -extfile rogue.ext -out rogue-client.crt 2>/dev/null
    rm -f rogue.ext rogue-client.csr
  }
  cd "$ROOT"
}

stat_of() { # stat_of <admin-port> <stat-name>：精确取一行，避免 filter 命中 retry_success 之类的同前缀统计
  curl -s --noproxy '*' "http://127.0.0.1:$1/stats?filter=$2" | awk -v k="$2" '{n=$1; sub(/:$/,"",n); if(n==k){print $2; f=1}} END{if(!f) print 0}'
}

run_envoy() { # run_envoy <name> <alias> <conf> <ports...>
  local name=$1 alias=$2 conf=$3; shift 3
  local args=()
  for p in "$@"; do args+=(-p "$p"); done
  docker run -d --name "$name" --network "$NET" --network-alias "$alias" \
    -v "$ROOT/conf:/etc/envoy" -v "$CERTS:/certs" "${args[@]}" \
    "$ENVOY_IMG" -c "/etc/envoy/$conf" --log-level "${LOGLEVEL:-warning}" >/dev/null
}

gen_certs
cleanup
docker network create "$NET" >/dev/null 2>&1 || true
# 配置先过 validate，避免把坏配置带到线上（这里线上=本机容器）
for c in edge.yaml mesh.yaml edge-plain.yaml mesh-plain.yaml; do
  docker run --rm -v "$ROOT/conf:/etc/envoy" -v "$CERTS:/certs" "$ENVOY_IMG" \
    --mode validate -c "/etc/envoy/$c" >/dev/null || { echo "配置校验失败：$c"; exit 1; }
done
echo "### 四份配置 validate 通过"

# ---------- 1. 后端 ----------
( cd "$ROOT/backend" && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o backend_linux main.go )
docker run -d --name luban475-backend --network "$NET" --network-alias backend \
  -v "$ROOT/backend:/app" alpine:3.20 /app/backend_linux >/dev/null

LOGLEVEL=debug run_envoy luban475-mesh mesh mesh.yaml 10000:10000 9902:9902
run_envoy luban475-edge edge edge.yaml 8443:8443 9901:9901

for i in $(seq 1 40); do
  code=$(curl -s --noproxy '*' -k -o /dev/null -w '%{http_code}' --resolve api.luban.local:8443:127.0.0.1 \
    https://api.luban.local:8443/ok || true)
  [ "$code" = "200" ] && break
  sleep 0.25
done

echo
echo "### A. 南北向入口：外部 HTTPS 进来，内部自动换成 mTLS"
curl -s --noproxy '*' -k --resolve api.luban.local:8443:127.0.0.1 https://api.luban.local:8443/ok -w '  -> %{http_code}\n'
echo "入口证书（对外）: $(openssl x509 -in "$CERTS/edge-server.crt" -noout -subject -ext subjectAltName | tr '\n' ' ' | sed 's/  */ /g')"
echo "入口到内部的客户端证书 SAN: $(openssl x509 -in "$CERTS/edge-client.crt" -noout -ext subjectAltName | tail -1 | tr -d ' ')"

echo
echo "### B. 失败路径 1：绕过入口直连内部网关，不带客户端证书"
curl -sS --noproxy '*' --cacert "$CERTS/ca.crt" --resolve internal.luban.local:10000:127.0.0.1 \
  https://internal.luban.local:10000/ok >/dev/null 2>"$ROOT/.curl_err" || true
echo "  $(cat "$ROOT/.curl_err")"
echo "  内部网关日志: $(docker logs luban475-mesh 2>&1 | grep -m1 'TLS_error' | sed 's/.*TLS_error:|//; s/:TLS_error_end.*//')"

echo
echo "### C. 失败路径 2：带「另一个集群」签的客户端证书（SAN 一模一样）"
curl -sS --noproxy '*' --cacert "$CERTS/ca.crt" --cert "$CERTS/rogue-client.crt" --key "$CERTS/rogue-client.key" \
  --resolve internal.luban.local:10000:127.0.0.1 https://internal.luban.local:10000/ok >/dev/null 2>"$ROOT/.curl_err" || true
echo "  $(head -1 "$ROOT/.curl_err")"
echo "  内部网关日志: $(docker logs luban475-mesh 2>&1 | grep -m1 'verify cert failed' | sed 's/.*verify cert failed: //')"

echo
echo "### D. 正例对照：带本集群签发的客户端证书直连内部网关"
curl -sS --noproxy '*' --cacert "$CERTS/ca.crt" --cert "$CERTS/edge-client.crt" --key "$CERTS/edge-client.key" \
  --resolve internal.luban.local:10000:127.0.0.1 https://internal.luban.local:10000/ok -w '  -> %{http_code}\n'

echo
echo "### E. 重试放大：1 个用户请求，下游永远 503，内部网关配了 num_retries=3"
before_rq=$(stat_of 9902 'cluster.backend.upstream_rq_total')
before_rt=$(stat_of 9902 'cluster.backend.upstream_rq_retry')
before_fail=$(docker logs luban475-backend 2>&1 | grep -c 'GET /fail' || true)
curl -s --noproxy '*' -k --resolve api.luban.local:8443:127.0.0.1 https://api.luban.local:8443/fail -o /dev/null -w '  客户端看到: %{http_code}\n'
after_rq=$(stat_of 9902 'cluster.backend.upstream_rq_total')
echo "  backend 实际收到请求数: $((after_rq - before_rq))"
after_rt=$(stat_of 9902 'cluster.backend.upstream_rq_retry')
after_fail=$(docker logs luban475-backend 2>&1 | grep -c 'GET /fail' || true)
echo "  内部网关重试次数（本次增量）: $((after_rt - before_rt))"
echo "  backend 日志里 /fail 命中（本次增量）: $((after_fail - before_fail)) 次"

echo
echo "### F. 连接复用：100 个客户端连接，上游只有几条"
cx_before=$(stat_of 9901 'cluster.internal_gw.upstream_cx_total')
down_before=$(stat_of 9901 'http.edge.downstream_cx_total')
rq_before=$(stat_of 9901 'cluster.internal_gw.upstream_rq_total')
for i in $(seq 1 100); do
  curl -s --noproxy '*' -k -o /dev/null --resolve api.luban.local:8443:127.0.0.1 https://api.luban.local:8443/ok
done
echo "  客户端新建连接: $(( $(stat_of 9901 'http.edge.downstream_cx_total') - down_before ))"
echo "  100 次请求新增上游连接: $(( $(stat_of 9901 'cluster.internal_gw.upstream_cx_total') - cx_before ))"
echo "  100 次请求新增上游请求: $(( $(stat_of 9901 'cluster.internal_gw.upstream_rq_total') - rq_before ))"

echo
echo "### G. 可退：临时摘掉内部 mTLS（edge-plain + mesh-plain），入口仍可用"
docker rm -f luban475-edge luban475-mesh >/dev/null
run_envoy luban475-mesh mesh mesh-plain.yaml 10000:10000 9902:9902
run_envoy luban475-edge edge edge-plain.yaml 8443:8443 9901:9901
sleep 2
curl -s --noproxy '*' -k --resolve api.luban.local:8443:127.0.0.1 https://api.luban.local:8443/ok -w '  降级后: %{http_code}\n'
echo "  降级后直连内部网关（不带证书）: $(curl -s --noproxy '*' -o /dev/null -w '%{http_code}' --resolve internal.luban.local:10000:127.0.0.1 http://internal.luban.local:10000/ok)"

echo
echo "### 收尾：清容器与网络（证书留在 certs/ 供复跑）"
rm -f "$ROOT/.curl_err"
if [ "${KEEP:-0}" = "1" ]; then echo "KEEP=1，容器保留"; else cleanup; docker network rm "$NET" >/dev/null 2>&1 || true; fi
echo "done"
