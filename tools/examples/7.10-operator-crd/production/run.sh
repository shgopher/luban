#!/bin/bash
# 远程 Ubuntu + Docker + kind v1.31 真集群复现 7.10：CRD / status 子资源 / 调谐 / finalizer / 准入拦截 / RBAC。
# 只创建自建命名空间 l710-op、CRD databases.example.com、VAP luban710-*、Role/SA 与其中的 CR/CM。
# 集群 d78 由外部预先建好；不删除、不修改任何既有对象。
set -u
ROOT=${L710_ROOT:-/root/luban710-verify-20261215}
K=${L710_KUBECTL:-/root/luban79-verify-20261215/bin/kubectl}
CTX=${L710_CTX:-kind-d78}
NS=l710-op
M="$ROOT/production/manifests"
GO=/usr/local/go/bin/go
kx() { "$K" --request-timeout=15s --context "$CTX" "$@"; }
cleanup() { [ -n "${PID:-}" ] && kill "$PID" 2>/dev/null || true; }
trap cleanup EXIT

echo "ENV k8s=$(kx get nodes d78-control-plane -o jsonpath='{.status.nodeInfo.kubeletVersion}') docker=$(docker version --format '{{.Server.Version}}') kernel=$(uname -r)"
echo "ENV-go=$($GO version) kubectl=$($K version --client --output=yaml | grep -m1 gitVersion)"

kx create ns "$NS" --dry-run=client -o yaml | kx apply -f - >/dev/null
kx apply -f "$M/crd.yaml" >/dev/null
kx wait --for=condition=Established crd/databases.example.com --timeout=60s >/dev/null
kx apply -f "$M/deletion-protection.yaml" >/dev/null
kx apply -f "$M/rbac.yaml" >/dev/null
echo "SETUP crd=$(kx get crd databases.example.com -o jsonpath='{.spec.versions[0].name}') status-subresource=$(kx get crd databases.example.com -o jsonpath='{.spec.versions[0].subresources.status}')"

echo "--- SCHEMA-VALIDATION ---"
kx apply -f "$M/db-valid.yaml"
bad=$(kx apply -f "$M/db-bad-version.yaml" 2>&1 || true)
echo "BAD-VERSION $(printf '%s' "$bad" | grep -m1 -E 'spec.version|Invalid value')"
bad=$(kx apply -f "$M/db-bad-storage.yaml" 2>&1 || true)
echo "BAD-STORAGE $(printf '%s' "$bad" | grep -m1 -E 'spec.storageGB|Invalid value')"

echo "--- RECONCILE-AND-STATUS ---"
KUBECTL_BIN="$K" KUBE_CONTEXT="$CTX" L710_NS="$NS" "$ROOT/bin/l710-controller" >"$ROOT/raw/controller.log" 2>&1 &
PID=$!
for i in $(seq 1 20); do
  phase=$(kx get database db-reconcile -n "$NS" -o jsonpath='{.status.phase}' 2>/dev/null || true)
  [ "$phase" = "Ready" ] && break
  sleep 1
done
echo "STATUS-1 phase=$(kx get database db-reconcile -n "$NS" -o jsonpath='{.status.phase}') observed=$(kx get database db-reconcile -n "$NS" -o jsonpath='{.status.observedGeneration}') gen=$(kx get database db-reconcile -n "$NS" -o jsonpath='{.metadata.generation}')"
uid1=$(kx get cm db-reconcile-config -n "$NS" -o jsonpath='{.metadata.uid}')
kx delete cm db-reconcile-config -n "$NS" >/dev/null
sleep 4
uid2=$(kx get cm db-reconcile-config -n "$NS" -o jsonpath='{.metadata.uid}')
echo "DRIFT cm-uid $uid1 -> $uid2 status=$(kx get database db-reconcile -n "$NS" -o jsonpath='{.status.phase}')"
fake=$(kx patch database db-reconcile -n "$NS" --type=merge -p '{"status":{"phase":"Fake"}}' 2>&1 || true)
echo "FAKE-STATUS patch-rc-done phase=$(kx get database db-reconcile -n "$NS" -o jsonpath='{.status.phase}') msg=$(printf '%s' "$fake" | head -1)"
kx patch database db-reconcile -n "$NS" --type=merge -p '{"spec":{"version":"1.3"}}' >/dev/null
sleep 4
echo "SPEC-2 gen=$(kx get database db-reconcile -n "$NS" -o jsonpath='{.metadata.generation}') observed=$(kx get database db-reconcile -n "$NS" -o jsonpath='{.status.observedGeneration}') cm-version=$(kx get cm db-reconcile-config -n "$NS" -o jsonpath='{.data.version}') status=$(kx get database db-reconcile -n "$NS" -o jsonpath='{.status.phase}')"
kx delete database db-reconcile -n "$NS" >/dev/null
sleep 4
echo "CASCADE cm=$(kx get cm db-reconcile-config -n "$NS" 2>&1 | tail -1)"

echo "--- FINALIZER ---"
kx apply -f "$M/db-finalizer.yaml" >/dev/null
kx delete database db-finalizer -n "$NS" --wait=false >/dev/null
sleep 4
echo "HOLD deleted-at=$(kx get database db-finalizer -n "$NS" -o jsonpath='{.metadata.deletionTimestamp}' 2>/dev/null) phase=$(kx get database db-finalizer -n "$NS" -o jsonpath='{.status.phase}' 2>/dev/null) finalizers=$(kx get database db-finalizer -n "$NS" -o jsonpath='{.metadata.finalizers}' 2>/dev/null)"
kx annotate database db-finalizer luban.io/cleanup=ok --overwrite -n "$NS" >/dev/null
for i in $(seq 1 15); do
  out=$(kx get database db-finalizer -n "$NS" 2>&1 || true)
  printf '%s' "$out" | grep -q 'NotFound' && break
  sleep 1
done
echo "RELEASED $(printf '%s' "$out" | tail -1)"

echo "--- ADMISSION-DENY ---"
kx apply -f "$M/db-protect.yaml" >/dev/null
deny=$(kx delete database db-protect -n "$NS" 2>&1 || true)
echo "VAP-DENY $(printf '%s' "$deny" | grep -m1 -E 'denied|deletion protection')"
kx annotate database db-protect luban.io/deletion-protection=false --overwrite -n "$NS" >/dev/null
kx delete database db-protect -n "$NS" >/dev/null
echo "VAP-ALLOW $(kx get database db-protect -n "$NS" 2>&1 | tail -1)"

echo "--- RBAC ---"
echo "limited-status=$(kx auth can-i patch databases/status -n "$NS" --as=system:serviceaccount:$NS:l710-limited) limited-spec=$(kx auth can-i patch databases -n "$NS" --as=system:serviceaccount:$NS:l710-limited) controller-status=$(kx auth can-i patch databases/status -n "$NS" --as=system:serviceaccount:$NS:l710-controller)"

echo "--- CONTROLLER-LOG ---"
tail -18 "$ROOT/raw/controller.log"
echo "ROLLBACK: 保留自建 CRD/VAP/ns/SA 供复核；未删除任何既有对象"
