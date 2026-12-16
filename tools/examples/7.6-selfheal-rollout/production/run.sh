#!/usr/bin/env bash
# 远程 kind v1.31.0 真集群验证 7.6：自愈 / 探针 / 滚动 / 失败中间态 / 回滚 / pause / 零 502。
# 只删本脚本自建的 namespace 与镜像；集群 d76 由 cleanup.sh 单独删。
set -eu
R=/root/luban76-verify-20261215
export PATH="$R/bin:$PATH"
export KUBECONFIG=/root/.kube/config
K=kubectl
NS=l76
say() { echo; echo "===== $* ====="; }

say 环境
"$K" version --output=yaml | head -8
"$K" get nodes -o wide

say 构建静态服务镜像并载入 kind
cd "$R"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o server server.go
docker build -q -t web:1.4.2 --build-arg VERSION=1.4.2 -f web.Dockerfile .
docker build -q -t web:1.5.0 --build-arg VERSION=1.5.0 -f web.Dockerfile .
kind load docker-image web:1.4.2 web:1.5.0 --name d76

say 写清单
cat > deploy.yaml <<'YAML'
apiVersion: v1
kind: Namespace
metadata: {name: l76}
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: web, namespace: l76}
spec:
  replicas: 3
  revisionHistoryLimit: 5
  progressDeadlineSeconds: 30
  minReadySeconds: 1
  strategy:
    type: RollingUpdate
    rollingUpdate: {maxSurge: 25%, maxUnavailable: 0}
  selector: {matchLabels: {app: web}}
  template:
    metadata: {labels: {app: web}}
    spec:
      terminationGracePeriodSeconds: 30
      containers:
        - name: web
          image: web:1.4.2
          imagePullPolicy: IfNotPresent
          ports: [{containerPort: 8080}]
          env: [{name: VERSION, value: "1.4.2"}]
          readinessProbe:
            httpGet: {path: /readyz, port: 8080}
            periodSeconds: 2
            failureThreshold: 2
          livenessProbe:
            httpGet: {path: /livez, port: 8080}
            periodSeconds: 2
            failureThreshold: 3
          lifecycle:
            preStop:
              exec: {command: ["/server", "sleep"]}
YAML
cat > svc.yaml <<'YAML'
apiVersion: v1
kind: Service
metadata: {name: web, namespace: l76}
spec:
  selector: {app: web}
  ports: [{port: 80, targetPort: 8080}]
---
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata: {name: web, namespace: l76}
spec:
  minAvailable: 2
  selector: {matchLabels: {app: web}}
YAML
"$K" apply -f deploy.yaml
"$K" apply -f svc.yaml
"$K" -n "$NS" rollout status deploy/web --timeout=90s
say 初始状态
"$K" -n "$NS" get deploy web -o custom-columns='NAME:.metadata.name,DESIRED:.spec.replicas,UP-TO-DATE:.status.updatedReplicas,READY:.status.readyReplicas,AVAILABLE:.status.availableReplicas'
"$K" -n "$NS" get rs -o custom-columns='NAME:.metadata.name,DESIRED:.spec.replicas,READY:.status.readyReplicas'
"$K" -n "$NS" get pod -o wide
"$K" -n "$NS" rollout history deploy/web

say 自愈-1 删掉一个 Pod 后 ReplicaSet 补回
OLD=$("$K" -n "$NS" get pod -l app=web -o jsonpath='{.items[0].metadata.name}')
echo "deleted=$OLD"
"$K" -n "$NS" delete pod "$OLD" >/dev/null
"$K" -n "$NS" get pod -o wide
sleep 12
"$K" -n "$NS" get pod -o wide
"$K" -n "$NS" get rs -o custom-columns='NAME:.metadata.name,DESIRED:.spec.replicas,READY:.status.readyReplicas'

say 自愈-2 liveness 触发容器重启
POD=$("$K" -n "$NS" get pod -l app=web -o jsonpath='{.items[0].metadata.name}')
"$K" -n "$NS" port-forward "pod/$POD" 18081:8080 >/dev/null 2>&1 & PF1=$!
sleep 2
curl -s --noproxy '*' http://127.0.0.1:18081/crash || true
sleep 8
"$K" -n "$NS" get pod -o custom-columns='NAME:.metadata.name,READY:.status.phase,RESTARTS:.status.containerStatuses[0].restartCount'
"$K" -n "$NS" describe pod "$POD" | grep -E 'Liveness probe failed|Restarting container|Events:' | head -5
kill "$PF1" 2>/dev/null || true

say 自愈-3 readiness 失败只摘 Endpoint 不重启
POD=$("$K" -n "$NS" get pod -l app=web -o jsonpath='{.items[0].metadata.name}')
"$K" -n "$NS" port-forward "pod/$POD" 18082:8080 >/dev/null 2>&1 & PF2=$!
sleep 2
curl -s --noproxy '*' http://127.0.0.1:18082/unready || true
sleep 5
"$K" -n "$NS" get endpointslice -o custom-columns='NAME:.metadata.name,READY:.endpoints[*].conditions.ready,ADDRESSES:.endpoints[*].addresses'
"$K" -n "$NS" get pod "$POD" -o custom-columns='NAME:.metadata.name,RESTARTS:.status.containerStatuses[0].restartCount'
curl -s --noproxy '*' http://127.0.0.1:18082/ready >/dev/null
kill "$PF2" 2>/dev/null || true
sleep 3

say 滚动更新 1.4.2 -＞ 1.5.0
"$K" -n "$NS" set image deploy/web web=web:1.5.0 >/dev/null
for i in 1 2 3 4 5 6 7 8; do
  echo "--- t=${i} ---"
  "$K" -n "$NS" get deploy web -o custom-columns='UPDATED:.status.updatedReplicas,READY:.status.readyReplicas,AVAILABLE:.status.availableReplicas'
  "$K" -n "$NS" get rs -o custom-columns='NAME:.metadata.name,DESIRED:.spec.replicas,READY:.status.readyReplicas'
  sleep 2
done
"$K" -n "$NS" rollout status deploy/web --timeout=90s
"$K" -n "$NS" describe deploy web | grep 'ScalingReplicaSet' | head -6
"$K" -n "$NS" rollout history deploy/web

say 失败发布不会自动回滚（坏 tag + 30 秒 deadline）
"$K" -n "$NS" set image deploy/web web=web:9.9.9 >/dev/null
sleep 45
"$K" -n "$NS" get rs -o custom-columns='NAME:.metadata.name,DESIRED:.spec.replicas,READY:.status.readyReplicas'
"$K" -n "$NS" get pod -o custom-columns='NAME:.metadata.name,STATUS:.status.phase,REASON:.status.containerStatuses[0].state.waiting.reason'
"$K" -n "$NS" describe deploy web | sed -n '/Conditions:/,/^$/p'
echo -n "condition types: "
"$K" -n "$NS" get deploy web -o jsonpath='{range .status.conditions[*]}{.type}={.reason} {end}'; echo
echo -n "template image after deadline: "
"$K" -n "$NS" get deploy web -o jsonpath='{.spec.template.spec.containers[0].image}'; echo

say 回滚到 revision 2（revision 继续加）
"$K" -n "$NS" rollout undo deploy/web --to-revision=2 >/dev/null
"$K" -n "$NS" rollout status deploy/web --timeout=120s
"$K" -n "$NS" rollout history deploy/web
"$K" -n "$NS" get rs -o custom-columns='NAME:.metadata.name,DESIRED:.spec.replicas,READY:.status.readyReplicas'
echo -n "template image after undo: "
"$K" -n "$NS" get deploy web -o jsonpath='{.spec.template.spec.containers[0].image}'; echo

say pause / resume 把三次修改合成一次滚动
RS_BEFORE=$("$K" -n "$NS" get rs -l app=web -o name | wc -l)
"$K" -n "$NS" rollout pause deploy/web >/dev/null
sleep 3
"$K" -n "$NS" set image deploy/web web=web:1.4.2 >/dev/null
"$K" -n "$NS" set resources deploy/web -c web --requests=cpu=10m >/dev/null
"$K" -n "$NS" set env deploy/web MODE=test >/dev/null
sleep 3
RS_PAUSED=$("$K" -n "$NS" get rs -l app=web -o name | wc -l)
echo "rs before=$RS_BEFORE rs while paused=$RS_PAUSED"
"$K" -n "$NS" rollout resume deploy/web >/dev/null
"$K" -n "$NS" rollout status deploy/web --timeout=120s
RS_AFTER=$("$K" -n "$NS" get rs -l app=web -o name | wc -l)
echo "rs after resume=$RS_AFTER"
"$K" -n "$NS" rollout history deploy/web

say 零 502：删 Pod 期间每 0.2 秒请求 Service
echo -n "precheck port 18086 before forward: "
curl -s --noproxy '*' -o /dev/null -w '%{http_code}\n' --max-time 1 http://127.0.0.1:18086/ || echo 000
"$K" -n "$NS" port-forward svc/web 18086:80 >/dev/null 2>&1 & PF3=$!
sleep 3
echo -n "precheck through port-forward: "
curl -s --noproxy '*' -w ' [%{http_code}]\n' --max-time 2 http://127.0.0.1:18086/
: > "$R/codes.txt"
for i in $(seq 1 90); do
  curl -s --noproxy '*' -o /dev/null -w '%{http_code}\n' --max-time 2 http://127.0.0.1:18086/ >> "$R/codes.txt" || echo 000 >> "$R/codes.txt"
  sleep 0.2
done & LOOP=$!
sleep 1
POD=$("$K" -n "$NS" get pod -l app=web -o jsonpath='{.items[0].metadata.name}')
echo "deleting=$POD"
"$K" -n "$NS" delete pod "$POD" >/dev/null
wait "$LOOP"
echo "http status counts:"
sort "$R/codes.txt" | uniq -c
kill "$PF3" 2>/dev/null || true

say 清理自建 namespace 与镜像
"$K" delete ns "$NS" >/dev/null
docker rmi -f web:1.4.2 web:1.5.0 >/dev/null 2>&1 || true
"$K" get ns | grep -E '^l76 ' || echo 'namespace l76 removed'
echo DONE
