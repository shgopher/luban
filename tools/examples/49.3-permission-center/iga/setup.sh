#!/usr/bin/env bash
# 49.3 权限中心 · 真实身份源（Keycloak 25.0.6）准备脚本。
#
# 做四件事，全部走 admin REST API，可幂等重跑：
#   1) 仓库内 .cache/keycloak-25.0.6 没有就下载并解压，18088 端口起 start-dev；
#   2) 删掉旧 realm luban49 再建（连同 client / 用户 / 组一起重建）；
#   3) 建 confidential client perm-sync（service account），只授予同步需要的
#      realm-management 客户端角色；
#   4) 建用户 alice / bob、组 manager / finance，并落初始成员关系。
#
# 只用于本机演示：start-dev + 嵌入式 H2 文件库 + admin/admin，不要指向有数据的实例。
# 停止：kill "$(cat "$ROOT/.cache/49.3-iga/keycloak.pid")"（start-dev 不用 kc.sh stop）。

set -euo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/../../../.." && pwd)
CACHE="$ROOT/.cache"
KC_VER=25.0.6
KC_DIR="$CACHE/keycloak-$KC_VER"
KC_ZIP="$CACHE/keycloak-$KC_VER.zip"
KC_URL_DEFAULT="https://github.com/keycloak/keycloak/releases/download/$KC_VER/keycloak-$KC_VER.zip"
KC_SHA256="cfec876e5f3c1849756ce2d4327c708ddc6e24a86ab939a69787f19b503d8e36"

RUN_DIR="$CACHE/49.3-iga"
BODY="$RUN_DIR/last-body.json"
mkdir -p "$RUN_DIR"

B=${KEYCLOAK_URL:-http://127.0.0.1:18088}
PORT=${PORT:-18088}
ADMIN_USER=${KEYCLOAK_ADMIN:-admin}
ADMIN_PASS=${KEYCLOAK_ADMIN_PASSWORD:-admin}
REALM=${REALM:-luban49}
CLIENT=${CLIENT:-perm-sync}
CLIENT_SECRET=${CLIENT_SECRET:-perm-sync-secret-49.3}
TENANT=${TENANT:-t-001}

stamp() {
  python3 -c 'import time;t=time.time();print(time.strftime("%Y-%m-%dT%H:%M:%S",time.localtime())+f".{int(t%1*1000):03d}")'
}
log() { printf '[%s] %s\n' "$(stamp)" "$*"; }
evidence() { # 调用、http_code、秒
  printf '%s\t%s\t%s\t%s\n' "$(stamp)" "$1" "$2" "$3" >>"$RUN_DIR/curl-evidence.tsv"
}
die() { printf '错误：%s\n' "$*" >&2; exit 1; }

# ---------- 1. Keycloak 本体 ----------
command -v java >/dev/null || die "找不到 java（需要 Java 17+，本示例在 Java 21 上跑）"
command -v python3 >/dev/null || die "找不到 python3（解析 JSON 用）"

if [ ! -x "$KC_DIR/bin/kc.sh" ]; then
  if [ ! -f "$KC_ZIP" ]; then
    log "下载 Keycloak $KC_VER -> $KC_ZIP"
    curl -fL --retry 2 --connect-timeout 20 -o "$KC_ZIP" "$KC_URL_DEFAULT" ||
      die "下载 Keycloak 失败"
  else
    log "复用已存在的压缩包 $KC_ZIP"
  fi
  if command -v shasum >/dev/null; then
    GOT=$(shasum -a 256 "$KC_ZIP" | awk '{print $1}')
    [ "$GOT" = "$KC_SHA256" ] || die "Keycloak 压缩包 sha256 不匹配：$GOT"
    log "sha256 校验通过：$KC_SHA256"
  fi
  log "解压到 $CACHE"
  unzip -q "$KC_ZIP" -d "$CACHE"
fi
[ -x "$KC_DIR/bin/kc.sh" ] || die "Keycloak 解压后找不到 $KC_DIR/bin/kc.sh"

KC_PID_FILE="$RUN_DIR/keycloak.pid"
KC_LOG="$RUN_DIR/keycloak.log"
if curl -s -o /dev/null -w '%{http_code}' --max-time 3 "$B/realms/master" 2>/dev/null | grep -qx 200; then
  log "18088 上已有可用的 Keycloak，复用（日志见 $KC_LOG）"
else
  if lsof -nP -iTCP:"$PORT" -sTCP:LISTEN >/dev/null 2>&1; then
    die "端口 $PORT 已被占用但不是健康的 Keycloak；先停掉它"
  fi
  log "启动 Keycloak $KC_VER：kc.sh start-dev --http-port $PORT（日志 $KC_LOG）"
  (
    cd "$KC_DIR"
    KEYCLOAK_ADMIN="$ADMIN_USER" KEYCLOAK_ADMIN_PASSWORD="$ADMIN_PASS" \
      nohup bin/kc.sh start-dev --http-port "$PORT" >>"$KC_LOG" 2>&1 &
    echo $! >"$RUN_DIR/bootstrap.pid"
  )
  for i in $(seq 1 90); do
    if curl -s -o /dev/null -w '%{http_code}' --max-time 2 "$B/realms/master" 2>/dev/null | grep -qx 200; then
      break
    fi
    sleep 2
    [ "$i" = 90 ] && die "Keycloak 90 次（约 180s）仍未就绪，看 $KC_LOG"
  done
  # lsof 拿到真正监听端口的 java 进程，供 verify 结束后 kill
  JAVA_PID=$(lsof -nP -tiTCP:"$PORT" -sTCP:LISTEN | head -1 || true)
  if [ -n "${JAVA_PID:-}" ]; then echo "$JAVA_PID" >"$KC_PID_FILE"; fi
  log "Keycloak 就绪，java pid=${JAVA_PID:-unknown}（$KC_PID_FILE）"
fi

# ---------- 2. admin token ----------
fetch_token() { # path, form-body
  local path=$1 data=$2 code
  code=$(curl -sS --max-time 30 -o "$BODY" -w '%{http_code} %{time_total}' \
    -X POST -H 'Content-Type: application/x-www-form-urlencoded' \
    --data "$data" "$B$path")
  LAST_CODE=${code%% *}
  LAST_TIME=${code#* }
  printf '[%s] %-6s %-62s http=%s %.3fs\n' "$(stamp)" POST "$path" "$LAST_CODE" "$LAST_TIME" >&2
  evidence "POST $path" "$LAST_CODE" "$LAST_TIME"
  if [ "$LAST_CODE" -ge 400 ]; then
    printf '        响应: %s\n' "$(tr -d '\n' <"$BODY" | cut -c1-300)" >&2
    return 1
  fi
}

fetch_token "/realms/master/protocol/openid-connect/token" \
  "grant_type=password&client_id=admin-cli&username=$ADMIN_USER&password=$ADMIN_PASS"
ADMIN_TOKEN=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["access_token"])' "$BODY")

api() { # method, path, [json]
  local method=$1 path=$2 data=${3-} code
  if [ -n "$data" ]; then
    code=$(curl -sS --max-time 30 -o "$BODY" -w '%{http_code} %{time_total}' \
      -X "$method" -H "Authorization: Bearer $ADMIN_TOKEN" \
      -H 'Content-Type: application/json' -d "$data" "$B$path")
  else
    code=$(curl -sS --max-time 30 -o "$BODY" -w '%{http_code} %{time_total}' \
      -X "$method" -H "Authorization: Bearer $ADMIN_TOKEN" "$B$path")
  fi
  LAST_CODE=${code%% *}
  LAST_TIME=${code#* }
  printf '[%s] %-6s %-62s http=%s %.3fs\n' "$(stamp)" "$method" "$path" "$LAST_CODE" "$LAST_TIME" >&2
  evidence "$method $path" "$LAST_CODE" "$LAST_TIME"
  if [ "$LAST_CODE" -ge 400 ]; then
    printf '        响应: %s\n' "$(tr -d '\n' <"$BODY" | cut -c1-300)" >&2
    return 1
  fi
}
jget() { python3 -c "$1" "$BODY"; }

# ---------- 3. realm / client / 角色 ----------
log "重建 realm $REALM（先删后建，旧数据不保留）"
if curl -s -o /dev/null -w '%{http_code}' -X DELETE \
  -H "Authorization: Bearer $ADMIN_TOKEN" "$B/admin/realms/$REALM" | grep -qx 204; then
  log "已删除旧 realm $REALM"
else
  log "旧 realm $REALM 不存在，跳过删除"
fi

api POST "/admin/realms" "{\"realm\":\"$REALM\",\"enabled\":true,\"accessTokenLifespan\":300,\"displayName\":\"49.3 权限中心\"}"

# confidential client：只开 service account，不开浏览器登录 / 密码模式
api POST "/admin/realms/$REALM/clients" \
  "{\"clientId\":\"$CLIENT\",\"name\":\"49.3 permission sync\",\"enabled\":true,\"publicClient\":false,\"secret\":\"$CLIENT_SECRET\",\"serviceAccountsEnabled\":true,\"standardFlowEnabled\":false,\"implicitFlowEnabled\":false,\"directAccessGrantsEnabled\":false}"

api GET "/admin/realms/$REALM/clients?clientId=$CLIENT"
CLIENT_UUID=$(jget 'import json,sys;d=json.load(open(sys.argv[1]));print(d[0]["id"])')
api GET "/admin/realms/$REALM/clients/$CLIENT_UUID/service-account-user"
SA_ID=$(jget 'import json,sys;print(json.load(open(sys.argv[1]))["id"])')
log "service account user id=$SA_ID"

api GET "/admin/realms/$REALM/clients?clientId=realm-management"
RM_ID=$(jget 'import json,sys;d=json.load(open(sys.argv[1]));print(d[0]["id"])')
api GET "/admin/realms/$REALM/clients/$RM_ID/roles"
ROLE_BODY=$(python3 -c '
import json,sys
want={"view-realm","view-users","query-users","query-groups"}
d=json.load(open(sys.argv[1]))
print(json.dumps([{"id":r["id"],"name":r["name"]} for r in d if r["name"] in want]))
' "$BODY")
api POST "/admin/realms/$REALM/users/$SA_ID/role-mappings/clients/$RM_ID" "$ROLE_BODY"

# ---------- 4. 用户 / 组 / 成员 ----------
make_user() { # username, first
  api POST "/admin/realms/$REALM/users" \
    "{\"username\":\"$1\",\"enabled\":true,\"email\":\"$1@example.com\",\"emailVerified\":true,\"firstName\":\"$2\",\"lastName\":\"Luban\",\"attributes\":{\"tenant_id\":[\"$TENANT\"]}}"
}
make_user alice Alice
make_user bob Bob

api POST "/admin/realms/$REALM/groups" "{\"name\":\"finance\"}"
api POST "/admin/realms/$REALM/groups" "{\"name\":\"manager\"}"

get_user_id() {
  api GET "/admin/realms/$REALM/users?username=$1&exact=true"
  jget 'import json,sys;print(json.load(open(sys.argv[1]))[0]["id"])'
}
get_group_id() {
  api GET "/admin/realms/$REALM/groups?search=$1&briefRepresentation=true"
  python3 -c '
import json,sys
name=sys.argv[1]
d=json.load(open(sys.argv[2]))
print(next(g["id"] for g in d if g["name"]==name))
' "$1" "$BODY"
}

ALICE_ID=$(get_user_id alice)
BOB_ID=$(get_user_id bob)
MANAGER_GID=$(get_group_id manager)
FINANCE_GID=$(get_group_id finance)
log "alice=$ALICE_ID manager_group=$MANAGER_GID"
log "bob=$BOB_ID finance_group=$FINANCE_GID"

api PUT "/admin/realms/$REALM/users/$ALICE_ID/groups/$MANAGER_GID"
api PUT "/admin/realms/$REALM/users/$BOB_ID/groups/$FINANCE_GID"

# ---------- 5. 自检 ----------
api GET "/admin/serverinfo"
SERVER_VER=$(jget 'import json,sys;print(json.load(open(sys.argv[1]))["systemInfo"]["version"])')
log "Keycloak serverinfo version=$SERVER_VER"

api GET "/admin/realms/$REALM/groups?briefRepresentation=true"
python3 - "$BODY" "$REALM" <<'PY'
import json, sys
groups = json.load(open(sys.argv[1]))
print(f"realm {sys.argv[2]} 的组：")
for g in groups:
    print(f"  - {g['name']} (id={g['id']})")
PY

api GET "/admin/realms/$REALM/groups/$MANAGER_GID/members?briefRepresentation=true"
python3 -c '
import json,sys
print("manager 组成员：" + ", ".join(u["username"] for u in json.load(open(sys.argv[1]))))
' "$BODY"
api GET "/admin/realms/$REALM/groups/$FINANCE_GID/members?briefRepresentation=true"
python3 -c '
import json,sys
print("finance 组成员：" + ", ".join(u["username"] for u in json.load(open(sys.argv[1]))))
' "$BODY"

# 断言：初始成员关系正确
grep -q "PUT /admin/realms/$REALM/users/$ALICE_ID/groups/$MANAGER_GID	204	" "$RUN_DIR/curl-evidence.tsv" ||
  die "alice -> manager 成员关系未返回 204"
grep -q "PUT /admin/realms/$REALM/users/$BOB_ID/groups/$FINANCE_GID	204	" "$RUN_DIR/curl-evidence.tsv" ||
  die "bob -> finance 成员关系未返回 204"

cat <<EOF

身份源就绪：
  Keycloak $SERVER_VER @ $B（realm $REALM）
  client $CLIENT：service account，密钥 $CLIENT_SECRET
  用户 alice ∈ manager，bob ∈ finance
  停止：kill "\$(cat $KC_PID_FILE)"
EOF
