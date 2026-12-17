#!/bin/bash
# 在远程 Ubuntu 的 k3s v1.28.2+k3s1 上跑一次真回滚。
# 只操作 luban553 命名空间；不触碰服务器上其他容器 / 命名空间 / 文件。
set -u
K="docker exec k3s-test kubectl"
NS="luban553"
DEP="order"
LOG="/tmp/luban553/production/run-remote.log"
mkdir -p /tmp/luban553/production
exec > >(tee -a "$LOG") 2>&1

echo "# k3s rollback drill — UTC"
echo "\$ date -u '+%F %T UTC'"; date -u '+%F %T UTC'
echo "\$ kubectl version"; $K version
echo

echo "--- 0. 清理上次自建命名空间（仅 luban553） ---"
echo "\$ kubectl delete namespace $NS --ignore-not-found=true"
$K delete namespace "$NS" --ignore-not-found=true

echo "--- 1. 建命名空间与初始版本 1.27 ---"
echo "\$ kubectl create namespace $NS"
$K create namespace "$NS"
echo "\$ kubectl -n $NS create deployment $DEP --image=nginx:1.27-alpine"
$K -n "$NS" create deployment "$DEP" --image=nginx:1.27-alpine
echo "\$ kubectl -n $NS scale deployment $DEP --replicas=2"
$K -n "$NS" scale deployment "$DEP" --replicas=2
echo "\$ kubectl -n $NS rollout status deployment/$DEP --timeout=90s"
$K -n "$NS" rollout status "deployment/$DEP" --timeout=90s
echo "\$ kubectl -n $NS rollout history deployment/$DEP"
$K -n "$NS" rollout history "deployment/$DEP"
echo "current_image=$($K -n "$NS" get deploy "$DEP" -o jsonpath='{.spec.template.spec.containers[0].image}')"
echo

echo "--- 2. 发布坏版本 1.26，再回滚 ---"
t0=$(date +%s)
echo "\$ kubectl -n $NS set image deployment/$DEP nginx=nginx:1.26-alpine"
$K -n "$NS" set image "deployment/$DEP" nginx=nginx:1.26-alpine
echo "\$ kubectl -n $NS rollout status deployment/$DEP --timeout=90s"
$K -n "$NS" rollout status "deployment/$DEP" --timeout=90s
t1=$(date +%s)
echo "update_seconds=$((t1 - t0))"
echo "image_after_update=$($K -n "$NS" get deploy "$DEP" -o jsonpath='{.spec.template.spec.containers[0].image}')"
echo "\$ kubectl -n $NS rollout history deployment/$DEP"
$K -n "$NS" rollout history "deployment/$DEP"

t0=$(date +%s)
echo "\$ kubectl -n $NS rollout undo deployment/$DEP"
$K -n "$NS" rollout undo "deployment/$DEP"
echo "\$ kubectl -n $NS rollout status deployment/$DEP --timeout=90s"
$K -n "$NS" rollout status "deployment/$DEP" --timeout=90s
t1=$(date +%s)
echo "rollback_seconds=$((t1 - t0))"
echo "image_after_undo=$($K -n "$NS" get deploy "$DEP" -o jsonpath='{.spec.template.spec.containers[0].image}')"
echo "\$ kubectl -n $NS get pods -o wide"
$K -n "$NS" get pods -o wide
echo

echo "--- 3. 失败路径 A：指定不存在的 revision ---"
echo "\$ kubectl -n $NS rollout undo deployment/$DEP --to-revision=99"
$K -n "$NS" rollout undo "deployment/$DEP" --to-revision=99
echo "EXIT=$?"
echo

echo "--- 4. 失败路径 B：坏镜像 tag 让 rollout 卡住，再 undo 救回 ---"
echo "\$ kubectl -n $NS set image deployment/$DEP nginx=nginx:1.99-not-exists"
$K -n "$NS" set image "deployment/$DEP" nginx=nginx:1.99-not-exists
echo "\$ kubectl -n $NS rollout status deployment/$DEP --timeout=25s"
$K -n "$NS" rollout status "deployment/$DEP" --timeout=25s
echo "EXIT=$?"
echo "\$ kubectl -n $NS get pods"
$K -n "$NS" get pods
echo "\$ kubectl -n $NS rollout undo deployment/$DEP"
$K -n "$NS" rollout undo "deployment/$DEP"
echo "\$ kubectl -n $NS rollout status deployment/$DEP --timeout=90s"
$K -n "$NS" rollout status "deployment/$DEP" --timeout=90s
echo "final_image=$($K -n "$NS" get deploy "$DEP" -o jsonpath='{.spec.template.spec.containers[0].image}')"
echo

echo "--- 5. 清理本次演练（仅 luban553） ---"
echo "\$ kubectl delete namespace $NS"
$K delete namespace "$NS"
echo "\$ kubectl get ns | grep -c luban553 || true"
$K get ns | grep -c luban553 || true
echo "\$ date -u '+%F %T UTC'"; date -u '+%F %T UTC'
