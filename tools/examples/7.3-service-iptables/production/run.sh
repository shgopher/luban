#!/usr/bin/env bash
# 7.3 生产版：在真 kind 集群里验证 Service / EndpointSlice / iptables / Ingress。
# 前置：kind 集群已装好 ingress-nginx（IngressClass=nginx），节点已加载
#       nginx:1.27-alpine 与 busybox:1.36。脚本只操作自建命名空间 d73-demo。
set -eu

HERE="$(cd "$(dirname "$0")" && pwd)"
MANIFESTS="${HERE}/../manifests"
NS=d73-demo
PF_PORT=18080

cleanup() {
  if [ -n "${PF_PID:-}" ]; then kill "${PF_PID}" 2>/dev/null || true; fi
}
trap cleanup EXIT

echo "== ENV"
echo "host=$(uname -srm) kind=$(kind version 2>/dev/null | awk '{print $2}') node=$(kubectl get nodes -o jsonpath='{.items[0].status.nodeInfo.kubeletVersion}')"
echo "kubectl=$(kubectl version --client 2>/dev/null | awk '/Client Version/{print $3}')"

echo
echo "== 0. 清掉上一轮自建命名空间，重新 apply"
kubectl delete namespace "${NS}" --wait=true --timeout=60s >/dev/null 2>&1 || true
kubectl apply -f "${MANIFESTS}/all.yaml" >/dev/null
kubectl apply -f "${MANIFESTS}/ingress-good.yaml" >/dev/null
kubectl -n "${NS}" rollout status deploy/web --timeout=90s
kubectl -n "${NS}" rollout status deploy/api --timeout=90s

echo
echo "== 1. Pod 与 Service"
kubectl -n "${NS}" get pods -l 'app in (web,api)' -o custom-columns=NAME:.metadata.name,READY:.status.containerStatuses[0].ready,IP:.status.podIP --no-headers | sort
kubectl -n "${NS}" get svc web web-np web-headless ext-db --no-headers

echo
echo "== 2. EndpointSlice：谁是真相"
kubectl -n "${NS}" get endpointslices -l 'kubernetes.io/service-name in (web,web-headless,web-np)' --no-headers | awk '{print $1, $3, $4}' | sort
kubectl -n "${NS}" get endpoints web -o jsonpath='{.subsets[0].addresses[*].ip}{"\n"}'

echo
echo "== 3. DNS 四类记录（从 client Pod 里查）"
kubectl -n "${NS}" exec client -- sh -c '
echo "-- clusterip"; nslookup web.d73-demo.svc.cluster.local | sed -n "/^Name:/,+1p"
echo "-- headless";  nslookup web-headless.d73-demo.svc.cluster.local | sed -n "/^Name:/,+1p"
echo "-- externalname"; nslookup ext-db.d73-demo.svc.cluster.local | grep "canonical name" | head -1
echo "-- kube-dns"; nslookup kubernetes.default.svc.cluster.local | sed -n "/^Name:/,+1p"'

echo
echo "== 4. 三种 Service 真打一发"
kubectl -n "${NS}" exec client -- sh -c '
printf "ClusterIP web      : "; wget -qO- -T 3 http://web
printf "Headless web-headless: "; wget -qO- -T 3 http://web-headless
printf "NodePort web-np    : "; wget -qO- -T 3 http://web-np'

echo
echo "== 5. Pod 访问自己的 Service（hairpin）"
WEB_POD=$(kubectl -n "${NS}" get pod -l app=web -o jsonpath='{.items[0].metadata.name}')
WEB_IP=$(kubectl -n "${NS}" get pod "${WEB_POD}" -o jsonpath='{.status.podIP}')
printf "pod %s(%s) -> svc web: " "${WEB_POD}" "${WEB_IP}"
kubectl -n "${NS}" exec "${WEB_POD}" -- wget -qO- -T 3 http://web.d73-demo.svc.cluster.local
echo "KUBE-SEP hairpin MASQ:"
docker exec "$(kubectl get nodes -o jsonpath='{.items[0].metadata.name}')" \
  iptables-save -t nat | grep "KUBE-SEP-.* -s ${WEB_IP}/32 .*comment \"d73-demo/web\"" || true

echo
echo "== 6. iptables 规则三笔账"
NODE=$(kubectl get nodes -o jsonpath='{.items[0].metadata.name}')
docker exec "${NODE}" iptables-save -t nat > /tmp/d73-iptables-nat.txt
echo -n "KUBE-SEP 不同链数 (web)        : "
grep 'comment "d73-demo/web"' /tmp/d73-iptables-nat.txt | grep -o 'KUBE-SEP-[A-Z0-9]*' | sort -u | wc -l | tr -d ' '
echo -n "KUBE-SVC 里 -j KUBE-SEP 规则数 : "
grep 'comment "d73-demo/web ->' /tmp/d73-iptables-nat.txt | grep -c -- '-j KUBE-SEP-'
echo -n "KUBE-SEP 里的规则条数 (web)    : "
grep -c -- 'KUBE-SEP-.*comment "d73-demo/web"' /tmp/d73-iptables-nat.txt
echo "-- KUBE-SVC 概率阶梯:"
grep 'comment "d73-demo/web ->' /tmp/d73-iptables-nat.txt | sed 's/^.*comment "d73-demo\/web -> //; s/" -m statistic/ | statistic/; s/" -j /" | -j /'
echo "-- KUBE-SEP 两条规则（各取一条链）:"
grep -- 'KUBE-SEP-.*comment "d73-demo/web"' /tmp/d73-iptables-nat.txt | head -2 | sed 's/^-A //'
echo "-- NodePort 入口与 SNAT:"
grep -E 'comment "d73-demo/web-np"|KUBE-EXT-.*d73-demo/web-np' /tmp/d73-iptables-nat.txt | grep -E 'KUBE-NODEPORTS|KUBE-EXT-.*masquerade' | head -3 | sed 's/^-A //'
grep -E 'KUBE-POSTROUTING.*(RETURN|MARK --set-xmark 0x4000|MASQUERADE)' /tmp/d73-iptables-nat.txt | head -3 | sed 's/^-A //'

echo
echo "== 7. Ingress：host + path 路由"
kubectl -n "${NS}" get ingress web --no-headers
kubectl -n ingress-nginx port-forward svc/ingress-nginx-controller ${PF_PORT}:80 >/tmp/d73-port-forward.log 2>&1 &
PF_PID=$!
sleep 3
printf "GET app.example.com/     -> "; curl -s --noproxy '*' --max-time 5 --resolve app.example.com:${PF_PORT}:127.0.0.1 http://app.example.com:${PF_PORT}/
printf "GET app.example.com/api  -> "; curl -s --noproxy '*' --max-time 5 --resolve app.example.com:${PF_PORT}:127.0.0.1 http://app.example.com:${PF_PORT}/api
printf "GET other host           -> "; curl -s -o /dev/null -w '%{http_code}\n' --noproxy '*' --max-time 5 --resolve other.example.com:${PF_PORT}:127.0.0.1 http://other.example.com:${PF_PORT}/

echo
echo "== 8. 失败路径一：readiness 不过"
kubectl apply -f "${MANIFESTS}/bad-readiness.yaml" >/dev/null
sleep 5
kubectl -n "${NS}" get pods -l app=web-bad -o custom-columns=NAME:.metadata.name,READY:.status.containerStatuses[0].ready,PHASE:.status.phase --no-headers
echo "-- legacy Endpoints 把未就绪地址放进 notReadyAddresses:"
kubectl -n "${NS}" get endpoints web-bad -o yaml | grep -E 'notReadyAddresses|ip:' | head -3
echo "-- EndpointSlice 里 conditions.ready=false:"
kubectl -n "${NS}" get endpointslices -l kubernetes.io/service-name=web-bad -o yaml | grep -E 'addresses:|ready:' | head -3
echo -n "-- 从 client 访问 web-bad: "
kubectl -n "${NS}" exec client -- sh -c 'wget -qO- -T 2 http://web-bad.d73-demo.svc.cluster.local 2>&1 || echo "(exit=$?)"'
kubectl delete -f "${MANIFESTS}/bad-readiness.yaml" >/dev/null

echo
echo "== 9. 失败路径二：ingressClassName 写错"
kubectl apply -f "${MANIFESTS}/ingress-bad-class.yaml" >/dev/null
sleep 3
kubectl -n "${NS}" get ingress web-bad --no-headers
printf "GET bad.example.com/ -> "; curl -s -o /dev/null -w '%{http_code}\n' --noproxy '*' --max-time 5 --resolve bad.example.com:${PF_PORT}:127.0.0.1 http://bad.example.com:${PF_PORT}/
kubectl delete -f "${MANIFESTS}/ingress-bad-class.yaml" >/dev/null

echo
echo "== 10. 失败路径三：Ingress 后端 Service 不在（503）与回滚"
kubectl -n "${NS}" delete svc api >/dev/null
sleep 4
printf "GET app.example.com/api (svc 已删) -> "; curl -s -o /dev/null -w '%{http_code}\n' --noproxy '*' --max-time 5 --resolve app.example.com:${PF_PORT}:127.0.0.1 http://app.example.com:${PF_PORT}/api
kubectl apply -f "${MANIFESTS}/all.yaml" >/dev/null
sleep 4
printf "GET app.example.com/api (回滚后)   -> "; curl -s --noproxy '*' --max-time 5 --resolve app.example.com:${PF_PORT}:127.0.0.1 http://app.example.com:${PF_PORT}/api

echo
echo "== 11. 清理自建命名空间"
kubectl delete namespace "${NS}" --wait=true --timeout=60s
kubectl get ns "${NS}" --no-headers 2>&1 || true
