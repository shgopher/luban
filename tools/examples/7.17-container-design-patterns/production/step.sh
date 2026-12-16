#!/bin/bash
# 生产版分段验证：每段一个 step，独立 ssh 调用，避免整脚本超时。
# 用法：bash step.sh <step>   step ∈ {env, init, initfail, sidecar, ambassador, adapter, cleanup}
set -eu
K="docker exec -i d78-control-plane kubectl"
NS=luban717
STEP="${1:?need step}"

say(){ echo; echo "### $*"; }
k(){ $K -n "$NS" "$@"; }
wait_phase(){
  local pod="$1" want="$2" n="${3:-60}"
  for i in $(seq 1 "$n"); do
    local p; p=$($K -n "$NS" get pod "$pod" -o jsonpath='{.status.phase}' 2>/dev/null || true)
    [ "$p" = "$want" ] && { echo "  $pod -> $want (wait ${i}s)"; return 0; }
    sleep 1
  done
  echo "  $pod NOT $want after ${n}s"
}

case "$STEP" in
env)
  say "0. 环境"
  $K version --client 2>&1 | head -2
  $K get nodes -o wide 2>&1 | head -3
  say "1. 幂等：删自建命名空间后重建（只删 luban717）"
  $K delete ns "$NS" --wait=false >/dev/null 2>&1 || true
  for i in $(seq 1 30); do $K get ns "$NS" >/dev/null 2>&1 || break; sleep 1; done
  $K create ns "$NS" 2>&1
  ;;
init)
  say "2. Init Container：两个闸门按序执行，共享卷传递 WAR"
  cat <<'EOF' | k apply -f -
apiVersion: v1
kind: Pod
metadata: {name: init-ok}
spec:
  restartPolicy: Never
  initContainers:
    - {name: fetch-war, image: busybox:1.36, command: ["sh","-c","echo WAR-BYTES > /app/sample.war; echo FETCHED"], volumeMounts: [{name: app, mountPath: /app}]}
    - {name: check-config, image: busybox:1.36, command: ["sh","-c","test -f /app/sample.war && echo CHECK_OK"], volumeMounts: [{name: app, mountPath: /app}]}
  containers:
    - {name: tomcat, image: busybox:1.36, command: ["sh","-c","echo Tomcat reads: $(cat /app/sample.war)"], volumeMounts: [{name: app, mountPath: /app}]}
  volumes: [{name: app, emptyDir: {}}]
EOF
  wait_phase init-ok Succeeded 60
  say "2a. init-ok 状态（两个 init Completed）"
  k get pod init-ok -o custom-columns='NAME:.metadata.name,PHASE:.status.phase,INIT:.status.initContainerStatuses[*].state.terminated.reason' 2>&1
  say "2b. 三段日志（按启动顺序）"
  k logs init-ok -c fetch-war 2>&1
  k logs init-ok -c check-config 2>&1
  k logs init-ok -c tomcat 2>&1
  ;;
initfail)
  say "3. 失败路径：Init 闸门不开，主容器永不启动"
  cat <<'EOF' | k apply -f -
apiVersion: v1
kind: Pod
metadata: {name: init-fail}
spec:
  restartPolicy: Never
  initContainers:
    - {name: fetch-war, image: busybox:1.36, command: ["sh","-c","echo WAR-BYTES > /app/sample.war; echo FETCHED"], volumeMounts: [{name: app, mountPath: /app}]}
    - {name: check-config, image: busybox:1.36, command: ["sh","-c","echo 'CONFIG MISSING' >&2; exit 1"], volumeMounts: [{name: app, mountPath: /app}]}
  containers:
    - {name: tomcat, image: busybox:1.36, command: ["sh","-c","echo SHOULD-NOT-RUN"], volumeMounts: [{name: app, mountPath: /app}]}
  volumes: [{name: app, emptyDir: {}}]
EOF
  for i in $(seq 1 60); do
    st=$($K -n "$NS" get pod init-fail -o jsonpath='{.status.initContainerStatuses[1].state.terminated.exitCode}' 2>/dev/null || true)
    [ -n "$st" ] && [ "$st" != "<none>" ] && [ "$st" != "no value" ] && break
    sleep 1
  done
  say "3a. 第二个 init exit=1，主容器停在 PodInitializing"
  k get pod init-fail -o custom-columns='NAME:.metadata.name,PHASE:.status.phase,INIT0:.status.initContainerStatuses[0].state.terminated.reason,INIT1:.status.initContainerStatuses[1].state.terminated.reason,EXIT1:.status.initContainerStatuses[1].state.terminated.exitCode,MAIN:.status.containerStatuses[0].state.waiting.reason' 2>&1
  say "3b. check-config 真实 stderr"
  k logs init-fail -c check-config 2>&1 || true
  say "3c. 主容器从未启动（日志被拒）"
  k logs init-fail -c tomcat 2>&1 || true
  ;;
sidecar)
  say "4. Sidecar：主容器写日志到共享卷，sidecar 读同一个卷"
  cat <<'EOF' | k apply -f -
apiVersion: v1
kind: Pod
metadata: {name: sidecar-log}
spec:
  restartPolicy: Never
  containers:
    - {name: app, image: busybox:1.36, command: ["sh","-c","for i in 1 2 3; do echo log-line-$i >> /var/log/app.log; sleep 1; done; echo APP-DONE"], volumeMounts: [{name: logs, mountPath: /var/log}]}
    - {name: shipper, image: busybox:1.36, command: ["sh","-c","for i in $(seq 1 80); do [ \"$(wc -l < /var/log/app.log 2>/dev/null)\" -ge 3 ] && break; sleep 0.5; done; echo SHIPPER-READS; cat /var/log/app.log"], volumeMounts: [{name: logs, mountPath: /var/log, readOnly: true}]}
  volumes: [{name: logs, emptyDir: {}}]
EOF
  wait_phase sidecar-log Succeeded 80
  say "4a. 两容器共享同一个 emptyDir"
  k get pod sidecar-log -o custom-columns='NAME:.metadata.name,PHASE:.status.phase,CONTAINERS:.status.containerStatuses[*].name' 2>&1
  say "4b. app 写入"
  k logs sidecar-log -c app 2>&1
  say "4c. shipper 从共享卷读到（三行一致）"
  k logs sidecar-log -c shipper 2>&1
  ;;
ambassador)
  say "5. Ambassador：sidecar 监听 localhost 端口，转发到后端 Service（出站）"
  cat <<'EOF' | k apply -f -
apiVersion: v1
kind: Pod
metadata: {name: backend, labels: {app: backend}}
spec:
  containers:
    - {name: web, image: nginx:alpine, ports: [{containerPort: 80}]}
---
apiVersion: v1
kind: Service
metadata: {name: backend-svc}
spec:
  selector: {app: backend}
  ports: [{port: 80, targetPort: 80}]
---
apiVersion: v1
kind: Pod
metadata: {name: ambassador-demo}
spec:
  restartPolicy: Never
  containers:
    - {name: app, image: busybox:1.36, command: ["sh","-c","echo APP-CONNECTS-LOCALHOST-8080; for i in $(seq 1 60); do out=$(wget -qO- http://127.0.0.1:8080/ 2>/dev/null | head -1); [ -n \"$out\" ] && { echo \"BACKEND-HTML: $out\"; break; }; sleep 1; done"]}
    - name: ambassador
      image: busybox:1.36
      command: ["sh","-c"]
      args:
        - |
          printf '#!/bin/sh\nexec nc backend-svc 80\n' > /tmp/fwd.sh
          chmod +x /tmp/fwd.sh
          for i in $(seq 1 60); do nc -z backend-svc 80 && break; sleep 0.5; done
          echo AMBASSADOR-LISTEN-8080-FWD-backend-svc:80
          exec nc -lk -p 8080 -e /tmp/fwd.sh
EOF
  for i in $(seq 1 60); do
    $K -n "$NS" get pod backend -o jsonpath='{.status.containerStatuses[0].ready}' 2>/dev/null | grep -q true && break
    sleep 1
  done
  say "5a. backend Pod/Service Ready"
  k get pod backend -o custom-columns='NAME:.metadata.name,READY:.status.containerStatuses[0].ready,IP:.status.podIP' 2>&1
  k get svc backend-svc -o custom-columns='NAME:.metadata.name,CLUSTER-IP:.spec.clusterIP,PORT:.spec.ports[0].port' 2>&1
  say "5b. app 只连 localhost:8080，经 Ambassador 拿到后端 HTML"
  for i in $(seq 1 60); do
    out=$(k logs ambassador-demo -c app 2>/dev/null || true)
    echo "$out" | grep -q 'BACKEND-HTML' && break
    sleep 1
  done
  echo "$out"
  say "5c. ambassador sidecar 日志"
  k logs ambassador-demo -c ambassador 2>&1 || true
  say "5d. 两容器同 Pod、共享 netns（同一 Pod IP）"
  k get pod ambassador-demo -o custom-columns='NAME:.metadata.name,PHASE:.status.phase,IP:.status.podIP,CONTAINERS:.status.containerStatuses[*].name' 2>&1
  ;;
adapter)
  say "6. Adapter：私有格式转成平台要的格式（入站/观测）"
  cat <<'EOF' | k apply -f -
apiVersion: v1
kind: Pod
metadata: {name: adapter-demo}
spec:
  restartPolicy: Never
  containers:
    - {name: app, image: busybox:1.36, command: ["sh","-c","echo 'jobs=7' > /var/private/stats.txt; echo APP-WROTE-PRIVATE-FORMAT"], volumeMounts: [{name: stats, mountPath: /var/private}]}
    - {name: adapter, image: busybox:1.36, command: ["sh","-c","for i in $(seq 1 60); do [ -f /var/private/stats.txt ] && break; sleep 0.5; done; echo '# TYPE jobs gauge'; echo \"jobs_total $(sed 's/jobs=//' /var/private/stats.txt)\""], volumeMounts: [{name: stats, mountPath: /var/private, readOnly: true}]}
  volumes: [{name: stats, emptyDir: {}}]
EOF
  wait_phase adapter-demo Succeeded 80
  say "6a. app 私有格式"
  k logs adapter-demo -c app 2>&1
  say "6b. adapter 转成 Prometheus 风格指标"
  k logs adapter-demo -c adapter 2>&1
  ;;
cleanup)
  say "7. 可退：只删自建 luban717"
  $K delete ns "$NS" --wait=false 2>&1
  sleep 3
  say "7a. luban717 消失（其他命名空间不动）"
  $K get ns 2>&1 | grep -E 'luban717|NAME' || echo "luban717 GONE"
  say "DONE"
  ;;
*) echo "unknown step: $STEP" >&2; exit 2 ;;
esac
