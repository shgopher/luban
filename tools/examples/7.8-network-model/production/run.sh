#!/bin/bash
# 远程 Ubuntu + Docker + kind + Calico(VXLAN) 真集群复现 7.8 网络模型。
# 只创建自建命名空间 l78-prod / l78-dev 与其中的 Pod/NetworkPolicy；结束删除这两个命名空间。
# 不创建、不删除、不修改集群之外的任何对象（kind 集群由外部脚本创建）。
set -eu
ROOT=${L78_ROOT:-/root/luban78-verify-20261215}
K="$ROOT/bin/kubectl"
CTX=kind-d78
M="$ROOT/manifests"

echo "ENV k8s=$($K --context "$CTX" get nodes d78-control-plane -o jsonpath='{.status.nodeInfo.kubeletVersion}') calico=v3.29.0 docker=$(docker version --format '{{.Server.Version}}')"

$K --context "$CTX" apply -f "$M/ns.yaml" >/dev/null
$K --context "$CTX" apply -f "$M/pods.yaml" >/dev/null
$K --context "$CTX" wait --for=condition=Ready pod --all -n l78-prod --timeout=120s >/dev/null
$K --context "$CTX" wait --for=condition=Ready pod --all -n l78-dev --timeout=120s >/dev/null
WEB_IP=$($K --context "$CTX" get pod web -n l78-prod -o jsonpath='{.status.podIP}')
WEB_NODE=$($K --context "$CTX" get pod web -n l78-prod -o jsonpath='{.spec.nodeName}')
echo "PODS web=$WEB_IP node=$WEB_NODE; clients on d78-control-plane"

# 跨节点数据面证据：Calico 用 vxlan.calico，不建 cni0 网桥
echo "DP-1 $($K --context "$CTX" get pods -n kube-system -o wide | grep calico-node | awk '{print $1" on "$7}' | tr '\n' ' ')"
echo "DP-2 $(docker exec d78-control-plane sh -c "ip -d link show vxlan.calico | grep -m1 'vxlan id' | xargs")"
echo "DP-3 $(docker exec d78-control-plane sh -c "bridge fdb show dev vxlan.calico | head -2 | tr '\n' ' '")"
echo "DP-4 $(docker exec d78-control-plane sh -c "ip route | grep -m1 '10.244.2.0/24' | xargs")"

hit() {
  local ns=$1 pod=$2 label=$3 out rc
  set +e
  out=$($K --context "$CTX" exec -n "$ns" "$pod" -- wget -q -T 3 -O /dev/null "http://$WEB_IP/" 2>&1)
  rc=$?
  set -e
  echo "$label rc=$rc $(printf '%s' "$out" | head -1)"
}
dns() {
  local label=$1 out rc
  set +e
  out=$($K --context "$CTX" exec -n l78-prod probe -- nslookup kubernetes.default.svc.cluster.local 2>&1)
  rc=$?
  set -e
  echo "$label rc=$rc $(printf '%s' "$out" | tail -1)"
}

echo "T1 BASE (expected rc=0 for all three)"
hit l78-prod probe    T1-prod/probe→web
hit l78-prod api-prod T1-prod/api→web
hit l78-dev  api-dev  T1-dev/api→web

$K --context "$CTX" apply -f "$M/deny-ingress.yaml" >/dev/null
sleep 3
echo "T2 INGRESS DENY (expected rc=1 for all three)"
hit l78-prod probe    T2-prod/probe→web
hit l78-prod api-prod T2-prod/api→web
hit l78-dev  api-dev  T2-dev/api→web
echo "FW-1 $(docker exec d78-worker sh -c "iptables-save -t filter | grep -F '$WEB_IP' | head -4 | tr '\n' ' '")"

$K --context "$CTX" delete -f "$M/deny-ingress.yaml" --ignore-not-found >/dev/null
$K --context "$CTX" apply -f "$M/allow-probe.yaml" >/dev/null
sleep 3
echo "T3 ALLOW podSelector app=probe only"
hit l78-prod probe    T3-prod/probe→web
hit l78-prod api-prod T3-prod/api→web
hit l78-dev  api-dev  T3-dev/api→web

$K --context "$CTX" delete -f "$M/allow-probe.yaml" --ignore-not-found >/dev/null
$K --context "$CTX" apply -f "$M/policy-or.yaml" >/dev/null
sleep 3
echo "T4 OR: namespace=prod OR app=api"
hit l78-prod probe    T4-prod/probe→web
hit l78-prod api-prod T4-prod/api→web
hit l78-dev  api-dev  T4-dev/api→web

$K --context "$CTX" delete -f "$M/policy-or.yaml" --ignore-not-found >/dev/null
$K --context "$CTX" apply -f "$M/policy-and.yaml" >/dev/null
sleep 3
echo "T5 AND: namespace=prod AND app=api"
hit l78-prod probe    T5-prod/probe→web
hit l78-prod api-prod T5-prod/api→web
hit l78-dev  api-dev  T5-dev/api→web

$K --context "$CTX" delete -f "$M/policy-and.yaml" --ignore-not-found >/dev/null
dns "T6 DNS baseline"
$K --context "$CTX" apply -f "$M/dns-deny.yaml" >/dev/null
sleep 3
dns "T6 DNS egress-denied"
$K --context "$CTX" apply -f "$M/dns-allow.yaml" >/dev/null
sleep 3
dns "T6 DNS egress-allowed-to-kube-system:53"

$K --context "$CTX" delete ns l78-prod l78-dev --ignore-not-found --wait=false >/dev/null
echo "ROLLBACK: namespaces l78-prod/l78-dev and all policies deleted; kind cluster d78 untouched"
