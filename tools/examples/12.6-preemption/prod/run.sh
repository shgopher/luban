#!/usr/bin/env bash
# 本地 kind 集群上的真实抢占实验；只操作自建的 luban126 命名空间。
# 前置：kind v0.24.0、kubectl v1.36.1、Docker 29.9.2、镜像 registry.k8s.io/pause:3.10 已在 kind 节点内。
set -u
export KUBECONFIG="${KUBECONFIG:-/tmp/luban126-kubeconfig.yaml}"
HERE="$(cd "$(dirname "$0")" && pwd)"

echo "=== versions ==="
/tmp/kind version
kubectl version --client -o yaml | grep 'gitVersion:' | head -1
docker version --format 'docker {{.Server.Version}}'

echo "=== reset to 8 bulk, no critical, no queue-only ==="
kubectl apply -f "$HERE/01-priority.yaml"
kubectl apply -f "$HERE/02-workloads.yaml"
kubectl -n luban126 delete pod queue-only --ignore-not-found >/dev/null
kubectl -n luban126 rollout status deploy/bulk --timeout=120s
kubectl get node luban126-worker -o jsonpath='allocatable cpu={.status.allocatable.cpu}{"\n"}'
kubectl -n luban126 get pods --no-headers | awk '{print $1, $3}' | sort

echo "=== critical requests 1000m: scheduler preempts one bulk ==="
kubectl -n luban126 scale deploy/critical --replicas=1
sleep 8
kubectl -n luban126 get events --field-selector reason=Preempted --sort-by=.lastTimestamp | grep Preempted | tail -2
kubectl -n luban126 get pods --no-headers | awk '{print $1, $3}' | sort

echo "=== queue-only: high rank but preemptionPolicy=Never ==="
kubectl apply -f "$HERE/03-queue-only.yaml"
sleep 6
kubectl -n luban126 get pod queue-only -o wide
kubectl -n luban126 get events --field-selector involvedObject.name=queue-only --sort-by=.lastTimestamp | grep -E 'FailedScheduling|Scheduled' | tail -2

echo "=== bad PriorityClass: value must be int32 ==="
kubectl apply -f "$HERE/04-bad-priority.yaml" 2>&1
echo "exit=$?"

echo "=== rollback: scale critical to 0 ==="
kubectl -n luban126 scale deploy/critical --replicas=0
sleep 8
kubectl -n luban126 get pod queue-only -o wide
kubectl -n luban126 get pods --no-headers | awk '{print $1, $3}' | sort
