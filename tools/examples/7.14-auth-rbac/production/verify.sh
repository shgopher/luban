#!/bin/sh
# 7.14 认证与 RBAC 生产版验证脚本
# 运行位置：kind 控制面容器内部（d78-control-plane），K8s v1.31.0
# 只创建 luban714 命名空间内的对象，不触碰集群既有对象；清理命令见 README（本次未执行）。
set -u
NS=luban714

say() { printf '\n===== %s =====\n' "$1"; }

say '0 环境与授权模式'
kubectl version --client -o yaml | grep gitVersion | head -1
kubectl config current-context
grep -- 'authorization-mode' /etc/kubernetes/manifests/kube-apiserver.yaml

say '1 建临时命名空间与最小对象'
kubectl create ns "$NS" 2>&1
kubectl -n "$NS" create sa api 2>&1
kubectl -n "$NS" create sa reader 2>&1
kubectl -n "$NS" create sa wrong 2>&1
kubectl -n "$NS" create configmap app-config --from-literal=env=prod 2>&1
kubectl -n "$NS" create configmap other-config --from-literal=env=dev 2>&1
kubectl -n "$NS" create secret generic db-pass --from-literal=p=1 2>&1

say '2 SA 的真实身份字符串（用户名 / 内置组）'
kubectl -n "$NS" get sa api -o jsonpath='{.metadata.namespace}/{.metadata.name}{"\n"}' 2>&1
printf '用户名推算：system:serviceaccount:%s:api\n' "$NS"

say '3 发一个最小 Role：只能 get 一个 ConfigMap'
cat >/tmp/rbac714.yaml <<'EOF'
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: cm-reader
  namespace: luban714
rules:
  - apiGroups: [""]
    resources: ["configmaps"]
    resourceNames: ["app-config"]
    verbs: ["get"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: cm-reader-rb
  namespace: luban714
subjects:
  - kind: ServiceAccount
    name: reader
    namespace: luban714
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: cm-reader
EOF
kubectl apply -f /tmp/rbac714.yaml 2>&1

say '4 can-i：同一身份、不同动作 / 不同对象'
printf 'get configmap app-config : '; kubectl auth can-i get configmap app-config -n "$NS" --as=system:serviceaccount:luban714:reader 2>&1
printf 'get configmap other-config: '; kubectl auth can-i get configmap other-config -n "$NS" --as=system:serviceaccount:luban714:reader 2>&1
printf 'list configmaps          : '; kubectl auth can-i list configmaps -n "$NS" --as=system:serviceaccount:luban714:reader 2>&1
printf 'get secrets              : '; kubectl auth can-i get secrets -n "$NS" --as=system:serviceaccount:luban714:reader 2>&1
printf '漏命名空间段的假身份      : '; kubectl auth can-i get configmap app-config -n "$NS" --as=system:serviceaccount:reader 2>&1

say '5 真发请求：带名字 get 成功 / 不带名字 list 被拒'
kubectl --as=system:serviceaccount:luban714:reader -n "$NS" get configmap app-config 2>&1 | head -6
kubectl --as=system:serviceaccount:luban714:reader -n "$NS" get configmap other-config 2>&1 | head -4
kubectl --as=system:serviceaccount:luban714:reader -n "$NS" get configmaps 2>&1 | head -4

say '6 401 与 403：直接打 apiserver 看状态码'
TOKEN=$(kubectl -n "$NS" create token reader 2>/dev/null)
printf 'no token      -> '; curl -sS --cacert /etc/kubernetes/pki/ca.crt https://127.0.0.1:6443/api/v1/namespaces/luban714/configmaps 2>&1 | tr -d '\n' | head -c 220; printf '\n'
printf 'bad token     -> '; curl -sS --cacert /etc/kubernetes/pki/ca.crt -H 'Authorization: Bearer definitely-not-a-jwt' https://127.0.0.1:6443/api/v1/namespaces/luban714/configmaps 2>&1 | tr -d '\n' | head -c 220; printf '\n'
printf 'good token 403-> '; curl -sS --cacert /etc/kubernetes/pki/ca.crt -H "Authorization: Bearer $TOKEN" https://127.0.0.1:6443/api/v1/namespaces/luban714/configmaps 2>&1 | tr -d '\n' | head -c 220; printf '\n'
printf 'good token 200-> '; curl -sS --cacert /etc/kubernetes/pki/ca.crt -H "Authorization: Bearer $TOKEN" https://127.0.0.1:6443/api/v1/namespaces/luban714/configmaps/app-config 2>&1 | tr -d '\n' | head -c 220; printf '\n'

say '7 TokenRequest 短期 token 的 duration'
SHORT=$(kubectl -n "$NS" create token api --duration=1h 2>/dev/null)
printf 'token 段数=%s\n' "$(printf '%s' "$SHORT" | awk -F. '{print NF}')"
printf '%s' "$SHORT" | cut -d. -f2 | tr '_-' '/+' | base64 -d 2>/dev/null | tr ',' '\n' | grep -E '"exp"|"iat"|"aud"' | head -5

say '8 错写 subject 名：绑定建成但不匹配'
cat >/tmp/rbac714-wrong.yaml <<'EOF'
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: l714-secret-reader
rules:
  - apiGroups: [""]
    resources: ["secrets"]
    verbs: ["get", "list"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: wrong-rb
  namespace: luban714
subjects:
  - kind: User
    name: system:serviceaccount:wrong
    apiGroup: rbac.authorization.k8s.io
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: l714-secret-reader
EOF
kubectl apply -f /tmp/rbac714-wrong.yaml 2>&1
kubectl -n "$NS" get rolebinding wrong-rb -o yaml | sed -n '/subjects:/,/roleRef:/p' 2>&1 | head -8
printf '真实 SA 能不能读 secrets: '
kubectl auth can-i get secrets -n "$NS" --as=system:serviceaccount:luban714:wrong 2>&1
printf '被错写成的那个 User 能不能读 secrets: '
kubectl auth can-i get secrets -n "$NS" --as='system:serviceaccount:wrong' 2>&1

say '9 不声明 serviceAccountName 的 Pod 用 default SA'
kubectl -n "$NS" run probe --image=busybox:1.36 --restart=Never -- sh -c 'sleep 300' 2>&1 | head -2
kubectl -n "$NS" get pod probe -o jsonpath='{.spec.serviceAccountName}{"\n"}' 2>&1

say '10 收尾：清理命令（本次不执行，见 README）'
printf 'kubectl delete ns luban714   # 只删本次自建命名空间\n'
