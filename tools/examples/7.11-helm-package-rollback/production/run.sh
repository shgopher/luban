#!/usr/bin/env bash
# 远程复现脚本：Ubuntu + Docker 里的 kind 集群 d78，只新建工作命名空间 helm711。
# 不卸载既有 release、不删既有命名空间/镜像/容器。
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
D=$(cd "$HERE/.." && pwd)
BIN="$D/bin"
HELM="$BIN/helm"
KUBECTL="$BIN/kubectl"
KIND="$BIN/kind"
NS=helm711c
export KUBECONFIG=/root/.kube/config
export PATH="$BIN:$PATH"

echo "===== 0 钉住版本 ====="
"$HELM" version --short
"$KUBECTL" version --output=yaml | grep gitVersion | head -2
docker version --format 'server={{.Server.Version}}'
"$KIND" version
"$KUBECTL" get nodes --no-headers | awk '{print $1, $2}'

echo "===== 1 只新建本次命名空间 ====="
"$KUBECTL" create ns "$NS" 2>/dev/null || echo "namespace $NS 已存在，继续用"

echo "===== 2 确认 kind 节点已缓存的两个镜像（不 pull 公网） ====="
for NODE in d78-control-plane d78-worker; do
  echo "NODE=$NODE"
  docker exec "$NODE" ctr -n k8s.io images ls -q | grep -E 'library/(nginx:alpine|busybox:1.36)' || true
done

echo "===== 3 helm template 离线渲染：默认值 + values 覆盖 ====="
"$HELM" template web "$HERE/chart" | grep -E '^  replicas:|image:' | head -3
"$HELM" template web "$HERE/chart" -f "$HERE/chart/values-prod.yaml" | grep -E '^  replicas:|image:' | head -3

echo "===== 4 schema 拦两类配置错 ====="
set +e
"$HELM" template web "$HERE/chart" -f "$HERE/chart/values-bad-type.yaml" >"$D/raw/bad-type.log" 2>&1
RC_BAD_TYPE=$?
set -e
echo "类型错 rc=$RC_BAD_TYPE"
grep -m2 -E 'values.schema.json|does not match|Invalid' "$D/raw/bad-type.log" || tail -3 "$D/raw/bad-type.log"
set +e
"$HELM" template web "$HERE/chart" -f "$HERE/chart/values-bad-key.yaml" >"$D/raw/bad-key.log" 2>&1
RC_BAD_KEY=$?
set -e
echo "拼错 key rc=$RC_BAD_KEY"
grep -m2 -E 'additionalProperties|forbidden|does not match' "$D/raw/bad-key.log" || tail -3 "$D/raw/bad-key.log"

echo "===== 5 install：revision 1，--wait 等就绪 ====="
"$HELM" upgrade --install web "$HERE/chart" -n "$NS" --wait --timeout 90s
"$KUBECTL" -n "$NS" get deploy web-web -o jsonpath='r1 replicas={.spec.replicas} image={.spec.template.spec.containers[0].image}{"\n"}'
PVC_BEFORE=$("$KUBECTL" -n "$NS" get pvc web-data -o jsonpath='{.metadata.uid}')
echo "PVC_UID_BEFORE=$PVC_BEFORE"

echo "===== 6 upgrade：revision 2，副本与 tag 都来自 values ====="
"$HELM" upgrade web "$HERE/chart" -n "$NS" -f "$HERE/chart/values-prod.yaml" --wait --timeout 90s
"$HELM" history web -n "$NS"
"$KUBECTL" -n "$NS" get deploy web-web -o jsonpath='r2 replicas={.spec.replicas} image={.spec.template.spec.containers[0].image}{"\n"}'

echo "===== 7 rollback：revision 3，清单回到 r1 ====="
"$HELM" rollback web 1 -n "$NS" --wait --timeout 90s
"$HELM" history web -n "$NS"
"$KUBECTL" -n "$NS" get deploy web-web -o jsonpath='r3 replicas={.spec.replicas} image={.spec.template.spec.containers[0].image}{"\n"}'
PVC_AFTER=$("$KUBECTL" -n "$NS" get pvc web-data -o jsonpath='{.metadata.uid}')
echo "PVC_UID_AFTER=$PVC_AFTER"
echo "RELEASE_SECRETS=$("$KUBECTL" -n "$NS" get secret -o name | grep -c 'sh.helm.release.v1.web')"
"$KUBECTL" get crd widgets.example.com -o jsonpath='CRD={.metadata.name}{"\n"}'

echo "===== 8 uninstall：release 没了，PVC 与 CRD 还在 ====="
"$HELM" uninstall web -n "$NS"
set +e
"$KUBECTL" -n "$NS" get deploy web-web >"$D/raw/after-uninstall.log" 2>&1
set -e
grep -m1 'not found' "$D/raw/after-uninstall.log" || true
"$KUBECTL" -n "$NS" get pvc web-data -o jsonpath='PVC_AFTER_UNINSTALL={.metadata.uid}{"\n"}'
"$KUBECTL" get crd widgets.example.com -o jsonpath='CRD_AFTER_UNINSTALL={.metadata.name}{"\n"}'

echo "===== 9 失败路径：不存在的 tag + --wait 超时 ====="
set +e
"$HELM" upgrade --install badwait "$HERE/chart" -n "$NS" --set image.tag=9.9.9-missing --wait --timeout 30s >"$D/raw/wait-fail.log" 2>&1
RC_WAIT=$?
set -e
echo "等待超时 rc=$RC_WAIT"
grep -m2 -E 'timed out waiting|Error:' "$D/raw/wait-fail.log" || tail -5 "$D/raw/wait-fail.log"
"$KUBECTL" -n "$NS" get pods -l app.kubernetes.io/instance=badwait --no-headers | head -2
"$KUBECTL" -n "$NS" describe pod -l app.kubernetes.io/instance=badwait | grep -E 'Failed to pull image|ErrImage|Pulling image' | head -3 || true

echo "===== 10 lookup：离线与在线渲染不同 ====="
"$KUBECTL" -n "$NS" create configmap seed-cm --from-literal=marker=FOUND --dry-run=client -o yaml | "$KUBECTL" apply -f -
"$HELM" template lookup "$HERE/lookup-chart" -n "$NS" | grep marker
"$HELM" upgrade --install lookup "$HERE/lookup-chart" -n "$NS" --wait --timeout 30s >/dev/null
"$KUBECTL" -n "$NS" get cm lookup-observed -o jsonpath='ONLINE_MARKER={.data.marker}{"\n"}'

echo "===== 11 Kustomize：结构补丁给 Deployment 加 sidecar ====="
echo "BASE_CONTAINERS=$("$KUBECTL" kustomize "$HERE/kustomize/base" | grep -c 'image:')"
"$KUBECTL" kustomize "$HERE/kustomize/overlay" | grep -E 'name: (web|log-shipper)|image:'
echo "OVERLAY_CONTAINERS=$("$KUBECTL" kustomize "$HERE/kustomize/overlay" | grep -c 'image:')"

echo "===== 12 helm lint：静态结构检查（不提交集群） ====="
"$HELM" lint "$HERE/chart"
"$HELM" lint "$HERE/chart" -f "$HERE/chart/values-prod.yaml"

echo "===== 13 可退：本次只碰自建命名空间 ====="
echo "ROLLBACK_CMD=$HELM rollback web 1 -n $NS --wait --timeout 90s"
echo "CLEAN_SCOPE=namespace/$NS 与本次自建 release；既有对象未删"
