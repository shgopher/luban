#!/usr/bin/env bash
# 7.3 TLS 闭环：自签证书 -> Secret -> Ingress tls -> HTTPS 请求 / 失败路径。
# 前置：kind 集群已装 ingress-nginx v1.11.2（IngressClass=nginx），并已 apply ../manifests/all.yaml。
set -eu
HERE="$(cd "$(dirname "$0")" && pwd)"
MANIFESTS="${HERE}/../manifests"
NS=d73-demo
PORT=18444
PF_PID=""
cleanup() { [ -n "${PF_PID}" ] && kill "${PF_PID}" 2>/dev/null || true; }
trap cleanup EXIT

cd "${HERE}"
openssl req -x509 -nodes -newkey rsa:2048 -days 30 -keyout tls.key -out tls.crt \
  -subj "/CN=app.example.com" \
  -addext "subjectAltName=DNS:app.example.com" \
  -addext "basicConstraints=critical,CA:TRUE" \
  -addext "keyUsage=critical,digitalSignature,keyEncipherment,keyCertSign" 2>/dev/null

kubectl apply -f "${MANIFESTS}/all.yaml" >/dev/null
kubectl -n "${NS}" create secret tls app-tls --cert=tls.crt --key=tls.key --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl apply -f "${MANIFESTS}/ingress-tls.yaml" >/dev/null
kubectl -n "${NS}" rollout status deploy/web --timeout=120s
kubectl -n "${NS}" rollout status deploy/api --timeout=120s
kubectl -n "${NS}" wait --for=condition=Ready pod -l app=api --timeout=120s >/dev/null

echo "== Secret 与 Ingress"
kubectl -n "${NS}" get secret app-tls
kubectl -n "${NS}" get ingress web

kubectl -n ingress-nginx port-forward svc/ingress-nginx-controller "${PORT}:443" >/tmp/pf73-tls.log 2>&1 &
PF_PID=$!
sleep 4
echo "== HTTPS 正常访问"
printf "GET /    -> "; curl -sS --max-time 10 --cacert tls.crt --resolve app.example.com:${PORT}:127.0.0.1 https://app.example.com:${PORT}/
printf "GET /api -> "; curl -sS --max-time 10 --cacert tls.crt --resolve app.example.com:${PORT}:127.0.0.1 https://app.example.com:${PORT}/api
echo "== 服务端证书"
echo | openssl s_client -connect 127.0.0.1:${PORT} -servername app.example.com 2>/dev/null | openssl x509 -noout -subject -ext subjectAltName
echo "== 失败路径：删掉 Secret"
kubectl -n "${NS}" delete secret app-tls >/dev/null
sleep 6
curl -sS --max-time 10 --cacert tls.crt --resolve app.example.com:${PORT}:127.0.0.1 https://app.example.com:${PORT}/ 2>&1 | head -2 || true
echo "-- 用 -k 看降级后的证书"
echo | openssl s_client -connect 127.0.0.1:${PORT} -servername app.example.com 2>/dev/null | openssl x509 -noout -subject -ext subjectAltName
echo "== 恢复 Secret 后恢复"
kubectl -n "${NS}" create secret tls app-tls --cert=tls.crt --key=tls.key >/dev/null
sleep 6
curl -sS --max-time 10 --cacert tls.crt --resolve app.example.com:${PORT}:127.0.0.1 https://app.example.com:${PORT}/
