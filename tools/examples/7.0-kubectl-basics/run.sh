#!/bin/sh
# 7.0 kubectl 上手：把这一节能引用的回显一条命令跑出来。
# 用法：./run.sh        （需要 kind + kubectl + Docker；会建 kind 集群 d70、用 namespace demo）
set -u
cd "$(dirname "$0")"

now() { perl -MTime::HiRes=time -e 'printf "%.2f", time'; }
secs() { awk "BEGIN{printf \"%.2f\", $2-$1}"; }

die() { echo "缺依赖：$1" >&2; exit 1; }
command -v kind >/dev/null || die "kind（https://kind.sigs.k8s.io）"
command -v kubectl >/dev/null || die "kubectl"
command -v docker >/dev/null || die "docker"

echo "### 0 版本（节点镜像要和 kubectl 同一代，别混着用）"
kind version
kubectl version --client
echo

echo "### 1 起集群：kind 把控制面跑在一个 Docker 容器里"
if kind get clusters 2>/dev/null | grep -qx d70; then
  echo "集群 d70 已存在，直接复用"
else
  kind create cluster --name d70 --image kindest/node:v1.37.0 --wait 3m
fi
kubectl cluster-info | head -2
kubectl get nodes -o wide
echo

echo "### 1b 把本地镜像塞进集群（kind 没有 registry，用 load）"
( cd ../6.0-docker-run && VERSION=1.0 ./build.sh >/dev/null && docker build -q -t demo/svc:1.0 . >/dev/null )
( cd ../6.0-docker-run && VERSION=1.1 ./build.sh >/dev/null && docker build -q -t demo/svc:1.1 . >/dev/null )
( cd ../6.0-docker-run && VERSION=1.0 ./build.sh >/dev/null )
kind load docker-image demo/svc:1.0 --name d70 | tail -1
kind load docker-image demo/svc:1.1 --name d70 | tail -1
echo

echo "### 2 第一个对象：namespace + 最小 Deployment"
echo "--- 不知道自己该写哪些字段时，先让 kubectl 生成一份骨架（--dry-run=client 只生成不发请求）"
kubectl create deployment skel --image=demo/svc:1.0 -n demo --dry-run=client -o yaml 2>/dev/null | head -18
echo
kubectl apply -f manifests/00-namespace.yaml
kubectl apply -f manifests/10-deployment.yaml
kubectl -n demo rollout status deploy/demo --timeout=90s | tail -1
kubectl -n demo get deploy,rs,pods -o wide
echo
echo "--- describe deploy：它的 selector 与 template 标签必须对上"
kubectl -n demo describe deploy demo | sed -n '1,12p;/^Events:/,$p'
echo
echo "--- 对照实验：kubectl run 起的那一个 Pod，没有控制器负责，删了就是删了"
kubectl -n demo run solo --image=demo/svc:1.0 --image-pull-policy=IfNotPresent --port=8080
sleep 3
kubectl -n demo get pods
kubectl -n demo delete pod solo
sleep 3
kubectl -n demo get pods
echo "（清单里只剩 Deployment 的两个 Pod：solo 没了，也没人补它）"
echo
echo "--- kubectl 自己发的就是一个 HTTP 请求（-v=8 把请求行打出来）"
kubectl -n demo get pods -v=8 2>&1 | grep -E '"Request"|"Response"' | head -2 | cut -c1-150
echo

echo "### 3 三条看状态与进容器：get / describe / logs / exec"
P=$(kubectl -n demo get pods -o jsonpath='{.items[0].metadata.name}')
echo "随便挑一个：$P"
kubectl -n demo describe pod "$P" | sed -n '1,12p;/^Conditions:/,/^Volumes:/p'
echo "--- logs（一个 Deployment 有多个 Pod 时，logs 会随便挑一个）"
kubectl -n demo logs deploy/demo --tail 3
echo "--- exec"
kubectl -n demo exec deploy/demo -- ps -ef
echo

echo "### 4 Service：一个稳定的名字 + 一组 endpoints"
kubectl apply -f manifests/20-service.yaml
kubectl -n demo get svc demo
kubectl -n demo get endpointslices -o wide | head -2
echo "--- 集群内按名字访问（拿同一个镜像当客户端，省一次拉取）"
kubectl -n demo run cli --restart=Never --image=demo/svc:1.0 \
  --image-pull-policy=IfNotPresent --command -- sh -c \
  'echo -n "短名 demo → "; wget -qO- http://demo/healthz; echo -n "全名 → "; wget -qO- http://demo.demo.svc.cluster.local/healthz' >/dev/null
kubectl -n demo wait --for=jsonpath='{.status.phase}'=Succeeded pod/cli --timeout=30s >/dev/null
kubectl -n demo logs cli
kubectl -n demo delete pod cli --wait=false >/dev/null
echo "--- 从本机进集群：port-forward（临时隧道，不是对外发布）"
(kubectl -n demo port-forward svc/demo 18080:80 >/tmp/pf70.log 2>&1 &)
sleep 2
curl -s --noproxy '*' http://127.0.0.1:18080/
cat /tmp/pf70.log
pkill -f 'port-forward svc/demo' 2>/dev/null
echo

echo "### 5 自愈：删一个 Pod，谁把它补回来"
SERVER=$(kubectl config view --minify -o jsonpath='{.clusters[0].cluster.server}')
kubectl config view --raw -o jsonpath='{.users[0].user.client-certificate-data}' | base64 --decode > /tmp/d70-client.crt
kubectl config view --raw -o jsonpath='{.users[0].user.client-key-data}'         | base64 --decode > /tmp/d70-client.key
kubectl config view --raw -o jsonpath='{.clusters[0].cluster.certificate-authority-data}' | base64 --decode > /tmp/d70-ca.crt
( cd ../7.0-kubectl-watch && go build -o /tmp/d70-watch . )
(/tmp/d70-watch -server "$SERVER" -ca /tmp/d70-ca.crt -cert /tmp/d70-client.crt -key /tmp/d70-client.key -ns demo -seconds 15 > /tmp/d70-watch.out 2>&1 &)
sleep 2
echo "删掉 ${P}（删的时候计时）"
T0=$(now); kubectl -n demo delete pod "$P" --wait=false
while :; do
  ready=$(kubectl -n demo get pods --no-headers 2>/dev/null | awk '$2=="1/1"' | wc -l | tr -d ' ')
  gone=$(kubectl -n demo get pods --no-headers 2>/dev/null | grep -c "$P")
  [ "$ready" -ge 2 ] && [ "$gone" -eq 0 ] && break
  sleep 0.2
done
T1=$(now)
echo "从发出删除到「旧 Pod 消失 + 两个新副本都 Ready」：$(secs "$T0" "$T1")s"
kubectl -n demo get pods
sleep 8
echo "--- watch 流里看到的事件（时间戳是事件到达客户端的时刻）"
cat /tmp/d70-watch.out
echo

echo "### 5b 扩容、缩容"
kubectl -n demo scale deploy/demo --replicas=3
kubectl -n demo rollout status deploy/demo --timeout=60s | tail -1
kubectl -n demo get pods
kubectl -n demo scale deploy/demo --replicas=2
kubectl -n demo rollout status deploy/demo --timeout=60s | tail -1
echo

echo "### 6 滚动更新与回滚（先看两个 ReplicaSet 并存）"
kubectl -n demo set image deploy/demo app=demo/svc:1.1
kubectl -n demo annotate deploy/demo kubernetes.io/change-cause="镜像 1.0 → 1.1" >/dev/null
T0=$(now)
kubectl -n demo rollout status deploy/demo --timeout=90s | tail -3
T1=$(now)
echo "两个副本从 1.0 换到 1.1 的墙钟：$(secs "$T0" "$T1")s" 
kubectl -n demo get rs
kubectl -n demo get pods -o custom-columns='NAME:.metadata.name,IMAGE:.spec.containers[0].image'
echo "--- 历史"
kubectl -n demo rollout history deploy/demo
echo "--- 回滚"
kubectl -n demo rollout undo deploy/demo
kubectl -n demo rollout status deploy/demo --timeout=90s | tail -1
kubectl -n demo get pods -o custom-columns='NAME:.metadata.name,IMAGE:.spec.containers[0].image'
echo

echo "### 7 生产版清单：额度 + 探针 + 滚动参数 + 安全上下文"
kubectl apply -f manifests/30-deployment-prod.yaml
kubectl -n demo rollout status deploy/demo --timeout=90s | tail -1
echo "--- 再 apply 一次：什么都没变，它就什么都不做（幂等）"
kubectl apply -f manifests/30-deployment-prod.yaml
kubectl -n demo get pods
echo "--- 加固生效：容器里不是 root，根文件系统只读"
kubectl -n demo exec deploy/demo -- id
kubectl -n demo exec deploy/demo -- sh -c 'touch /tmp/x 2>&1 || true'
echo "--- 查字段不知道叫什么的时候"
kubectl explain deployment.spec.strategy.rollingUpdate | sed -n '1,14p'
echo

echo "### 8 五条失败路径"
echo "--- ① 镜像 tag 打错：ImagePullBackOff"
kubectl -n demo set image deploy/demo app=demo/svc:9.9 >/dev/null
sleep 15
kubectl -n demo get pods
P2=$(kubectl -n demo get pods -l app=demo --field-selector=status.phase=Pending -o jsonpath='{.items[0].metadata.name}' 2>/dev/null)
kubectl -n demo describe pod "$P2" 2>/dev/null | grep -E 'Failed|Error:' | tail -3
kubectl -n demo rollout undo deploy/demo >/dev/null
kubectl -n demo rollout status deploy/demo --timeout=90s | tail -1
echo
echo "--- ② 命令起来就退出：反复重启"
kubectl apply -f manifests/90-fail-crashloop.yaml >/dev/null
sleep 25
kubectl -n demo get pods -l app=bad-crash
kubectl -n demo logs deploy/bad-crash --tail 2
kubectl -n demo describe pod -l app=bad-crash | grep -E 'Warning.*BackOff' | tail -1
kubectl -n demo get pods -l app=bad-crash -o jsonpath='{.items[0].status.containerStatuses[0].state.terminated.reason} exit={.items[0].status.containerStatuses[0].state.terminated.exitCode}{"\n"}'
kubectl -n demo delete deploy bad-crash --wait=false >/dev/null
echo
echo "--- ③ 要的资源节点给不出：Pending"
kubectl apply -f manifests/91-fail-pending.yaml >/dev/null
sleep 8
kubectl -n demo get pods -l app=bad-big
kubectl -n demo describe pod -l app=bad-big | grep -E 'Warning.*FailedScheduling' | tail -1
echo "--- 对着没起来的 Pod 做 port-forward："
kubectl -n demo port-forward pod/$(kubectl -n demo get pods -l app=bad-big -o jsonpath='{.items[0].metadata.name}') 18081:8080 2>&1 | head -1
kubectl -n demo delete deploy bad-big --wait=false >/dev/null
echo
echo "--- ④ Service 的 selector 写错：endpoints 空了"
kubectl -n demo patch svc demo -p '{"spec":{"selector":{"app":"demo-x"}}}' >/dev/null
sleep 3
kubectl -n demo get endpointslices -o wide | head -2
kubectl -n demo run cli --restart=Never --image=demo/svc:1.0 \
  --image-pull-policy=IfNotPresent --command -- sh -c \
  'wget -T 3 -qO- http://demo/healthz; echo "wget 退出码 $?"' >/dev/null
kubectl -n demo wait --for=jsonpath='{.status.phase}'=Succeeded pod/cli --timeout=30s >/dev/null
kubectl -n demo logs cli
kubectl -n demo delete pod cli --wait=false >/dev/null
kubectl -n demo patch svc demo -p '{"spec":{"selector":{"app":"demo"}}}' >/dev/null
echo
echo "--- ⑤ 探针端口写错：滚动卡住，新 Pod 永远不 Ready"
kubectl -n demo patch deploy demo --type=json -p='[{"op":"replace","path":"/spec/template/spec/containers/0/readinessProbe/httpGet/port","value":9999}]' >/dev/null
sleep 8
kubectl -n demo rollout status deploy/demo --timeout=10s 2>&1 | tail -2
kubectl -n demo get pods
kubectl -n demo get endpointslices -o json | python3 -c '
import json,sys
for s in json.load(sys.stdin)["items"]:
    for ep in s["endpoints"]:
        print(ep["addresses"][0], "ready =", ep["conditions"].get("ready"), "←", ep.get("targetRef",{}).get("name",""))
'
kubectl -n demo rollout undo deploy/demo >/dev/null
kubectl -n demo rollout status deploy/demo --timeout=90s | tail -1
echo

echo "### 9 收尾：删 namespace 就是删掉里面的一切"
kubectl delete ns demo --wait=false
sleep 2
kubectl get ns | grep demo || echo "（namespace 正在终止；pod 会跟着一起没）"
echo
echo "集群还在，想继续玩就接着敲；要彻底清掉：kind delete cluster --name d70"
