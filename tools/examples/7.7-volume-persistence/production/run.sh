#!/usr/bin/env bash
set -eu

R=${LUBAN77_ROOT:-/root/luban77-verify-20261215}
BIN=$R/bin
HERE=$(cd "$(dirname "$0")" && pwd)
M=$HERE/../manifests
export PATH="$BIN:$PATH"
export KUBECONFIG="$R/kubeconfig"

say() { printf '\n=== %s ===\n' "$*"; }

wait_bound() {
  ns=$1; name=$2; i=0
  while [ "$i" -lt 90 ]; do
    phase=$(kubectl -n "$ns" get pvc "$name" -o jsonpath='{.status.phase}' 2>/dev/null || true)
    if [ "$phase" = "Bound" ]; then
      printf 'BOUND %s after %ss\n' "$name" "$i"
      return 0
    fi
    i=$((i + 1))
    sleep 1
  done
  kubectl -n "$ns" describe pvc "$name"
  return 1
}

wait_ready() {
  kubectl -n l77-demo wait --for=condition=Ready "pod/$1" --timeout=180s
}

say 'ENV 远程 Ubuntu + kind + kubectl 版本'
cat /etc/os-release | head -2
uname -r
"$BIN/kind" version
kubectl version --client --output=yaml | sed -n '1,14p'

say 'CLUSTER 只建自建集群 d77'
if "$BIN/kind" get clusters | grep -qx d77; then
  "$BIN/kind" delete cluster --name d77
fi
env -u HTTP_PROXY -u HTTPS_PROXY -u http_proxy -u https_proxy -u ALL_PROXY -u all_proxy \
  "$BIN/kind" create cluster --name d77 --image kindest/node:v1.31.0 --wait 240s
kubectl get nodes -o wide
kubectl get sc standard -o custom-columns=NAME:.metadata.name,PROVISIONER:.provisioner,BIND:.volumeBindingMode,RECLAIM:.reclaimPolicy

kubectl create ns l77-demo

say 'FAIL-1 storageClassName 写错：PVC 卡在 Pending'
kubectl apply -f "$M/pvc-bad.yaml"
i=0
while [ "$i" -lt 40 ]; do
  if kubectl -n l77-demo describe pvc pvc-bad 2>/dev/null | grep -q 'not found'; then break; fi
  i=$((i + 1))
  sleep 1
done
kubectl -n l77-demo get pvc pvc-bad
kubectl -n l77-demo describe pvc pvc-bad | sed -n '/Events:/,$p' | tail -8

say 'ROLLBACK-1 改成存在的 standard 后绑定'
kubectl -n l77-demo delete pvc pvc-bad --wait=false
sed 's/no-such-sc/standard/' "$M/pvc-bad.yaml" | kubectl apply -f -
kubectl apply -f "$M/pod-badfix.yaml"
wait_ready badfix
wait_bound l77-demo pvc-bad
kubectl -n l77-demo get pvc pvc-bad

say 'DC-1 同一个 Pod 里 PVC 与 emptyDir 的生命周期差别'
kubectl apply -f "$M/pvc-good.yaml"
kubectl apply -f "$M/pod-writer.yaml"
wait_ready writer
wait_bound l77-demo pvc-good
kubectl -n l77-demo exec writer -- sh -c 'echo luban77-marker > /data/marker; echo luban77-cache > /cache/marker; echo WRITE_OK; cat /data/marker; cat /cache/marker'
kubectl -n l77-demo delete pod writer --wait=true
kubectl apply -f "$M/pod-writer.yaml"
wait_ready writer
kubectl -n l77-demo exec writer -- sh -c 'echo AFTER_RECREATE; cat /data/marker; if [ -f /cache/marker ]; then cat /cache/marker; else echo CACHE_GONE; fi'

say 'DC-2 StatefulSet 序号 PVC：删 Pod 接回原盘，缩容不删盘'
kubectl apply -f "$M/sts-web.yaml"
wait_ready web-0
wait_ready web-1
kubectl -n l77-demo exec web-0 -- sh -c 'echo web-0 > /data/whoami; cat /data/whoami'
kubectl -n l77-demo exec web-1 -- sh -c 'echo web-1 > /data/whoami; cat /data/whoami'
kubectl -n l77-demo delete pod web-0 --wait=true
wait_ready web-0
kubectl -n l77-demo exec web-0 -- cat /data/whoami
kubectl -n l77-demo scale sts web --replicas 1
kubectl -n l77-demo wait --for=delete pod/web-1 --timeout=120s
kubectl -n l77-demo get pvc -o custom-columns=NAME:.metadata.name,STATUS:.status.phase,CAPACITY:.status.capacity.storage
kubectl -n l77-demo scale sts web --replicas 2
wait_ready web-1
kubectl -n l77-demo exec web-1 -- cat /data/whoami

say 'DC-3 Retain：删 PVC 后 PV 仍是 Released，盘上数据还在'
kubectl apply -f "$M/sc-retain.yaml"
kubectl apply -f "$M/pvc-retain.yaml"
kubectl apply -f "$M/pod-keep.yaml"
wait_ready keep-writer
wait_bound l77-demo keep
PV=$(kubectl -n l77-demo get pvc keep -o jsonpath='{.spec.volumeName}')
kubectl -n l77-demo exec keep-writer -- sh -c 'echo retain-marker > /data/marker; cat /data/marker'
kubectl -n l77-demo delete pod keep-writer --wait=true
kubectl -n l77-demo delete pvc keep --wait=true
kubectl get pv "$PV" -o custom-columns=NAME:.metadata.name,CLAIM:.spec.claimRef.name,RECLAIM:.spec.persistentVolumeReclaimPolicy,PHASE:.status.phase
PATH_ON_NODE=$(kubectl get pv "$PV" -o jsonpath='{.spec.local.path}{.spec.hostPath.path}')
if [ -n "$PATH_ON_NODE" ]; then
  docker exec d77-control-plane sh -c "ls -ld '$PATH_ON_NODE'; cat '$PATH_ON_NODE/marker'"
fi

say 'DC-4 默认 Delete：删 PVC 后动态 PV 消失'
kubectl -n l77-demo delete pod writer --wait=true
kubectl -n l77-demo delete pvc pvc-good --wait=true
i=0
while [ "$i" -lt 30 ]; do
  if ! kubectl get pv 2>/dev/null | grep -q pvc-good; then break; fi
  i=$((i + 1))
  sleep 1
done
if kubectl get pv | grep -q pvc-good; then kubectl get pv | grep pvc-good; else printf 'PV_GONE pvc-good\n'; fi

say 'FAIL-2 StorageClass 没开 allowVolumeExpansion：扩容被拒'
kubectl apply -f "$M/sc-noexpand.yaml"
kubectl apply -f "$M/pvc-noexpand.yaml"
kubectl apply -f "$M/pod-noexpand.yaml"
wait_ready noexpand-user
wait_bound l77-demo noexpand
set +e
OUT=$(kubectl -n l77-demo patch pvc noexpand --type merge -p '{"spec":{"resources":{"requests":{"storage":"4Gi"}}}}' 2>&1)
RC=$?
set -e
printf 'patch rc=%s\n%s\n' "$RC" "$OUT"
kubectl -n l77-demo describe pvc noexpand | sed -n '/Conditions:/,/Events:/p' | tail -12

say 'CLEAN 可退：只删自建命名空间与自建集群'
kubectl delete ns l77-demo --wait=true
kubectl delete sc l77-retain l77-noexpand --wait=true
"$BIN/kind" delete cluster --name d77
"$BIN/kind" get clusters
