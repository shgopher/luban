#!/bin/sh
# 只读检查一个已有的 kind控制面节点容器；不创建、不删除任何集群资源。
# 用法：NODE=d78-control-plane sh production/verify.sh
set -eu
NODE=${NODE:-d78-control-plane}

echo "=== VERSION ==="
docker exec "$NODE" kubeadm version -o short

echo "=== MANIFESTS ==="
docker exec "$NODE" ls -1 /etc/kubernetes/manifests

echo "=== APISERVER FIELDS ==="
docker exec "$NODE" grep -nE 'hostNetwork|priorityClassName|resources:|requests:|cpu:|authorization-mode|service-cluster-ip-range' /etc/kubernetes/manifests/kube-apiserver.yaml

echo "=== STATIC PODS ==="
docker exec "$NODE" sh -c "kubectl --kubeconfig /etc/kubernetes/admin.conf -n kube-system get pods -o wide | grep -E 'etcd|kube-apiserver|kube-controller-manager|kube-scheduler'"

echo "=== NODE CONDITION ==="
docker exec "$NODE" sh -c "kubectl --kubeconfig /etc/kubernetes/admin.conf describe node \$(hostname) | sed -n '/^Conditions:/,/^Addresses:/p'"

echo "=== WRONG PATH ==="
docker exec "$NODE" ls -l /etc/kubernetes/kube-apiserver.yaml 2>&1 || true

echo "=== TOKEN ==="
docker exec "$NODE" kubeadm token list

echo "=== KUBECONFIG FAILURE ==="
docker exec -e KUBECONFIG=/tmp/nope "$NODE" kubectl get nodes 2>&1 || true
