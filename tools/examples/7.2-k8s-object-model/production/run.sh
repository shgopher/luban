#!/usr/bin/env bash
# 7.2 生产版：在真 Kubernetes 集群上跑对象模型的六笔账。
# 只操作本示例自建的 d72-demo 命名空间；不碰集群里其它对象。
# 用法：KUBECONFIG=/path/to/kubeconfig KCTX=kind-d72 bash run.sh
set -u
HERE=$(cd "$(dirname "$0")" && pwd)
M="$HERE/../manifests"
KCTX=${KCTX:-kind-d72}
K=(kubectl --context "$KCTX" -n d72-demo)
say() { echo; echo "### $*"; }
run() { echo "\$ $*"; "$@" 2>&1 || true; }

say "0 环境与前置：kind v0.26.0 + kindest/node:v1.31.0，kubectl v1.31.0"
run kubectl --context "$KCTX" version --output=yaml
run kubectl --context "$KCTX" get nodes

say "1 重建本示例自己的命名空间"
run kubectl --context "$KCTX" delete ns d72-demo --ignore-not-found --wait=true
run kubectl --context "$KCTX" create ns d72-demo

say "2 三层套娃：Deployment → ReplicaSet → Pod，ownerReferences 串起来"
run "${K[@]}" apply -f "$M/deploy-web.yaml"
run "${K[@]}" rollout status deploy/web --timeout=90s
run "${K[@]}" get deploy web -o jsonpath='deploy.generation={.metadata.generation} deploy.rs={.status.replicas}{"\n"}'
echo
run "${K[@]}" get rs -l app=d72web -o jsonpath='{range .items[*]}RS {.metadata.name} replicas={.spec.replicas} owner={.metadata.ownerReferences[0].kind}/{.metadata.ownerReferences[0].name}{"\n"}{end}'
echo
run "${K[@]}" get pods -l app=d72web -o jsonpath='{range .items[*]}POD {.metadata.name} owner={.metadata.ownerReferences[0].kind}/{.metadata.ownerReferences[0].name}{"\n"}{end}'

say "3 手写 Pod 被认领：删掉它，ReplicaSet 按差额补回自己的"
run "${K[@]}" apply -f "$M/manual-pod.yaml"
run "${K[@]}" get pods -l app=d72web -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}'
run "${K[@]}" delete pod web-debug
run "${K[@]}" get pods -l app=d72web -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}'

say "4 改模板：generation +1，旧 RS 缩到 0 但保留，新 RS 顶上"
run "${K[@]}" apply -f "$M/deploy-web-v2.yaml"
run "${K[@]}" rollout status deploy/web --timeout=90s
run "${K[@]}" get deploy web -o jsonpath='generation={.metadata.generation} observedGeneration={.status.observedGeneration}{"\n"}'
echo
run "${K[@]}" get rs -l app=d72web -o jsonpath='{range .items[*]}RS {.metadata.name} replicas={.spec.replicas} image={.spec.template.spec.containers[0].image}{"\n"}{end}'

say "5 失败路径一：改 selector 被 API server 当场拒绝（field is immutable）"
run "${K[@]}" apply -f "$M/bad-selector.yaml"

say "6 失败路径二：apply 成功不等于可用，坏镜像让 rollout 超时"
run "${K[@]}" apply -f "$M/bad-image.yaml"
run "${K[@]}" rollout status deploy/badweb --timeout=12s
run "${K[@]}" get pods -l app=d72bad -o custom-columns='NAME:.metadata.name,REASON:.status.containerStatuses[0].state.waiting.reason'

say "7 Job：completions=4 parallelism=2，DESIRED 是 completions"
run "${K[@]}" apply -f "$M/job-batch.yaml"
run "${K[@]}" get job batch -o jsonpath='DESIRED={.spec.completions} PARALLELISM={.spec.parallelism} SELECTOR={.spec.selector}{"\n"}'
run "${K[@]}" wait --for=condition=Complete job/batch --timeout=120s
run "${K[@]}" get job batch -o jsonpath='SUCCEEDED={.status.succeeded}{"\n"}'

say "8 可退：删坏部署、回滚到上一版模板，等 rollout 才收工"
run "${K[@]}" delete deploy badweb --ignore-not-found
run "${K[@]}" apply -f "$M/deploy-web.yaml"
run "${K[@]}" rollout status deploy/web --timeout=90s
run "${K[@]}" get deploy web -o jsonpath='replicas={.spec.replicas} image={.spec.template.spec.containers[0].image}{"\n"}'

say "9 收尾：本示例只删自己创建的命名空间"
run kubectl --context "$KCTX" delete ns d72-demo --ignore-not-found --wait=true
