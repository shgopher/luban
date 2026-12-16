#!/usr/bin/env bash
# 7.4 生产版：在真 Kubernetes 集群上跑 ConfigMap / Secret 的六笔账。
# 只操作本示例自建的 d74-demo 命名空间，不碰集群里其它对象。
# 用法：KUBECONFIG=/path/to/kubeconfig KCTX=kind-d74 bash run.sh
set -u
HERE=$(cd "$(dirname "$0")" && pwd)
M="$HERE/../manifests"
KCTX=${KCTX:-kind-d74}
K=(kubectl --context "$KCTX" -n d74-demo)
say() { echo; echo "### $*"; }
run() { echo "\$ $*"; "$@" 2>&1 || true; }

say "0 环境与前置：kind v0.26.0 + kindest/node:v1.31.0，kubectl v1.31.0"
run kubectl --context "$KCTX" version --output=yaml | head -8
run kubectl --context "$KCTX" get nodes -o wide

say "1 重建本示例自己的命名空间"
run kubectl --context "$KCTX" delete ns d74-demo --ignore-not-found --wait=true
run kubectl --context "$KCTX" create ns d74-demo

say "2 三份配置对象：ConfigMap v1、Secret（base64）、immutable ConfigMap"
run "${K[@]}" apply -f "$M/configmap-v1.yaml"
run "${K[@]}" apply -f "$M/secret.yaml"
run "${K[@]}" apply -f "$M/immutable-config.yaml"
run "${K[@]}" get configmap app-config -o jsonpath='{.data.LOG_LEVEL}{"\n"}'
run "${K[@]}" get secret db-pass -o jsonpath='{.data.password}{"\n"}'
echo "解码上面这段 base64："
run base64 -d <<< "$(kubectl --context "$KCTX" -n d74-demo get secret db-pass -o jsonpath='{.data.password}')"

say "3 四种注入一起挂：env、卷、subPath、Secret、Downward API、SA token"
run "${K[@]}" apply -f "$M/probe.yaml"
run "${K[@]}" wait --for=condition=Ready pod/probe --timeout=90s
run "${K[@]}" logs pod/probe --tail=6

say "4 改 ConfigMap v1 → v2：只有文件变，env 与 subPath 都不变"
echo "改之前的 BOOT 行："
run "${K[@]}" logs pod/probe --tail=20 | grep BOOT
run "${K[@]}" apply -f "$M/configmap-v2.yaml"
run "${K[@]}" get configmap app-config -o jsonpath='changed to {.data.LOG_LEVEL}{"\n"}'
echo "等 kubelet 同步 100 秒……"
sleep 100
echo "改之后的全部采样行（看 file 从 info 变 debug，env 与 subpath 始终 info）："
run "${K[@]}" logs pod/probe --tail=20 | grep -E 'BOOT|^T'

say "5 失败路径一：env 引用不存在的 key，Pod 起不来"
run "${K[@]}" apply -f "$M/bad-key-pod.yaml"
sleep 3
run "${K[@]}" get pod bad-key -o jsonpath='phase={.status.phase} reason={.status.containerStatuses[0].state.waiting.reason}{"\n"}'
run "${K[@]}" describe pod bad-key | grep -A2 -i "configmap\|CreateContainerConfigError" | head -12

say "6 失败路径二：immutable ConfigMap 原地改被 API server 拒绝"
echo '{"data":{"MODE":"changed"}}' > /tmp/luban74-patch.json
run "${K[@]}" patch configmap locked-config --type=merge --patch-file /tmp/luban74-patch.json
rm -f /tmp/luban74-patch.json

say "7 想让 env 生效：配置先回 v1，Deployment 启动读到 info"
run "${K[@]}" apply -f "$M/configmap-v1.yaml"
run "${K[@]}" apply -f "$M/deploy-env.yaml"
run "${K[@]}" rollout status deploy/web --timeout=90s
OLD_POD=$("${K[@]}" get pod -l app=web74 -o jsonpath='{.items[0].metadata.name}')
echo "启动时的 Pod=$OLD_POD"
run "${K[@]}" logs deploy/web --tail=1

say "8 改 ConfigMap 到 v2，但 Pod 模板没变：Pod 不重建、env 仍是 info"
run "${K[@]}" apply -f "$M/configmap-v2.yaml"
sleep 3
NEW_POD=$("${K[@]}" get pod -l app=web74 -o jsonpath='{.items[0].metadata.name}')
echo "改配置后 Pod=$NEW_POD（同名=没重建）"
run "${K[@]}" logs deploy/web --tail=1

say "9 改 Pod 模板的 checksum 注解：触发滚动，新 Pod 读到 debug"
run "${K[@]}" patch deploy web -p '{"spec":{"template":{"metadata":{"annotations":{"checksum/config":"v2-debug"}}}}}'
run "${K[@]}" rollout status deploy/web --timeout=90s
echo "等旧 Pod $OLD_POD 彻底消失……"
"${K[@]}" wait --for=delete pod/"$OLD_POD" --timeout=90s 2>&1 || true
ROLL_POD=$("${K[@]}" get pod -l app=web74 -o jsonpath='{.items[0].metadata.name}')
echo "滚动后 Pod=$ROLL_POD（不同于 $OLD_POD）"
run "${K[@]}" logs pod/"$ROLL_POD" --tail=1

say "10 可退：注解改回 v1、配置回 v1，滚动回 info"
run "${K[@]}" apply -f "$M/configmap-v1.yaml"
run "${K[@]}" patch deploy web -p '{"spec":{"template":{"metadata":{"annotations":{"checksum/config":"v1-info"}}}}}'
run "${K[@]}" rollout status deploy/web --timeout=90s
echo "等 Pod $ROLL_POD 彻底消失……"
"${K[@]}" wait --for=delete pod/"$ROLL_POD" --timeout=90s 2>&1 || true
BACK_POD=$("${K[@]}" get pod -l app=web74 -o jsonpath='{.items[0].metadata.name}')
run "${K[@]}" logs pod/"$BACK_POD" --tail=1
run "${K[@]}" get configmap app-config -o jsonpath='rollback to {.data.LOG_LEVEL}{"\n"}'

say "9 收尾：本示例只删自己创建的命名空间"
run kubectl --context "$KCTX" delete ns d74-demo --ignore-not-found --wait=true
