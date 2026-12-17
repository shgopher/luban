#!/bin/sh
# 7.23 生产版：metrics-server + HPA + VPA（kind 单节点）。
# 用法：sh production/verify.sh
# 依赖：Docker、kind v0.24.0、kubectl v1.31.0、kindest/node:v1.31.0、helm v3.16.2（VPA chart 5.2.2）。
# 注意：测试机为 1 核 2G，HPA 目标 request 写成 5m、VPA 只起 recommender，才能排进节点；
#       正常多核集群不需要调这么小。脚本结束删除 kind 集群 luban723-auto。
set -eu

NAME=luban723-auto
WORK=/opt/luban723-auto
KIND=${KIND:-kind}
KUBECTL=${KUBECTL:-kubectl}
HELM=${HELM:-helm}

cleanup() {
  "$KIND" delete cluster --name "$NAME" >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT
mkdir -p "$WORK"

cat > "$WORK/kind.yaml" <<EOF2
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
name: $NAME
EOF2
"$KIND" create cluster --config "$WORK/kind.yaml" --image kindest/node:v1.31.0 --wait 180s
export KUBECONFIG=$HOME/.kube/config

# 1. metrics-server v0.9.1（kind 的 kubelet 证书要加 --kubelet-insecure-tls）
curl -sSL -m 60 https://github.com/kubernetes-sigs/metrics-server/releases/latest/download/components.yaml -o "$WORK/metrics.yaml"
sed -i "/--kubelet-preferred-address-types=InternalIP/a\\        - --kubelet-insecure-tls" "$WORK/metrics.yaml"
"$KUBECTL" apply -f "$WORK/metrics.yaml" >/dev/null
"$KUBECTL" -n kube-system rollout status deploy/metrics-server --timeout=120s
sleep 15
"$KUBECTL" top nodes

# 2. HPA 正常路径 + 缺 request 失败路径
cat > "$WORK/demo.yaml" <<'EOF2'
apiVersion: v1
kind: Namespace
metadata:
  name: auto-demo
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: cpu-burner
  namespace: auto-demo
spec:
  replicas: 1
  selector:
    matchLabels:
      app: cpu-burner
  template:
    metadata:
      labels:
        app: cpu-burner
    spec:
      containers:
      - name: burner
        image: busybox:1.36
        command: ["sh", "-c", "while :; do :; done"]
        resources:
          requests: {cpu: 5m, memory: 64Mi}
          limits: {cpu: 10m, memory: 64Mi}
---
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: cpu-burner
  namespace: auto-demo
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: cpu-burner
  minReplicas: 1
  maxReplicas: 4
  metrics:
  - type: Resource
    resource:
      name: cpu
      target:
        type: Utilization
        averageUtilization: 50
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: no-request
  namespace: auto-demo
spec:
  replicas: 1
  selector:
    matchLabels:
      app: no-request
  template:
    metadata:
      labels:
        app: no-request
    spec:
      containers:
      - name: app
        image: busybox:1.36
        command: ["sh", "-c", "sleep 3600"]
---
apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata:
  name: no-request
  namespace: auto-demo
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: no-request
  minReplicas: 1
  maxReplicas: 3
  metrics:
  - type: Resource
    resource:
      name: cpu
      target:
        type: Utilization
        averageUtilization: 50
EOF2
"$KUBECTL" apply -f "$WORK/demo.yaml"
sleep 55
echo "=== HPA"
"$KUBECTL" -n auto-demo get hpa
echo "=== 缺 request 的 HPA events"
"$KUBECTL" -n auto-demo describe hpa no-request | tail -12
echo "=== 正常 HPA describe"
"$KUBECTL" -n auto-demo describe hpa cpu-burner | tail -18
"$KUBECTL" -n auto-demo get deploy
"$KUBECTL" delete ns auto-demo --wait=false >/dev/null

# 3. VPA chart（Off 模式只推荐不改 Pod）
if [ -x "$HELM" ] || command -v helm >/dev/null 2>&1; then
  "$HELM" repo add fairwinds-stable https://charts.fairwinds.com/stable >/dev/null 2>&1 || true
  "$HELM" repo update >/dev/null 2>&1
  "$HELM" install vpa fairwinds-stable/vpa -n vpa --create-namespace --version 5.2.2 >/dev/null
  sleep 8
  # 1 核测试机：只留 recommender，且 request 降到 20m
  "$KUBECTL" -n vpa scale deploy vpa-admission-controller --replicas=0 >/dev/null 2>&1 || true
  "$KUBECTL" -n vpa scale deploy vpa-updater --replicas=0 >/dev/null 2>&1 || true
  "$KUBECTL" -n vpa patch deploy vpa-recommender --type=json \
    -p='[{"op":"replace","path":"/spec/template/spec/containers/0/resources/requests/cpu","value":"20m"}]' >/dev/null 2>&1 || true
  "$KUBECTL" -n vpa scale deploy vpa-recommender --replicas=1 >/dev/null 2>&1 || true
  "$KUBECTL" -n vpa rollout status deploy/vpa-recommender --timeout=90s || true
  cat > "$WORK/vpa.yaml" <<'EOF2'
apiVersion: v1
kind: Namespace
metadata:
  name: vpa-demo
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: vpa-target
  namespace: vpa-demo
spec:
  replicas: 1
  selector:
    matchLabels:
      app: vpa-target
  template:
    metadata:
      labels:
        app: vpa-target
    spec:
      containers:
      - name: app
        image: busybox:1.36
        command: ["sh", "-c", "while :; do :; done"]
        resources:
          requests: {cpu: 5m, memory: 32Mi}
          limits: {cpu: 80m, memory: 64Mi}
---
apiVersion: autoscaling.k8s.io/v1
kind: VerticalPodAutoscaler
metadata:
  name: vpa-target
  namespace: vpa-demo
spec:
  targetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: vpa-target
  updatePolicy:
    updateMode: "Off"
EOF2
  "$KUBECTL" apply -f "$WORK/vpa.yaml"
  sleep 75
  "$KUBECTL" -n vpa-demo get vpa
  "$KUBECTL" -n vpa-demo describe vpa vpa-target | sed -n '/Recommendation:/,/Conditions:/p'
else
  echo "未找到 helm，跳过 VPA 安装（chart 见正文）"
fi
