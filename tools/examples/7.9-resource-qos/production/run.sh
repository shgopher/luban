#!/bin/bash
# 远程 Ubuntu + Docker + kind 真集群复现 7.9 资源限制与 QoS。
# 只创建自建命名空间 l79-qos / l79-limit / l79-quota 及其中的 Pod/LimitRange/ResourceQuota。
# 不删除、不修改任何既有对象；集群 d78 由外部预先建好。
set -u
ROOT=${L79_ROOT:-/root/luban79-verify-20261215}
K="$ROOT/bin/kubectl"
CTX=${L79_CTX:-kind-d78}
M="$ROOT/manifests"
kx() { "$K" --context "$CTX" "$@"; }

echo "ENV k8s=$(kx get nodes d78-control-plane -o jsonpath='{.status.nodeInfo.kubeletVersion}') docker=$(docker version --format '{{.Server.Version}}') kernel=$(uname -r)"
echo "ENV-host cgroup=$(stat -fc %T /sys/fs/cgroup/)"
echo "KUBELET-EVICTION $(docker exec d78-control-plane sh -c "grep -A4 '^evictionHard' /var/lib/kubelet/config.yaml | tr '\n' ' '")"

kx apply -f "$M/ns.yaml" >/dev/null
kx apply -f "$M/pods.yaml" >/dev/null
for p in guaranteed burstable besteffort memlimit throttle; do
  kx wait --for=condition=Ready "pod/$p" -n l79-qos --timeout=90s >/dev/null
done

echo "--- QOS-CLASS ---"
for p in guaranteed burstable besteffort memlimit throttle; do
  echo "$p $(kx get pod "$p" -n l79-qos -o jsonpath='{.status.qosClass}') req-cpu=$(kx get pod "$p" -n l79-qos -o jsonpath='{.spec.containers[0].resources.requests.cpu}') lim-cpu=$(kx get pod "$p" -n l79-qos -o jsonpath='{.spec.containers[0].resources.limits.cpu}') node=$(kx get pod "$p" -n l79-qos -o jsonpath='{.spec.nodeName}')"
done

echo "--- CGROUP-V2 ---"
for p in guaranteed burstable besteffort memlimit; do
  uid=$(kx get pod "$p" -n l79-qos -o jsonpath='{.metadata.uid}')
  node=$(kx get pod "$p" -n l79-qos -o jsonpath='{.spec.nodeName}')
  dir=$(docker exec "$node" sh -c "find /sys/fs/cgroup/kubelet.slice/kubelet-kubepods.slice -maxdepth 3 -name '*pod$(echo "$uid" | tr '-' '_')*' | head -1")
  if [ -n "$dir" ]; then
    echo "$p node=$node dir=$dir"
    docker exec "$node" sh -c "printf '  cpu.weight='; cat $dir/cpu.weight; printf '  cpu.max='; cat $dir/cpu.max; printf '  memory.max='; cat $dir/memory.max"
  else
    echo "$p node=$node cgroup-dir=NOT-FOUND uid=$uid"
  fi
done

echo "--- CPU-THROTTLE ---"
sleep 6
echo "cpu.stat-in-pod: $(kx exec -n l79-qos throttle -- cat /sys/fs/cgroup/cpu.stat 2>&1 | tr '\n' ' ')"
uid=$(kx get pod throttle -n l79-qos -o jsonpath='{.metadata.uid}')
node=$(kx get pod throttle -n l79-qos -o jsonpath='{.spec.nodeName}')
dir=$(docker exec "$node" sh -c "find /sys/fs/cgroup/kubelet.slice/kubelet-kubepods.slice -maxdepth 3 -name '*pod$(echo "$uid" | tr '-' '_')*' | head -1")
echo "cpu.stat-on-node($node $dir): $(docker exec "$node" sh -c "grep -E 'nr_periods|nr_throttled|throttled_usec' $dir/cpu.stat 2>/dev/null | tr '\n' ' '")"
echo "cpu.max-on-node: $(docker exec "$node" sh -c "cat $dir/cpu.max 2>/dev/null")"

echo "--- MEMORY-OOM ---"
for i in $(seq 1 40); do
  state=$(kx get pod oom -n l79-qos -o jsonpath='{.status.containerStatuses[0].state.terminated.reason}' 2>/dev/null || true)
  [ -n "$state" ] && break
  sleep 1
done
echo "oom reason=$(kx get pod oom -n l79-qos -o jsonpath='{.status.containerStatuses[0].state.terminated.reason}') exitCode=$(kx get pod oom -n l79-qos -o jsonpath='{.status.containerStatuses[0].state.terminated.exitCode}') phase=$(kx get pod oom -n l79-qos -o jsonpath='{.status.phase}')"
echo "oom note: Pod 失败后 cgroup 被 kubelet 回收，改读仍存活的 memlimit Pod（limits.memory=32Mi）"
uid=$(kx get pod memlimit -n l79-qos -o jsonpath='{.metadata.uid}')
node=$(kx get pod memlimit -n l79-qos -o jsonpath='{.spec.nodeName}')
dir=$(docker exec "$node" sh -c "find /sys/fs/cgroup/kubelet.slice/kubelet-kubepods.slice -maxdepth 3 -name '*pod$(echo "$uid" | tr '-' '_')*' | head -1")
echo "memlimit dir=$dir memory.max=$(docker exec "$node" sh -c "cat $dir/memory.max 2>/dev/null")"

echo "--- LIMITRANGE-DEFAULT ---"
kx apply -f "$M/limit.yaml" >/dev/null
kx wait --for=condition=Ready pod/defaulted -n l79-limit --timeout=90s >/dev/null
echo "defaulted qos=$(kx get pod defaulted -n l79-limit -o jsonpath='{.status.qosClass}') req-cpu=$(kx get pod defaulted -n l79-limit -o jsonpath='{.spec.containers[0].resources.requests.cpu}') req-mem=$(kx get pod defaulted -n l79-limit -o jsonpath='{.spec.containers[0].resources.requests.memory}') lim-cpu=$(kx get pod defaulted -n l79-limit -o jsonpath='{.spec.containers[0].resources.limits.cpu}') lim-mem=$(kx get pod defaulted -n l79-limit -o jsonpath='{.spec.containers[0].resources.limits.memory}')"
out=$(kx apply -f "$M/limit-denied.yaml" 2>&1 || true)
echo "LIMIT-REJECT: $(printf '%s' "$out" | grep -m1 -E 'Forbidden|must be less')"

echo "--- RESOURCEQUOTA ---"
kx apply -f "$M/quota.yaml" >/dev/null
kx wait --for=condition=Ready pod/q1 -n l79-quota --timeout=90s >/dev/null
echo "quota used: $(kx describe resourcequota compute -n l79-quota | grep -A5 'Resource' | tr '\n' ' ')"
out=$(kx apply -f "$M/quota-denied.yaml" 2>&1 || true)
echo "QUOTA-REJECT: $(printf '%s' "$out" | grep -m1 -E 'Forbidden|exceeded quota')"

echo "ROLLBACK: 保留自建命名空间 l79-qos/l79-limit/l79-quota 供复核；未删除任何既有对象"
