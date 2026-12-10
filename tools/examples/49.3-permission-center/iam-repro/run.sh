#!/usr/bin/env bash
# 49.3 iam 真机复现：MySQL 3308 / Redis 6391 / Mongo 27018
# iam-apiserver 18080(http)+18081(grpc)+18443(https)
# iam-authz-server 19090(http)+19443(https)
#
# 用法:
#   ./run.sh              # 起全套、跑复现、结束自动停掉本脚本起的进程
#   KEEP=1 ./run.sh       # 结束后保留进程，便于手工继续观察
#   ./run.sh stop         # 只停掉 pid 文件记录的进程
#
# 依赖: go, openssl, mysql/mysqld, redis-server/redis-cli, curl, mongosh(可选),
#       Rosetta(macOS arm64 上跑 x86_64 MongoDB 4.4 需要)
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$HERE/../../../.." && pwd)"
IAM_REPO="${IAM_REPO:-/Users/shgopher/Desktop/github-projects/iam}"

CACHE="$ROOT/.cache"
SRC="$CACHE/iam-src"
BIN="$CACHE/iam-bin"
RUN="$CACHE/iam-run"
CONF="$HERE/config"
EVID="$HERE/evidence"

MYSQL_PORT="${MYSQL_PORT:-3308}"
REDIS_PORT="${REDIS_PORT:-6391}"
MONGO_PORT="${MONGO_PORT:-27018}"
APISERVER_HTTP=18080
APISERVER_HTTPS=18443
APISERVER_GRPC=18081
AUTHZ_HTTP=19090
AUTHZ_HTTPS=19443
PUMP_HEALTH=17070

MYSQL_DATA="$CACHE/iam-mysql"
MONGO_DATA="$CACHE/iam-mongo44"
MONGO_DIR="$CACHE/mongodb-macos-x86_64-4.4.29"
MONGO_TGZ="$CACHE/mongodb-4.4.29-x86.tgz"

mkdir -p "$RUN" "$BIN" "$EVID" "$RUN/config"

log()  { printf '\n\033[1;34m==> %s\033[0m\n' "$*"; }
ok()   { printf '\033[1;32m[OK]\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33m[WARN]\033[0m %s\n' "$*"; }

stop_all() {
  local f pid
  for f in "$RUN/pump.pid" "$RUN/authzserver.pid" "$RUN/apiserver.pid" "$RUN/mongod.pid"; do
    [ -f "$f" ] || continue
    pid="$(cat "$f" 2>/dev/null || true)"
    [ -n "${pid:-}" ] && kill "$pid" 2>/dev/null || true
    rm -f "$f"
  done
  redis-cli -p "$REDIS_PORT" shutdown nosave >/dev/null 2>&1 || true
  mysqladmin --socket="$RUN/mysql.sock" -uroot shutdown >/dev/null 2>&1 || true
  rm -rf "$HERE/analytics-data"
}

if [ "${1:-}" = "stop" ]; then
  stop_all
  ok "stopped"
  exit 0
fi

cleanup() {
  local rc=$?
  if [ "${KEEP:-0}" = "1" ]; then
    warn "KEEP=1, 进程保留；停止请执行: $0 stop"
  else
    stop_all
  fi
  exit $rc
}
trap cleanup EXIT INT TERM

# ---------------------------------------------------------------- 1. source + build
log "1/8 准备源码副本与构建"
if [ ! -d "$SRC/cmd/iam-apiserver" ]; then
  cp -R "$IAM_REPO/." "$SRC/"
  rm -rf "$SRC/.git"
fi

export GOFLAGS=-mod=mod
# iam 自带 go.work；Go 1.27 在 workspace 模式下不允许 -mod=mod
export GOWORK=off
export GOMODCACHE="$CACHE/gomod"
export GOCACHE="$CACHE/gocache"

for b in iam-apiserver iam-authz-server iam-pump iamctl; do
  ( cd "$SRC" && go build -o "$BIN/$b" "./cmd/$b" )
  ok "built $b ($(du -h "$BIN/$b" | cut -f1))"
done

# ---------------------------------------------------------------- 2. certs + config
log "2/8 证书与配置"
mkdir -p "$HERE/certs"
if [ ! -f "$HERE/certs/ca.pem" ]; then
  ( cd "$HERE/certs"
    openssl req -x509 -newkey rsa:2048 -nodes -keyout ca-key.pem -out ca.pem -days 3650 \
      -subj "/CN=iam-repro-ca/O=luban" 2>/dev/null
    cat > server.cnf <<'EOF'
[req]
distinguished_name=dn
req_extensions=ext
prompt=no
[dn]
CN=iam-apiserver
O=luban
[ext]
subjectAltName=IP:127.0.0.1,DNS:localhost,DNS:iam-apiserver
keyUsage=digitalSignature,keyEncipherment
extendedKeyUsage=serverAuth,clientAuth
EOF
    openssl req -newkey rsa:2048 -nodes -keyout server-key.pem -out server.csr -config server.cnf 2>/dev/null
    openssl x509 -req -in server.csr -CA ca.pem -CAkey ca-key.pem -CAcreateserial \
      -out server.pem -days 3650 -extfile server.cnf -extensions ext 2>/dev/null
  )
fi
for f in iam-apiserver iam-authz-server iam-pump; do
  sed "s#/Users/shgopher/Desktop/family/luban#$ROOT#g" "$CONF/$f.yaml" > "$RUN/config/$f.yaml"
done
ok "configs -> $RUN/config"
"$BIN/iam-apiserver" --config="$RUN/config/iam-apiserver.yaml" --version 2>/dev/null | tail -7 || true

# ---------------------------------------------------------------- 3. MySQL
log "3/8 MySQL :$MYSQL_PORT"
if ! mysqladmin -h127.0.0.1 -P"$MYSQL_PORT" -uroot ping >/dev/null 2>&1; then
  if [ ! -d "$MYSQL_DATA/mysql" ]; then
    rm -rf "$MYSQL_DATA"; mkdir -p "$MYSQL_DATA"
    mysqld --initialize-insecure --datadir="$MYSQL_DATA" --basedir=/opt/homebrew >"$RUN/mysql-init.log" 2>&1
  fi
  mysqld --datadir="$MYSQL_DATA" --basedir=/opt/homebrew --port="$MYSQL_PORT" \
    --socket="$RUN/mysql.sock" --pid-file="$RUN/mysql.pid" --log-error="$RUN/mysqld.log" \
    --bind-address=127.0.0.1 --mysqlx=OFF >"$RUN/mysqld.stdout" 2>&1 &
  for _ in $(seq 1 40); do
    mysqladmin -h127.0.0.1 -P"$MYSQL_PORT" -uroot ping >/dev/null 2>&1 && break
    sleep 0.5
  done
fi
mysql --socket="$RUN/mysql.sock" -uroot -e \
  "CREATE USER IF NOT EXISTS 'iam'@'127.0.0.1' IDENTIFIED BY 'iam123456';
   GRANT ALL PRIVILEGES ON *.* TO 'iam'@'127.0.0.1' WITH GRANT OPTION; FLUSH PRIVILEGES;"
if ! mysql -h127.0.0.1 -P"$MYSQL_PORT" -uiam -piam123456 -N -e "use iam; select 1 from policy limit 1" >/dev/null 2>&1; then
  mysql --socket="$RUN/mysql.sock" -uroot < "$SRC/configs/iam.sql"
  ok "loaded configs/iam.sql"
fi
ok "mysql ready; tables: $(mysql -h127.0.0.1 -P"$MYSQL_PORT" -uiam -piam123456 -N -e 'use iam; show tables' 2>/dev/null | tr '\n' ' ')"

# ---------------------------------------------------------------- 4. Redis
log "4/8 Redis :$REDIS_PORT"
if ! redis-cli -p "$REDIS_PORT" ping >/dev/null 2>&1; then
  mkdir -p "$CACHE/iam-redis"
  redis-server --port "$REDIS_PORT" --bind 127.0.0.1 --save '' --appendonly no \
    --dir "$CACHE/iam-redis" >"$RUN/redis.log" 2>&1 &
  sleep 1
fi
redis-cli -p "$REDIS_PORT" ping >/dev/null && ok "redis ready"

# ---------------------------------------------------------------- 5. apiserver
log "5/8 iam-apiserver 18080/18081/18443"
"$BIN/iam-apiserver" --config="$RUN/config/iam-apiserver.yaml" >"$RUN/apiserver.stdout" 2>&1 &
echo $! > "$RUN/apiserver.pid"
for _ in $(seq 1 40); do
  curl -sf "http://127.0.0.1:$APISERVER_HTTP/healthz" >/dev/null 2>&1 && break
  sleep 0.5
done
curl -sf "http://127.0.0.1:$APISERVER_HTTP/healthz" >/dev/null
ok "apiserver healthz ok"

TOKEN="$(curl -s -XPOST -H'Content-Type: application/json' \
  -d'{"username":"admin","password":"Admin@2021"}' \
  "http://127.0.0.1:$APISERVER_HTTP/login" | sed -E 's/.*"token":"([^"]+)".*/\1/')"
[ -n "$TOKEN" ] || { echo "login failed"; exit 1; }
ok "login as admin (token ${#TOKEN} bytes)"

curl -s -XPOST -H'Content-Type: application/json' \
  -d'{"metadata":{"name":"alice"},"nickname":"alice","email":"alice@example.com","password":"Alice@2021","phone":"18100000001"}' \
  "http://127.0.0.1:$APISERVER_HTTP/v1/users" >/dev/null || true

SECRET_JSON="$(curl -s -XPOST -H'Content-Type: application/json' -H"Authorization: Bearer $TOKEN" \
  -d'{"metadata":{"name":"authztest"},"expires":0,"description":"admin secret"}' \
  "http://127.0.0.1:$APISERVER_HTTP/v1/secrets")"
if ! echo "$SECRET_JSON" | grep -q secretID; then
  SECRET_JSON="$(curl -s -H"Authorization: Bearer $TOKEN" "http://127.0.0.1:$APISERVER_HTTP/v1/secrets/authztest")"
fi
SID="$(echo "$SECRET_JSON" | sed -E 's/.*"secretID":"([^"]+)".*/\1/')"
SKEY="$(echo "$SECRET_JSON" | sed -E 's/.*"secretKey":"([^"]+)".*/\1/')"
ok "secret: $SID"

POLICY_BODY='{"metadata":{"name":"authztest"},"policy":{"description":"One policy to rule them all.","subjects":["users:alice"],"actions":["delete","<create|update>"],"effect":"allow","resources":["resources:articles:<.*>","resources:printer"]}}'
curl -s -XPOST -H'Content-Type: application/json' -H"Authorization: Bearer $TOKEN" \
  -d"$POLICY_BODY" "http://127.0.0.1:$APISERVER_HTTP/v1/policies" >/dev/null || true

# ---------------------------------------------------------------- 6. authzserver
log "6/8 iam-authz-server 19090/19443"
# 确保“直写库”探针不在 authz 启动时的初始快照里
mysql -h127.0.0.1 -P"$MYSQL_PORT" -uiam -piam123456 iam -e \
  "DELETE FROM policy_audit WHERE id=102; DELETE FROM policy WHERE id=102 OR name='recon2';" 2>/dev/null || true
"$BIN/iam-authz-server" --config="$RUN/config/iam-authz-server.yaml" >"$RUN/authzserver.stdout" 2>&1 &
echo $! > "$RUN/authzserver.pid"
for _ in $(seq 1 40); do
  curl -sf "http://127.0.0.1:$AUTHZ_HTTP/healthz" >/dev/null 2>&1 && break
  sleep 0.5
done
curl -sf "http://127.0.0.1:$AUTHZ_HTTP/healthz" >/dev/null
ok "authzserver healthz ok"
grep -E "Connected to grpc|Secrets found|Policies found" "$RUN/authzserver.log" | tail -3 || true

AUTHZ_TOKEN="$("$BIN/iamctl" jwt sign "$SID" "$SKEY" 2>/dev/null | tail -1)"
[ -n "$AUTHZ_TOKEN" ] || { echo "jwt sign failed"; exit 1; }

authz() { # $1=action $2=resource
  curl -s -XPOST -H'Content-Type: application/json' -H"Authorization: Bearer $AUTHZ_TOKEN" \
    -d"{\"subject\":\"users:alice\",\"action\":\"$1\",\"resource\":\"$2\",\"context\":{}}" \
    "http://127.0.0.1:$AUTHZ_HTTP/v1/authz"
}
echo -n "allow case: "; authz delete resources:articles:ladon-introduction; echo
echo -n "deny  case: "; authz delete resources:secret; echo

# ---------------------------------------------------------------- 7. 通知链路
log "7/8 通知链路 / 伪造通知 / 无周期性对账"
rm -f "$RUN/sub-policy.log"
( redis-cli -p "$REDIS_PORT" SUBSCRIBE iam.cluster.notifications >"$RUN/sub-policy.log" 2>&1 & )
sleep 1
PROBE_BODY='{"metadata":{"name":"probe2"},"policy":{"description":"notification capture","subjects":["users:alice"],"actions":["probe"],"effect":"allow","resources":["resources:probe"]}}'
PROBE_RSP="$(curl -s -XPOST -H'Content-Type: application/json' -H"Authorization: Bearer $TOKEN" \
  -d"$PROBE_BODY" "http://127.0.0.1:$APISERVER_HTTP/v1/policies")"
if ! echo "$PROBE_RSP" | grep -q '"name":"probe2"'; then
  curl -s -XPUT -H'Content-Type: application/json' -H"Authorization: Bearer $TOKEN" \
    -d"$PROBE_BODY" "http://127.0.0.1:$APISERVER_HTTP/v1/policies/probe2" >/dev/null
fi
sleep 2
pkill -f "redis-cli -p $REDIS_PORT SUBSCRIBE" 2>/dev/null || true
echo "--- 真实发布体 ---"
grep -A2 '^message$' "$RUN/sub-policy.log" | tail -1

# 为“无对账”准备：直接写库，不发通知；authz 启动时缓存里没有它
mysql -h127.0.0.1 -P"$MYSQL_PORT" -uiam -piam123456 iam -e \
  "DELETE FROM policy_audit WHERE id=102; DELETE FROM policy WHERE id=102;
   INSERT INTO policy (id,name,username,policyShadow,extendShadow) VALUES
   (102,'recon2','admin','{\"id\":\"recon2\",\"description\":\"direct db insert, no notification\",\"subjects\":[\"users:alice\"],\"effect\":\"allow\",\"resources\":[\"resources:recon2\"],\"actions\":[\"read2\"],\"conditions\":{}}','{}');" 2>/dev/null
echo "等待 12s（期间没有任何通知）..."
sleep 12
echo -n "直写库 12s 后: "; authz read2 resources:recon2; echo
redis-cli -p "$REDIS_PORT" PUBLISH iam.cluster.notifications '{"command":"PolicyChanged"}' >/dev/null
sleep 2
echo -n "伪造通知后: "; authz read2 resources:recon2; echo
grep -E "receive redis message|Reloading secrets|reload: cycle completed" "$RUN/authzserver.log" | tail -4

# ---------------------------------------------------------------- 8. 审计链路
log "8/8 审计链路 Redis -> iam-pump -> MongoDB"
if ! /usr/bin/arch -x86_64 /usr/bin/true >/dev/null 2>&1; then
  warn "Rosetta 不可用，跳过 iam-pump（iam-pump 的 mgo 驱动连不上 MongoDB 8.2，见 REPORT）"
  exit 0
fi
if [ ! -x "$MONGO_DIR/bin/mongod" ]; then
  curl -s --max-time 300 -o "$MONGO_TGZ" https://fastdl.mongodb.org/osx/mongodb-macos-x86_64-4.4.29.tgz
  tar -xzf "$MONGO_TGZ" -C "$CACHE"
fi
mkdir -p "$MONGO_DATA"
if ! lsof -nP -iTCP:"$MONGO_PORT" -sTCP:LISTEN >/dev/null 2>&1; then
  /usr/bin/arch -x86_64 "$MONGO_DIR/bin/mongod" --dbpath="$MONGO_DATA" --port="$MONGO_PORT" \
    --bind_ip=127.0.0.1 --logpath="$RUN/mongod.log" --pidfilepath="$RUN/mongod.pid" \
    >"$RUN/mongod.stdout" 2>&1 &
  sleep 5
fi
mongo_count() {
  mongosh --quiet --port "$MONGO_PORT" iam --eval 'db.iam_analytics.countDocuments({})' 2>/dev/null | tail -1
}

( cd "$RUN" && exec "$BIN/iam-pump" --config="$RUN/config/iam-pump.yaml" ) >"$RUN/pump.stdout" 2>&1 &
echo $! > "$RUN/pump.pid"
for _ in $(seq 1 30); do
  curl -sf "http://127.0.0.1:$PUMP_HEALTH/healthz" >/dev/null 2>&1 && break
  sleep 0.5
done

before="$(mongo_count || echo 0)"
authz delete resources:articles:x >/dev/null; authz delete resources:nope >/dev/null
sleep 8
after="$(mongo_count || echo 0)"
echo "sink 正常: mongo $before -> $after, redis LLEN=$(redis-cli -p "$REDIS_PORT" llen analytics-iam-system-analytics)"
grep -E "Purging [0-9]+ records" "$RUN/pump.log" | tail -1 || true

kill -TERM "$(cat "$RUN/mongod.pid")" 2>/dev/null || true
sleep 3
authz delete resources:articles:y >/dev/null; authz delete resources:nope2 >/dev/null
redis_before="$(redis-cli -p "$REDIS_PORT" llen analytics-iam-system-analytics)"
sleep 8
redis_after="$(redis-cli -p "$REDIS_PORT" llen analytics-iam-system-analytics)"
sleep 4  # mgo 报错比删除晚约 6s
echo "sink 故障: 写入前 redis LLEN=$redis_before, pump 一轮后 LLEN=$redis_after"
grep -E "Purging [0-9]+ records|Problem inserting" "$RUN/pump.log" | tail -2 || true

/usr/bin/arch -x86_64 "$MONGO_DIR/bin/mongod" --dbpath="$MONGO_DATA" --port="$MONGO_PORT" \
  --bind_ip=127.0.0.1 --logpath="$RUN/mongod-b.log" --pidfilepath="$RUN/mongod.pid" \
  >"$RUN/mongod-b.stdout" 2>&1 &
sleep 5
echo "重启 mongo 后 count=$(mongo_count || echo '?')（与故障前相同 => 这一批审计已丢）"

# 附：缓存读锁互斥
cp "$HERE/probes/lock_probe_test.go" "$SRC/internal/authzserver/load/cache/lock_probe_test.go"
( cd "$SRC" && go test ./internal/authzserver/load/cache -run TestGetSecretSerializesWithReaders -v ) 2>&1 | tail -6

ok "复现结束。证据见 $EVID"
