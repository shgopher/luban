#!/bin/sh
# 7.22 生产版：PodSecurity（baseline / restricted）+ securityContext + imagePullSecrets。
# 用法：sh production/verify.sh
# 依赖：Docker、kind v0.24.0、kubectl v1.31.0、kindest/node:v1.31.0、
#       registry:2.8.3、httpd:2.4-alpine、busybox:1.36。
# 会新建 kind 集群 luban722、registry 容器与命名空间，结束时清理。
set -eu

NAME=luban722
REG=luban722-registry
WORK=/opt/luban722
KIND=${KIND:-kind}
KUBECTL=${KUBECTL:-kubectl}

cleanup() {
  "$KIND" delete cluster --name "$NAME" >/dev/null 2>&1 || true
  docker rm -f "$REG" >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

mkdir -p "$WORK/auth"
cat > "$WORK/kind.yaml" <<EOF
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
name: $NAME
containerdConfigPatches:
- |-
  [plugins."io.containerd.grpc.v1.cri".registry.mirrors."$REG:5000"]
    endpoint = ["http://$REG:5000"]
EOF
"$KIND" create cluster --config "$WORK/kind.yaml" --image kindest/node:v1.31.0 --wait 180s
export KUBECONFIG=$HOME/.kube/config

# 带 htpasswd 认证的本地 registry
docker run --rm httpd:2.4-alpine htpasswd -Bbn demo Luban720pass > "$WORK/auth/htpasswd"
docker run -d --name "$REG" --network kind -p 127.0.0.1:5000:5000 \
  -v "$WORK/auth":/auth -e REGISTRY_AUTH=htpasswd \
  -e REGISTRY_AUTH_HTPASSWD_REALM="Luban Registry" \
  -e REGISTRY_AUTH_HTPASSWD_PATH=/auth/htpasswd registry:2.8.3 >/dev/null
sleep 2
docker tag busybox:1.36 127.0.0.1:5000/demo/busybox:1.0
docker login 127.0.0.1:5000 -u demo -p Luban720pass >/dev/null
docker push 127.0.0.1:5000/demo/busybox:1.0 >/dev/null
docker exec "$NAME-control-plane" crictl pull busybox:1.36 >/dev/null

cat > "$WORK/privileged.yaml" <<'EOF'
apiVersion: v1
kind: Pod
metadata: {name: privileged-pod}
spec:
  containers:
  - name: app
    image: busybox:1.36
    command: ["sleep", "3600"]
    securityContext: {privileged: true}
EOF
cat > "$WORK/plain.yaml" <<'EOF'
apiVersion: v1
kind: Pod
metadata: {name: plain-pod}
spec:
  containers:
  - name: app
    image: busybox:1.36
    command: ["sleep", "3600"]
EOF
cat > "$WORK/restricted-good.yaml" <<'EOF'
apiVersion: v1
kind: Pod
metadata: {name: restricted-good}
spec:
  securityContext:
    runAsNonRoot: true
    runAsUser: 10001
    seccompProfile: {type: RuntimeDefault}
  containers:
  - name: app
    image: busybox:1.36
    command: ["sleep", "3600"]
    securityContext:
      allowPrivilegeEscalation: false
      readOnlyRootFilesystem: true
      capabilities: {drop: ["ALL"]}
EOF
cat > "$WORK/pull.yaml" <<EOF
apiVersion: v1
kind: Pod
metadata: {name: pull-with-secret}
spec:
  imagePullSecrets:
  - name: regcred
  containers:
  - name: app
    image: $REG:5000/demo/busybox:1.0
    command: ["sleep", "3600"]
EOF
cat > "$WORK/pull-no-secret.yaml" <<EOF
apiVersion: v1
kind: Pod
metadata: {name: pull-no-secret}
spec:
  containers:
  - name: app
    image: $REG:5000/demo/busybox:1.0
    command: ["sleep", "3600"]
EOF

"$KUBECTL" create ns luban722
"$KUBECTL" label ns luban722 pod-security.kubernetes.io/enforce=baseline pod-security.kubernetes.io/warn=restricted
echo "=== baseline 拒 privileged"
"$KUBECTL" -n luban722 apply -f "$WORK/privileged.yaml" 2>&1 || true
echo "=== baseline 放行普通 Pod（restricted 警告）"
"$KUBECTL" -n luban722 apply -f "$WORK/plain.yaml" 2>&1 || true
"$KUBECTL" label ns luban722 --overwrite pod-security.kubernetes.io/enforce=restricted 2>&1 || true
echo "=== restricted 放行补齐 securityContext 的 Pod"
"$KUBECTL" -n luban722 apply -f "$WORK/restricted-good.yaml"
sleep 4
"$KUBECTL" -n luban722 get pods -o wide
"$KUBECTL" -n luban722 exec restricted-good -- id
echo "=== imagePullSecrets"
"$KUBECTL" -n luban722 apply -f "$WORK/pull-no-secret.yaml"
"$KUBECTL" -n luban722 create secret docker-registry regcred \
  --docker-server="$REG:5000" --docker-username=demo --docker-password=Luban720pass
"$KUBECTL" -n luban722 apply -f "$WORK/pull.yaml"
sleep 5
"$KUBECTL" -n luban722 get pods -o wide
"$KUBECTL" -n luban722 describe pod pull-no-secret | sed -n '/Events:/,$p' | tail -6 || true