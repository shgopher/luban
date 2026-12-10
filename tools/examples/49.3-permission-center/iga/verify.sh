#!/usr/bin/env bash
# 49.3 权限中心 · 真实身份源对接 → 授权回收 的一键复跑。
#
# 链路：Keycloak(realm luban49) --client_credentials--> sync/main.go --SQLite-->
#        user_role / permission_audit --decide--> true/false
#
# 三步：a) 初始同步 2 条授权；b) admin API 把 alice 移出 manager，同步后回收；
#       c) 加回 manager，同步后恢复。每一步的 curl 状态码、耗时、真实时间都落盘。
set -euo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/../../../.." && pwd)
cd "$HERE"

RUN_DIR="$ROOT/.cache/49.3-iga"
mkdir -p "$RUN_DIR"
LOG="$RUN_DIR/verify-$(date +%Y%m%d-%H%M%S).log"
export GOFLAGS=${GOFLAGS:--mod=mod}
export GOMODCACHE=${GOMODCACHE:-$ROOT/.cache/gomod}
export GOCACHE=${GOCACHE:-$ROOT/.cache/gocache}

# 全程留痕：屏幕一份、日志文件一份。
# 用命名管道而不是进程替换：某些沙箱会拒绝写 /dev/fd/*。
exec 3>&1
FIFO="$RUN_DIR/.verify.pipe"
rm -f "$FIFO"
mkfifo "$FIFO"
(
  while IFS= read -r line; do
    printf '%s\n' "$line" >>"$LOG"
    printf '%s\n' "$line" >&3
  done <"$FIFO"
) &
LOGGER_PID=$!
exec >"$FIFO" 2>&1
cleanup() {
  exec 1>&- 2>&-
  wait "$LOGGER_PID" 2>/dev/null || true
  cp "$LOG" "$HERE/verify.out" 2>/dev/null || true
  cp "$EVIDENCE" "$HERE/curl-evidence.tsv" 2>/dev/null || true
  rm -f "$FIFO"
}
trap cleanup EXIT

B=${KEYCLOAK_URL:-http://127.0.0.1:18088}
REALM=${REALM:-luban49}
CLIENT=${CLIENT:-perm-sync}
CLIENT_SECRET=${CLIENT_SECRET:-perm-sync-secret-49.3}
DB=${DB:-permcenter.db}
ALICE=${ALICE:-alice}
BOB=${BOB:-bob}
EVIDENCE="$RUN_DIR/curl-evidence.tsv"

stamp() {
  python3 -c 'import time;t=time.time();print(time.strftime("%Y-%m-%dT%H:%M:%S",time.localtime())+f".{int(t%1*1000):03d}")'
}
log() { printf '[%s] %s\n' "$(stamp)" "$*"; }
section() { printf '\n[%s] ===== %s =====\n' "$(stamp)" "$*"; }
evidence() { printf '%s\t%s\t%s\t%s\n' "$(stamp)" "$1" "$2" "$3" >>"$EVIDENCE"; }
die() { printf '❌ %s\n' "$*" >&2; exit 1; }

check() { # 描述、期望、实际
  if [ "$2" = "$3" ]; then
    printf '✅ %s：%s\n' "$1" "$3"
  else
    printf '❌ %s：期望 %s，实际 %s\n' "$1" "$2" "$3"
    exit 1
  fi
}

command -v sqlite3 >/dev/null || die "找不到 sqlite3"
command -v python3 >/dev/null || die "找不到 python3"
command -v go >/dev/null || die "找不到 go"

: >"$EVIDENCE" # 每次复跑只保留本次证据

section "0. 启动 Keycloak 并准备 realm / client / 用户 / 组"
bash "$HERE/setup.sh"

# admin token（master realm，仅用于改组成员关系；与 sync 的 service account 是两条路径）
TOKEN_JSON="$RUN_DIR/admin-token.json"
TOKEN_META=$(curl -sS -o "$TOKEN_JSON" -w '%{http_code} %{time_total}' \
  -X POST -H 'Content-Type: application/x-www-form-urlencoded' \
  --data "grant_type=password&client_id=admin-cli&username=${KEYCLOAK_ADMIN:-admin}&password=${KEYCLOAK_ADMIN_PASSWORD:-admin}" \
  "$B/realms/master/protocol/openid-connect/token")
CODE=${TOKEN_META%% *}; SECS=${TOKEN_META#* }
log "POST /realms/master/protocol/openid-connect/token (admin-cli) http=$CODE ${SECS}s"
evidence "POST /realms/master/protocol/openid-connect/token (admin-cli)" "$CODE" "$SECS"
[ "$CODE" = 200 ] || die "admin token 失败（http=$CODE）"
TOKEN=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["access_token"])' "$TOKEN_JSON")

# 同步器用的那条 client_credentials 通道，也用 curl 探一次，状态码进证据
SA_META=$(curl -sS -o "$RUN_DIR/client-token.json" -w '%{http_code} %{time_total}' \
  -X POST -H 'Content-Type: application/x-www-form-urlencoded' \
  --data "grant_type=client_credentials&client_id=$CLIENT&client_secret=$CLIENT_SECRET" \
  "$B/realms/$REALM/protocol/openid-connect/token")
SA_CODE=${SA_META%% *}; SA_SECS=${SA_META#* }
log "POST /realms/$REALM/protocol/openid-connect/token (client_credentials) http=$SA_CODE ${SA_SECS}s"
evidence "POST /realms/$REALM/protocol/openid-connect/token (client_credentials)" "$SA_CODE" "$SA_SECS"
[ "$SA_CODE" = 200 ] || die "perm-sync client_credentials 失败（http=$SA_CODE）"

kc_api() { # method, path, [json]
  local method=$1 path=$2 data=${3-} code
  if [ -n "$data" ]; then
    code=$(curl -sS --max-time 30 -o "$RUN_DIR/kc-body.json" -w '%{http_code} %{time_total}' \
      -X "$method" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d "$data" "$B$path")
  else
    code=$(curl -sS --max-time 30 -o "$RUN_DIR/kc-body.json" -w '%{http_code} %{time_total}' \
      -X "$method" -H "Authorization: Bearer $TOKEN" "$B$path")
  fi
  LAST_CODE=${code%% *}
  printf '[%s] %-6s %-62s http=%s %.3fs\n' "$(stamp)" "$method" "$path" "$LAST_CODE" "${code#* }" >&2
  evidence "$method $path" "$LAST_CODE" "${code#* }"
  if [ "$LAST_CODE" -ge 400 ]; then
    printf '        响应: %s\n' "$(tr -d '\n' <"$RUN_DIR/kc-body.json" | cut -c1-300)" >&2
    return 1
  fi
}
jget() { python3 -c "$1" "$RUN_DIR/kc-body.json"; }

kc_api GET "/admin/realms/$REALM/users?username=$ALICE&exact=true"
ALICE_ID=$(jget 'import json,sys;print(json.load(open(sys.argv[1]))[0]["id"])')
kc_api GET "/admin/realms/$REALM/groups?search=manager&briefRepresentation=true"
MANAGER_GID=$(python3 -c '
import json,sys
d=json.load(open(sys.argv[1])); print(next(g["id"] for g in d if g["name"]=="manager"))
' "$RUN_DIR/kc-body.json")
log "alice_id=$ALICE_ID manager_group_id=$MANAGER_GID"

rows() { sqlite3 "$DB" "SELECT uid || '->' || role_id FROM user_role ORDER BY uid, role_id;"; }
count() { sqlite3 "$DB" "SELECT count(*) FROM user_role;"; }
audit_count() { sqlite3 "$DB" "SELECT count(*) FROM permission_audit WHERE action='$1';" ; }
show_db() {
  echo "--- user_role ---"
  sqlite3 -header -column "$DB" \
    "SELECT uid, role_id, tenant_id, granted_by, granted_at FROM user_role ORDER BY uid, role_id;"
  echo "--- permission_audit ---"
  sqlite3 -header -column "$DB" \
    "SELECT id, actor, subject, code, action, ts, substr(note,1,58) AS note FROM permission_audit ORDER BY id;"
}
assert_decision() { # want true|false
  local out
  out=$(go run ./sync -decide-only 2>&1)
  printf '%s\n' "$out"
  printf '%s\n' "$out" | grep -q "判定结果：$1 " || die "判定应为 $1"
}

# ------------------------------------------------------------------
section "a. 初始同步：alice -> manager、bob -> finance"
rm -f "$DB" "$DB-wal" "$DB-shm"
go run ./sync
check "初始授权行数" "2" "$(count)"
check "初始授权内容" "alice->manager
bob->finance" "$(rows)"
check "初始 grant 审计条数" "2" "$(audit_count grant)"
show_db
assert_decision true

# ------------------------------------------------------------------
section "b. admin API 把 alice 移出 manager 组 -> 再同步 -> 授权回收"
kc_api DELETE "/admin/realms/$REALM/users/$ALICE_ID/groups/$MANAGER_GID"
check "移出组成员 HTTP 状态" "204" "$LAST_CODE"
log "已移出：alice 不再是 manager 组成员"

go run ./sync
check "回收后授权行数" "1" "$(count)"
check "回收后剩余授权" "bob->finance" "$(rows)"
check "revoke 审计条数" "1" "$(audit_count revoke)"
check "revoke 审计主体" "alice" "$(sqlite3 "$DB" "SELECT subject FROM permission_audit WHERE action='revoke' ORDER BY id DESC LIMIT 1;")"
check "revoke 审计对象" "role:manager" "$(sqlite3 "$DB" "SELECT code FROM permission_audit WHERE action='revoke' ORDER BY id DESC LIMIT 1;")"
show_db
assert_decision false

# ------------------------------------------------------------------
section "c. admin API 把 alice 加回 manager 组 -> 再同步 -> 授权恢复"
kc_api PUT "/admin/realms/$REALM/users/$ALICE_ID/groups/$MANAGER_GID"
check "加回组成员 HTTP 状态" "204" "$LAST_CODE"
log "已加回：alice 重新成为 manager 组成员"

go run ./sync
check "恢复后授权行数" "2" "$(count)"
check "恢复后授权内容" "alice->manager
bob->finance" "$(rows)"
check "累计 grant 审计条数" "3" "$(audit_count grant)"
check "revoke 审计条数（不应增加）" "1" "$(audit_count revoke)"
show_db
assert_decision true

# ------------------------------------------------------------------
section "d. 本次复跑的 curl 证据（真实时间 / 状态码 / 耗时）"
printf '%-27s %-72s %-5s %s\n' "时间" "调用" "HTTP" "耗时(s)"
awk -F'\t' '{printf "%-27s %-72s %-5s %s\n", $1, $2, $3, $4}' "$EVIDENCE"

has_call() { # 子串、期望状态
  awk -F'\t' -v key="$1" -v want="$2" 'index($2, key) > 0 && $3 == want {found=1} END {exit !found}' "$EVIDENCE"
}
has_call "token (admin-cli)" 200 || die "证据里缺 admin token 200"
has_call "token (client_credentials)" 200 || die "证据里缺 client_credentials 200"
has_call "GET /admin/realms/$REALM/groups" 200 || die "证据里缺组查询 200"
has_call "DELETE /admin/realms/$REALM/users/$ALICE_ID/groups/$MANAGER_GID" 204 ||
  die "证据里缺 DELETE 成员 204"
has_call "PUT /admin/realms/$REALM/users/$ALICE_ID/groups/$MANAGER_GID" 204 ||
  die "证据里缺 PUT 成员 204"

echo
echo "✅ 全链路通过：2 条授权 -> 移出组后 1 条 + 1 条 revoke 审计 -> 加回后 2 条；判定 true -> false -> true"
echo "日志：$LOG"
echo "curl 证据：$EVIDENCE"
echo "停止 Keycloak：kill \"\$(cat $RUN_DIR/keycloak.pid)\""
