#!/bin/sh
# 7.24 生产版：Gateway API + NGF 2.9.2、kubectl debug 临时容器、cordon/drain/PDB、API 审计日志。
# 用法：sh production/verify.sh
# 依赖：Docker、kind v0.24.0、kubectl v1.31.0、kindest/node:v1.31.0；能访问 GitHub/ghcr.io 拉清单与镜像。
# 结束时删除 kind 集群 luban724-ops。
set -eu

NAME=luban724-ops
WORK=/opt/luban724-ops
KIND=${KIND:-kind}
KUBECTL=${KUBECTL:-kubectl}

cleanup() {
  "$KIND" delete cluster --name "$NAME" >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT
mkdir -p "$WORK/policies"

cat > "$WORK/policies/audit-policy.yaml" <<'EOF2'
apiVersion: audit.k8s.io/v1
kind: Policy
omitStages:
  - RequestReceived
rules:
  - level: RequestResponse
    verbs: ["create", "update", "patch", "delete"]
    resources:
      - group: ""
        resources: ["secrets", "pods/exec"]
  - level: Request
    verbs: ["create", "update", "patch", "delete"]
    resources:
      - group: ""
        resources: ["pods", "configmaps", "services"]
  - level: Metadata
  - level: None
    nonResourceURLs: ["/healthz*", "/readyz*", "/livez*"]
EOF2
cat > "$WORK/kind.yaml" <<EOF2
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
name: $NAME
nodes:
- role: control-plane
  extraMounts:
  - hostPath: $WORK/policies
    containerPath: /etc/kubernetes/policies
    readOnly: true
  kubeadmConfigPatches:
  - |
    kind: ClusterConfiguration
    apiServer:
      extraArgs:
        audit-log-path: /var/log/kubernetes/audit.log
        audit-policy-file: /etc/kubernetes/policies/audit-policy.yaml
        audit-log-maxsize: "10"
        audit-log-maxbackup: "1"
      extraVolumes:
      - name: audit-policies
        hostPath: /etc/kubernetes/policies
        mountPath: /etc/kubernetes/policies
        readOnly: true
        pathType: DirectoryOrCreate
      - name: audit-logs
        hostPath: /var/log/kubernetes
        mountPath: /var/log/kubernetes
        readOnly: false
        pathType: DirectoryOrCreate
EOF2
"$KIND" create cluster --config "$WORK/kind.yaml" --image kindest/node:v1.31.0 --wait 180s
export KUBECONFIG=$HOME/.kube/config

# 1. Gateway API v1.2.1 CRD + NGF 2.9.2（nodeport 版）
curl -sSL -m 60 https://github.com/kubernetes-sigs/gateway-api/releases/download/v1.2.1/standard-install.yaml -o "$WORK/gwapi.yaml"
curl -sSL -m 60 https://raw.githubusercontent.com/nginx/nginx-gateway-fabric/v2.9.2/deploy/crds.yaml -o "$WORK/ngf-crds.yaml"
curl -sSL -m 60 https://raw.githubusercontent.com/nginx/nginx-gateway-fabric/v2.9.2/deploy/nodeport/deploy.yaml -o "$WORK/ngf.yaml"
"$KUBECTL" apply --server-side -f "$WORK/gwapi.yaml" >/dev/null
"$KUBECTL" apply --server-side -f "$WORK/ngf-crds.yaml" >/dev/null
"$KUBECTL" apply --server-side -f "$WORK/ngf.yaml" >/dev/null
sleep 20
"$KUBECTL" get gatewayclass

cat > "$WORK/gw-demo.yaml" <<'EOF2'
apiVersion: v1
kind: Namespace
metadata:
  name: gw-demo
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: web-index
  namespace: gw-demo
data:
  index.html: "hello from Gateway API\n"
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: gw-demo
spec:
  replicas: 1
  selector:
    matchLabels:
      app: web
  template:
    metadata:
      labels:
        app: web
    spec:
      containers:
      - name: web
        image: nginx:1.27-alpine
        resources:
          requests: {cpu: 5m, memory: 16Mi}
          limits: {cpu: 50m, memory: 64Mi}
        volumeMounts:
        - name: html
          mountPath: /usr/share/nginx/html/index.html
          subPath: index.html
      volumes:
      - name: html
        configMap:
          name: web-index
---
apiVersion: v1
kind: Service
metadata:
  name: web
  namespace: gw-demo
spec:
  selector:
    app: web
  ports:
  - port: 80
    targetPort: 80
---
apiVersion: gateway.networking.k8s.io/v1
kind: Gateway
metadata:
  name: demo-gw
  namespace: gw-demo
spec:
  gatewayClassName: nginx
  listeners:
  - name: http
    protocol: HTTP
    port: 80
    allowedRoutes:
      namespaces:
        from: Same
---
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: web-route
  namespace: gw-demo
spec:
  parentRefs:
  - name: demo-gw
  hostnames:
  - "demo.luban.local"
  rules:
  - matches:
    - path:
        type: PathPrefix
        value: /
    backendRefs:
    - name: web
      port: 80
EOF2
"$KUBECTL" apply -f "$WORK/gw-demo.yaml" >/dev/null
sleep 12
"$KUBECTL" -n gw-demo get gateway,httproute
PORT=$("$KUBECTL" -n gw-demo get svc demo-gw-nginx -o jsonpath='{.spec.ports[0].nodePort}')
NODEIP=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$NAME-control-plane")
echo "=== Gateway 正常：Host 匹配 -> hello from Gateway API"
docker exec "$NAME-control-plane" curl -sS -m 5 -H "Host: demo.luban.local" "http://$NODEIP:$PORT/"
echo "=== Gateway 失败：Host 不匹配 -> 404"
docker exec "$NAME-control-plane" curl -sS -m 5 -o /dev/null -w "http_code=%{http_code}\n" "http://$NODEIP:$PORT/"

# 2. 临时调试容器
POD=$("$KUBECTL" -n gw-demo get pod -l app=web -o jsonpath='{.items[0].metadata.name}')
echo "=== kubectl debug 失败：target 不存在"
"$KUBECTL" -n gw-demo debug "$POD" --image=busybox:1.36 --target=nope -- true 2>&1 | tail -1 || true
echo "=== kubectl debug 正常：临时容器访问本 Pod 的 127.0.0.1"
timeout 40 "$KUBECTL" -n gw-demo debug "$POD" --image=busybox:1.36 --target=web --container=debugger -- sh -c "echo from-ephemeral; wget -qO- http://127.0.0.1/ | head -1" 2>&1 | tail -2 || true
sleep 8
"$KUBECTL" -n gw-demo logs "$POD" -c debugger 2>&1 | tail -3

# 3. cordon / drain / PDB
echo "=== cordon"
"$KUBECTL" cordon "$NAME-control-plane"
"$KUBECTL" get node
echo "=== PDB 阻断 drain"
cat > "$WORK/pdb.yaml" <<'EOF2'
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: web-pdb
  namespace: gw-demo
spec:
  minAvailable: 1
  selector:
    matchLabels:
      app: web
EOF2
"$KUBECTL" apply -f "$WORK/pdb.yaml" >/dev/null
"$KUBECTL" drain "$NAME-control-plane" --ignore-daemonsets --delete-emptydir-data --force --timeout=15s 2>&1 | grep -E "disruption budget|drained|error" | head -4 || true
"$KUBECTL" -n gw-demo delete pdb web-pdb >/dev/null
"$KUBECTL" uncordon "$NAME-control-plane" >/dev/null

# 4. API 审计日志：create secret 是否把 data 落进日志
"$KUBECTL" create secret generic audit-secret -n gw-demo --from-literal=password=super-secret-demo >/dev/null
docker exec "$NAME-control-plane" sh -c 'grep "audit-secret" /var/log/kubernetes/audit.log | tail -1' > "$WORK/secret-audit.json"
python3 - "$WORK/secret-audit.json" <<'PY'
import json,sys,base64
o=json.loads(open(sys.argv[1]).read())
print("level=",o.get("level"),"verb=",o.get("verb"),"code=",o.get("responseStatus",{}).get("code"))
data=(o.get("requestObject") or {}).get("data",{})
print("requestObject.data=",data)
for k,v in data.items():
    print("decoded",k,"=",base64.b64decode(v).decode())
PY
