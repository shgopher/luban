#!/usr/bin/env bash
# 在已有 k3s + Chaos Mesh v2.8.8 的集群上跑本节生产版；只操作 prod / chaos-mesh 两个 namespace。
set -euo pipefail
KUBECTL=${KUBECTL:-kubectl}
DIR=$(cd "$(dirname "$0")" && pwd)

$KUBECTL create namespace prod --dry-run=client -o yaml | $KUBECTL apply -f -
$KUBECTL -n prod apply -f - <<'YAML'
apiVersion: apps/v1
kind: Deployment
metadata:
  name: nginx
spec:
  replicas: 1
  selector:
    matchLabels: {app: nginx}
  template:
    metadata:
      labels: {app: nginx}
    spec:
      containers:
        - name: nginx
          image: nginx:1.27-alpine
          ports: [{containerPort: 80}]
---
apiVersion: v1
kind: Service
metadata:
  name: nginx
spec:
  selector: {app: nginx}
  ports: [{port: 80, targetPort: 80}]
YAML
$KUBECTL -n prod wait --for=condition=Available deploy/nginx --timeout=120s
$KUBECTL -n prod apply -f - <<'YAML'
apiVersion: v1
kind: Pod
metadata:
  name: curl
  labels: {app: curl}
spec:
  containers:
    - name: curl
      image: curlimages/curl:8.11.1
      command: ["sleep", "3600"]
YAML
$KUBECTL -n prod wait --for=condition=Ready pod/curl --timeout=120s

measure() {
  $KUBECTL -n prod exec curl -- sh -c '
    curl -s -o /dev/null http://nginx.prod.svc.cluster.local
    for i in $(seq 1 10); do
      curl -s -o /dev/null -w "%{time_total}\n" http://nginx.prod.svc.cluster.local
    done'
}

echo "== 1. 基线 =="; measure
echo "== 2. 注入 200ms 延迟 =="
$KUBECTL apply -f "$DIR/chaos/order-delay.yaml"
sleep 5
$KUBECTL -n chaos-mesh get networkchaos order-delay -o jsonpath='{.status.conditions}{"\n"}'
measure
echo "== 3. 删 CR 恢复 =="
$KUBECTL delete -f "$DIR/chaos/order-delay.yaml"
sleep 5
measure
echo "== 4. 错 selector：没有选中 Pod =="
$KUBECTL apply -f "$DIR/chaos/wrong-selector.yaml"
sleep 5
$KUBECTL -n chaos-mesh get networkchaos order-delay -o jsonpath='{.status.conditions}{"\n"}'
$KUBECTL -n chaos-mesh describe networkchaos order-delay | tail -6
$KUBECTL -n prod exec curl -- sh -c 'for i in 1 2 3; do curl -s -o /dev/null -w "%{time_total}\n" http://nginx.prod.svc.cluster.local; done'
$KUBECTL delete -f "$DIR/chaos/wrong-selector.yaml"
