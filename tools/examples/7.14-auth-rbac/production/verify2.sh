#!/bin/sh
# 7.14 补充验证：修正 can-i 带对象名的写法，拆清 401/403 的边界
set -u
NS=luban714
say() { printf '\n===== %s =====\n' "$1"; }

say '4b can-i 带对象名：resource/name 写法'
printf 'get configmap/app-config        : '; kubectl auth can-i get configmap/app-config -n "$NS" --as=system:serviceaccount:luban714:reader 2>&1
printf 'get configmap/other-config      : '; kubectl auth can-i get configmap/other-config -n "$NS" --as=system:serviceaccount:luban714:reader 2>&1
printf 'list configmaps                 : '; kubectl auth can-i list configmaps -n "$NS" --as=system:serviceaccount:luban714:reader 2>&1
printf 'get configmap/app-config 假身份  : '; kubectl auth can-i get configmap/app-config -n "$NS" --as=system:serviceaccount:reader 2>&1

say '6b 三种请求的状态码与 message/code 全文'
TOKEN=$(kubectl -n "$NS" create token reader 2>/dev/null)
for spec in "anon|" "bad|Authorization: Bearer definitely-not-a-jwt" "good|Authorization: Bearer $TOKEN"; do
  label=${spec%%|*}; hdr=${spec#*|}
  if [ -n "$hdr" ]; then
    body=$(curl -sS --cacert /etc/kubernetes/pki/ca.crt -H "$hdr" https://127.0.0.1:6443/api/v1/namespaces/luban714/configmaps 2>&1)
  else
    body=$(curl -sS --cacert /etc/kubernetes/pki/ca.crt https://127.0.0.1:6443/api/v1/namespaces/luban714/configmaps 2>&1)
  fi
  printf '%s: ' "$label"
  printf '%s' "$body" | tr -d '\n' | tr -s ' ' | sed -E 's/.*"message": "([^"]*)".*"reason": "([^"]*)".*"code": ([0-9]+).*/message=\1 reason=\2 code=\3/'
  printf '\n'
done

say '6c 看匿名身份的真实用户名（谁在发这个 403）'
curl -sS --cacert /etc/kubernetes/pki/ca.crt https://127.0.0.1:6443/api/v1/namespaces/luban714/configmaps 2>&1 | tr -d '\n' | tr -s ' ' | head -c 260; printf '\n'

say '7b token exp-iat 换算秒数'
SHORT=$(kubectl -n "$NS" create token api --duration=1h 2>/dev/null)
PAYLOAD=$(printf '%s' "$SHORT" | cut -d. -f2 | tr '_-' '/+')
EXP=$(printf '%s' "$PAYLOAD" | base64 -d 2>/dev/null | sed -E 's/.*"exp":([0-9]+).*/\1/')
IAT=$(printf '%s' "$PAYLOAD" | base64 -d 2>/dev/null | sed -E 's/.*"iat":([0-9]+).*/\1/')
printf 'exp=%s iat=%s 差=%s 秒\n' "$EXP" "$IAT" "$((EXP-IAT))"

say '8b 错写 subject 的绑定与真正匹配的绑定对比'
kubectl -n "$NS" get rolebinding wrong-rb cm-reader-rb -o jsonpath='{range .items[*]}{.metadata.name}{" -> kind="}{.subjects[0].kind}{" name="}{.subjects[0].name}{"\n"}{end}' 2>&1
printf 'reader 能读 app-config : '; kubectl auth can-i get configmap/app-config -n "$NS" --as=system:serviceaccount:luban714:reader 2>&1
printf 'api 能读 app-config    : '; kubectl auth can-i get configmap/app-config -n "$NS" --as=system:serviceaccount:luban714:api 2>&1
