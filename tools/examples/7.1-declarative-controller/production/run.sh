#!/usr/bin/env bash
# 7.1 生产版：在真 Kubernetes 集群上跑「声明式 API + 控制器」四笔账。
# 只操作本示例自建的 d71-demo 命名空间；不碰集群里其它对象。
# 用法：KUBECONFIG=/path/to/kubeconfig KCTX=kind-d71 bash run.sh
set -u
HERE=$(cd "$(dirname "$0")" && pwd)
M="$HERE/../manifests"
KCTX=${KCTX:-kind-d71}
K=(kubectl --context "$KCTX" -n d71-demo)
say() { echo; echo "### $*"; }
run() { echo "\$ $*"; "$@" 2>&1 || true; }

say "0 环境与前置：kind v0.26.0 + kindest/node:v1.31.0，kubectl v1.36.1"
run kubectl --context "$KCTX" version
run kubectl --context "$KCTX" get nodes

say "1 重建本示例自己的命名空间"
run kubectl --context "$KCTX" delete ns d71-demo --ignore-not-found --wait=true
run kubectl --context "$KCTX" create ns d71-demo

say "2 两个写端各管各的字段：alice 写 replicas，bob 写 label"
run kubectl --context "$KCTX" apply --server-side -f "$M/deploy-alice.yaml" --field-manager=alice
run kubectl --context "$KCTX" apply --server-side -f "$M/deploy-bob.yaml" --field-manager=bob
run "${K[@]}" get deploy api -o jsonpath='{.metadata.labels.owner}{"\n"}{.spec.replicas}{"\n"}'
echo
run "${K[@]}" get deploy api -o jsonpath='{range .metadata.managedFields[*]}{.manager}{" "}{.operation}{"\n"}{end}'
echo

say "3 replace（PUT）整份覆盖：bob 的 label 消失、replicas 回到默认 1"
run "${K[@]}" replace -f "$M/replace-bob.yaml"
run "${K[@]}" get deploy api -o jsonpath='owner=[{.metadata.labels.owner}] replicas={.spec.replicas}{"\n"}'

say "4 冲突与恢复：alice 再 apply 会撞上 kubectl-replace；--force-conflicts 收回字段"
run kubectl --context "$KCTX" apply --server-side -f "$M/deploy-alice.yaml" --field-manager=alice
run kubectl --context "$KCTX" apply --server-side -f "$M/deploy-alice.yaml" --field-manager=alice --force-conflicts
run "${K[@]}" wait --for=condition=Available deploy/api --timeout=90s
run "${K[@]}" wait --for=jsonpath='{.status.replicas}'=3 deploy/api --timeout=60s

say "5 控制器自愈：删掉一个 Pod，ReplicaSet 控制器立刻补一个"
run "${K[@]}" get pods -l app=d71 -o jsonpath='{range .items[*]}{.metadata.name}{" "}{.status.phase}{"\n"}{end}'
old=$(${K[@]} get pods -l app=d71 -o jsonpath='{.items[0].metadata.name}')
echo "DELETE $old"
run "${K[@]}" delete pod "$old"
run "${K[@]}" get pods -l app=d71 -o jsonpath='{range .items[*]}{.metadata.name}{" "}{.status.phase}{"\n"}{end}'
run "${K[@]}" wait --for=condition=Ready pod -l app=d71 --timeout=90s
run "${K[@]}" get pods -l app=d71 -o jsonpath='{range .items[*]}{.metadata.name}{" "}{.status.phase}{"\n"}{end}'

say "6 失败路径一：校验在写 etcd 之前拒绝了 replicas=-1"
run kubectl --context "$KCTX" apply -f "$M/invalid.yaml"

say "7 失败路径二：apply 成功不等于可用，坏镜像让 rollout 超时"
run kubectl --context "$KCTX" apply -f "$M/bad-image.yaml"
run "${K[@]}" rollout status deploy/api --timeout=12s
run "${K[@]}" get pods -l app=d71 -o custom-columns='NAME:.metadata.name,READY:.status.containerStatuses[0].ready,REASON:.status.containerStatuses[0].state.waiting.reason'

say "8 可退：重新 apply 上一版 spec，等 rollout status 才收工"
run kubectl --context "$KCTX" apply --server-side -f "$M/deploy-alice.yaml" --field-manager=alice --force-conflicts
run "${K[@]}" rollout status deploy/api --timeout=90s
run "${K[@]}" get deploy api -o jsonpath='replicas={.spec.replicas} image={.spec.template.spec.containers[0].image}{"\n"}'

say "9 准入默认值：清单里没写 restartPolicy，apiserver 落盘前补成 Always"
run kubectl --context "$KCTX" apply -f "$M/pod-default.yaml"
run "${K[@]}" get pod d71-default -o jsonpath='restartPolicy={.spec.restartPolicy} serviceAccountName={.spec.serviceAccountName}{"\n"}'

say "10 收尾：本示例只删自己创建的命名空间"
run kubectl --context "$KCTX" delete ns d71-demo --ignore-not-found --wait=true
