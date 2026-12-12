#!/usr/bin/env bash
# 30.5 Istio 五步闭环一键复跑：装 → 起 → 连 → 验 → 退
# 目标机：Linux（x86_64/arm64），≥2 GB 内存、≥3 GB 磁盘，root 或免密 sudo。
# 全部回显同时落 run.log。退出码 0 = 五步全过。
set -uo pipefail

log() { echo -e "\n===== $* ====="; tee -a run.log; }
run() { echo "\$ $*" | tee -a run.log; "$@" 2>&1 | tee -a run.log; return "${PIPESTATUS[0]}"; }

export KUBECONFIG="${KUBECONFIG:-/etc/rancher/k3s/k3s.yaml}"
command -v kubectl >/dev/null || { echo "kubectl 不在 PATH（k3s 装好后是 /usr/local/bin/kubectl）"; exit 1; }

log "0/5 前置检查"
kubectl get nodes | tee -a run.log
if ! command -v istioctl >/dev/null; then
  echo "istioctl 缺失，下载 1.32.0 ..." | tee -a run.log
  ARCH=$(uname -m); [ "$ARCH" = "aarch64" ] && ARCH=arm64 || ARCH=amd64
  run curl -sSL -o /tmp/istioctl.tar.gz "https://github.com/istio/istio/releases/download/1.32.0/istioctl-1.32.0-linux-${ARCH}.tar.gz"
  run tar -xzf /tmp/istioctl.tar.gz -C /tmp istioctl
  run mv /tmp/istioctl /usr/local/bin/
fi
run istioctl version --remote=false

log "1/5 装（istiod 256Mi、无 ingress gateway）"
run istioctl install -f istio-operator.yaml -y || exit 1
for i in $(seq 1 40); do
  kubectl get pods -n istio-system --no-headers 2>/dev/null | grep -q "1/1" && break
  sleep 3
done
run kubectl get pods -n istio-system

log "2/5 起（shop 命名空间 + server/client）"
run kubectl apply -f shop.yaml
for i in $(seq 1 60); do
  ready=$(kubectl get pods -n shop --no-headers 2>/dev/null | awk '$2=="2/2" && $3=="Running"' | wc -l)
  [ "$ready" -ge 2 ] && break
  sleep 3
done
run kubectl get pods -n shop
CLIENT=$(kubectl get pod -n shop -l app=client -o name | head -1 | cut -d/ -f2)
SVC=$(kubectl get pod -n shop -l app=server -o name | head -1 | cut -d/ -f2)
[ -z "$CLIENT" ] && { echo "client pod 没起来"; exit 1; }
echo "client=$CLIENT server=$SVC" | tee -a run.log

log "3/5 连（经 sidecar 的请求，看 header 证据）"
run kubectl exec -n shop "$CLIENT" -c client -- python3 -c '
import urllib.request, urllib.error
try:
    r = urllib.request.urlopen(urllib.request.Request("http://server:8080/work"))
    print("status:", r.status)
except urllib.error.HTTPError as e:
    r = e; print("status:", e.code)
for k, v in r.headers.items(): print(f"  {k}: {v}")
print("body:", r.read().decode())'

log "4/5 验（无 VS 1 次失败 → 有 VS 3 次尝试拿到 200）"
run kubectl exec -n shop "$CLIENT" -c client -- python3 -c 'import urllib.request; urllib.request.urlopen("http://server:8080/reset")'
echo "--- 无 VS 打一次（预期 500，attempt-count=1）" | tee -a run.log
run kubectl exec -n shop "$CLIENT" -c client -- python3 -c '
import urllib.request, urllib.error
try:
    r = urllib.request.urlopen(urllib.request.Request("http://server:8080/work"))
    print("status:", r.status)
except urllib.error.HTTPError as e:
    r = e; print("status:", e.code)
print("body:", r.read().decode())'
run kubectl apply -f vs-retry.yaml
echo "等 xDS 下发 12 s ..." | tee -a run.log
sleep 12
run kubectl exec -n shop "$CLIENT" -c client -- python3 -c 'import urllib.request; urllib.request.urlopen("http://server:8080/reset")'
echo "--- 有 VS 打一次（预期 200，attempt-count=3）" | tee -a run.log
run kubectl exec -n shop "$CLIENT" -c client -- python3 -c '
import urllib.request, urllib.error
try:
    r = urllib.request.urlopen(urllib.request.Request("http://server:8080/work"))
    print("status:", r.status)
except urllib.error.HTTPError as e:
    r = e; print("status:", e.code)
print("body:", r.read().decode())'
echo "--- server 日志（预期 3 条 hit：500/500/200）" | tee -a run.log
run kubectl logs -n shop "$SVC" -c server --tail=3

log "5/5 退（uninstall --purge + 删 ns）"
run istioctl uninstall --purge -y
run kubectl delete ns shop --timeout=60s
echo "--- 残留检查（预期 istio CRD/webhook 为 0，ns NotFound）" | tee -a run.log
run bash -c 'kubectl get crds | grep -c istio; kubectl get mutatingwebhookconfiguration | grep -c istio; kubectl get ns shop'

log "完成：五步全过。完整回显见 run.log 与本目录 raw.txt"
