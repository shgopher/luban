#!/usr/bin/env bash
# 远程 Ubuntu + kind v0.26.0 (kindest/node:v1.32.0) 上真跑调度/亲和性/污点/抢占。
# 只在本脚本自建的 d75 集群里创建/删除对象；不碰其它命名空间。
set -u
K=/root/luban75-verify-20261215/bin/kubectl
HERE=/root/luban75-verify-20261215
RAW=$HERE/raw-production.txt
: > "$RAW"

log() { echo "$@" >> "$RAW"; }
run() { log "\$ $*"; "$@" 2>&1 | tee -a "$RAW"; log ""; }

log "=== 环境 ==="
run $K version --output=yaml
run $K get nodes -o wide
run $K taint nodes d75-control-plane node-role.kubernetes.io/control-plane:NoSchedule- 2>/dev/null || true
run $K get nodes -o custom-columns='NAME:.metadata.name,ZONE:.metadata.labels.topology\.kubernetes\.io/zone,CPU:.status.allocatable.cpu'

log "=== 账1：调度只看 requests，不看 limits（同样 limits=8，只改 requests） ==="
cat > $HERE/head-big.yaml <<'EOF'
apiVersion: v1
kind: Pod
metadata: {name: head-big}
spec:
  containers:
    - name: c
      image: registry.k8s.io/pause:3.10
      resources:
        requests: {cpu: "8"}
        limits: {cpu: "8"}
EOF
cat > $HERE/head-small.yaml <<'EOF'
apiVersion: v1
kind: Pod
metadata: {name: head-small}
spec:
  containers:
    - name: c
      image: registry.k8s.io/pause:3.10
      resources:
        requests: {cpu: 10m}
        limits: {cpu: "8"}
EOF
run $K apply -f $HERE/head-big.yaml
run $K apply -f $HERE/head-small.yaml
sleep 8
run $K get pod head-big -o wide
run $K get pod head-small -o wide
run $K describe pod head-big | grep -A4 '^Events:'

log "=== 账3：required podAntiAffinity，5 副本 / 3 节点 → 2 Pending ==="
cat > $HERE/anti.yaml <<'EOF'
apiVersion: apps/v1
kind: Deployment
metadata: {name: web-anti}
spec:
  replicas: 5
  selector: {matchLabels: {app: web-anti}}
  template:
    metadata: {labels: {app: web-anti}}
    spec:
      containers:
        - name: c
          image: registry.k8s.io/pause:3.10
          resources: {requests: {cpu: 10m}}
      affinity:
        podAntiAffinity:
          requiredDuringSchedulingIgnoredDuringExecution:
            - topologyKey: kubernetes.io/hostname
              labelSelector: {matchLabels: {app: web-anti}}
EOF
run $K apply -f $HERE/anti.yaml
sleep 10
run $K get pods -l app=web-anti -o wide
PEND=$($K get pods -l app=web-anti --field-selector=status.phase=Pending -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || true)
if [ -n "$PEND" ]; then run $K describe pod "$PEND" | grep -A4 '^Events:'; fi
log "-- 回滚：required 改 preferred（weight + podAffinityTerm），5 副本应全 Running --"
cat > $HERE/anti-soft.yaml <<'EOF'
apiVersion: apps/v1
kind: Deployment
metadata: {name: web-anti-soft}
spec:
  replicas: 5
  selector: {matchLabels: {app: web-anti-soft}}
  template:
    metadata: {labels: {app: web-anti-soft}}
    spec:
      containers:
        - name: c
          image: registry.k8s.io/pause:3.10
          resources: {requests: {cpu: 10m}}
      affinity:
        podAntiAffinity:
          preferredDuringSchedulingIgnoredDuringExecution:
            - weight: 100
              podAffinityTerm:
                topologyKey: kubernetes.io/hostname
                labelSelector: {matchLabels: {app: web-anti-soft}}
EOF
run $K apply -f $HERE/anti-soft.yaml
sleep 10
run $K get pods -l app=web-anti-soft -o wide

log "=== 账4：topologySpread maxSkew=1，4 副本/3 AZ → 2:1:1 ==="
cat > $HERE/spread.yaml <<'EOF'
apiVersion: apps/v1
kind: Deployment
metadata: {name: web-spread}
spec:
  replicas: 4
  selector: {matchLabels: {app: web-spread}}
  template:
    metadata: {labels: {app: web-spread}}
    spec:
      containers:
        - name: c
          image: registry.k8s.io/pause:3.10
          resources: {requests: {cpu: 10m}}
      topologySpreadConstraints:
        - maxSkew: 1
          topologyKey: topology.kubernetes.io/zone
          whenUnsatisfiable: DoNotSchedule
          labelSelector: {matchLabels: {app: web-spread}}
EOF
run $K apply -f $HERE/spread.yaml
sleep 10
run $K get pods -l app=web-spread -o wide
run $K get pods -l app=web-spread -o custom-columns='NODE:.spec.nodeName' --no-headers
run $K get nodes -o custom-columns='NAME:.metadata.name,ZONE:.metadata.labels.topology\.kubernetes\.io/zone'

log "=== 账5：污点与容忍 ==="
cat > $HERE/no-tol.yaml <<'EOF'
apiVersion: v1
kind: Pod
metadata: {name: no-toleration}
spec:
  nodeSelector: {kubernetes.io/hostname: d75-worker2}
  containers:
    - name: c
      image: registry.k8s.io/pause:3.10
      resources: {requests: {cpu: 10m}}
EOF
cat > $HERE/with-tol.yaml <<'EOF'
apiVersion: v1
kind: Pod
metadata: {name: with-toleration}
spec:
  nodeSelector: {kubernetes.io/hostname: d75-worker2}
  tolerations:
    - {key: dedicated, operator: Equal, value: gpu, effect: NoSchedule}
  containers:
    - name: c
      image: registry.k8s.io/pause:3.10
      resources: {requests: {cpu: 10m}}
EOF
run $K taint nodes d75-worker2 dedicated=gpu:NoSchedule
run $K apply -f $HERE/no-tol.yaml
run $K apply -f $HERE/with-tol.yaml
sleep 8
run $K get pod no-toleration -o wide
run $K describe pod no-toleration | grep -A4 '^Events:'
run $K get pod with-toleration -o wide
run $K taint nodes d75-worker2 dedicated=gpu:NoExecute
sleep 8
run $K get pod with-toleration -o wide
run $K describe pod with-toleration | grep -A6 '^Events:'
log "-- 回滚：去掉污点 --"
run $K taint nodes d75-worker2 dedicated=gpu:NoExecute-
run $K taint nodes d75-worker2 dedicated=gpu:NoSchedule-

log "=== 账6：真抢占，观察 nominatedNodeName 中间态 ==="
cat > $HERE/prio.yaml <<'EOF'
apiVersion: scheduling.k8s.io/v1
kind: PriorityClass
metadata: {name: high-prio}
value: 1000000
globalDefault: false
description: "high for demo"
---
apiVersion: scheduling.k8s.io/v1
kind: PriorityClass
metadata: {name: low-prio}
value: 100
globalDefault: false
description: "low for demo"
---
apiVersion: v1
kind: Pod
metadata: {name: victim}
spec:
  priorityClassName: low-prio
  nodeSelector: {kubernetes.io/hostname: d75-worker}
  containers:
    - name: c
      image: registry.k8s.io/pause:3.10
      resources:
        requests: {cpu: 800m}
        limits: {cpu: 800m}
EOF
run $K apply -f $HERE/prio.yaml
sleep 6
run $K get pod victim -o wide
cat > $HERE/preemptor.yaml <<'EOF'
apiVersion: v1
kind: Pod
metadata: {name: preemptor}
spec:
  priorityClassName: high-prio
  nodeSelector: {kubernetes.io/hostname: d75-worker}
  containers:
    - name: c
      image: registry.k8s.io/pause:3.10
      resources:
        requests: {cpu: 800m}
        limits: {cpu: 800m}
EOF
run $K apply -f $HERE/preemptor.yaml
log "-- 高频轮询 nominatedNodeName（0.3s × 12） --"
for i in $(seq 1 12); do
  N=$($K get pod preemptor -o custom-columns='NODE:.spec.nodeName,NOM:.status.nominatedNodeName' --no-headers 2>/dev/null || true)
  log "t${i}: $N"
  sleep 0.3
done
run $K get pod preemptor -o wide
run $K get pod victim -o wide 2>/dev/null || true
run $K describe pod preemptor | grep -A6 '^Events:'

log "=== 失败路径：不存在的标签 → 永久 Pending ==="
cat > $HERE/badnode.yaml <<'EOF'
apiVersion: v1
kind: Pod
metadata: {name: bad-node}
spec:
  nodeSelector: {nonexistent-label: "true"}
  containers:
    - name: c
      image: registry.k8s.io/pause:3.10
      resources: {requests: {cpu: 10m}}
EOF
run $K apply -f $HERE/badnode.yaml
sleep 6
run $K get pod bad-node -o wide
run $K describe pod bad-node | grep -A4 '^Events:'

log "=== 清理：只删本脚本创建的对象 ==="
for f in head-big head-small no-tol with-tol badnode preemptor; do $K delete -f $HERE/$f.yaml --wait=false >/dev/null 2>&1 || true; done
$K delete -f $HERE/prio.yaml --wait=false >/dev/null 2>&1 || true
$K delete deploy web-anti web-anti-soft web-spread --wait=false >/dev/null 2>&1 || true
$K delete pod victim --wait=false >/dev/null 2>&1 || true
log "CLEAN：自建对象已删除（集群 d75 保留供复核，复核后单独删除）"
