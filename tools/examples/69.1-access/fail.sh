#!/usr/bin/env bash
# 失败路径（匿名、错密码、ACL 拒写/拒订、clientId 互踢）与回滚，回显写到 raw/04、raw/05。
set -uo pipefail
cd "$(dirname "$0")"
M=luban691-mqtt

run() { echo "\$ $*"; "$@" 2>&1; echo "rc=$?"; }

wait_broker() { # 用给定凭据或匿名探活，直到 broker 接受连接
  for _ in $(seq 1 30); do
    if docker exec "$M" sh -c "$1" >/dev/null 2>&1; then return 0; fi
    sleep 0.5
  done
  return 1
}

# ---------- raw/04-auth-failures.txt ----------
{
  echo '### 0. 切到认证配置：allow_anonymous false + password_file + acl_file'
  docker exec "$M" sh -c '
cat > /tmp/mosquitto.conf.auth <<EOF
listener 1883 0.0.0.0
allow_anonymous false
password_file /tmp/mosquitto/passwd
acl_file /tmp/mosquitto/acl
persistence true
persistence_location /tmp/mosquitto/
log_dest stdout
log_type all
EOF
cp /tmp/mosquitto.conf.auth /tmp/mosquitto.conf
mosquitto_passwd -b -c /tmp/mosquitto/passwd dev1001 s3cret 2>/dev/null
mosquitto_passwd -b /tmp/mosquitto/passwd dev2002 s3cret2 2>/dev/null
printf "user dev1001\ntopic readwrite dev/1001/#\nuser dev2002\ntopic readwrite dev/2002/#\n" > /tmp/mosquitto/acl
chown -R mosquitto:mosquitto /tmp/mosquitto
chmod 644 /tmp/mosquitto/passwd /tmp/mosquitto/acl
'
  docker exec "$M" pkill -x mosquitto || true
  sleep 1
  docker exec -d "$M" sh -c 'mosquitto -c /tmp/mosquitto.conf >> /tmp/broker.log 2>&1'
  wait_broker "mosquitto_pub -h 127.0.0.1 -u dev1001 -P s3cret -t dev/1001/probe -m ok" || echo "broker 未就绪"
  echo
  echo '### 1. 失败路径一：匿名连接被拒（CONNACK 5）'
  run docker exec "$M" mosquitto_pub -d -h 127.0.0.1 -t dev/1001/cmd -m x
  echo
  echo '### 2. 失败路径二：密码错误同样被拒（CONNACK 5）'
  run docker exec "$M" mosquitto_pub -d -h 127.0.0.1 -u dev1001 -P wrong -t dev/1001/cmd -m x
  echo
  echo '### 3. 正确凭据可以发布'
  run docker exec "$M" mosquitto_pub -d -h 127.0.0.1 -u dev1001 -P s3cret -t dev/1001/cmd -m ok
  echo
  echo '### 4. 失败路径三：ACL 允许 dev/1001/#，但向 dev/2002/cmd 发布，客户端仍拿到 PUBACK（rc=0）'
  echo '$ mosquitto_pub -h 127.0.0.1 -u dev1001 -P s3cret -t dev/2002/cmd -m denied -q 1'
  docker exec "$M" mosquitto_pub -h 127.0.0.1 -u dev1001 -P s3cret -t dev/2002/cmd -m denied -q 1 2>&1; echo "rc=$?"
  echo '$ grep "Denied PUBLISH" /tmp/broker.log | tail -1'
  docker exec "$M" sh -c 'grep "Denied PUBLISH" /tmp/broker.log | tail -1'
  echo
  echo '### 5. 日志对照：同一凭据发到允许的主题，日志里是 Received PUBLISH'
  echo '$ mosquitto_pub -h 127.0.0.1 -u dev1001 -P s3cret -t dev/1001/cmd -m allowed -q 1'
  docker exec "$M" mosquitto_pub -h 127.0.0.1 -u dev1001 -P s3cret -t dev/1001/cmd -m allowed -q 1 2>&1; echo "rc=$?"
  echo '$ grep "Received PUBLISH.*dev/1001/cmd" /tmp/broker.log | tail -1'
  docker exec "$M" sh -c 'grep "Received PUBLISH.*dev/1001/cmd" /tmp/broker.log | tail -1'
  echo
  echo '### 6. 失败路径四：ACL 没给 dev1001 读 dev/2002/cmd 的权限——订阅看起来成功，却一条也收不到'
  echo '# dev1001 凭据订 dev/2002/cmd，随后 dev2002 往该主题发一条'
  docker exec -d "$M" sh -c 'mosquitto_sub -h 127.0.0.1 -u dev1001 -P s3cret -t "dev/2002/cmd" -v -C 1 -W 5 > /tmp/denysub.out 2>&1; echo "rc=$?" >> /tmp/denysub.out'
  sleep 1
  echo '$ mosquitto_pub -h 127.0.0.1 -u dev2002 -P s3cret2 -t dev/2002/cmd -m allowed-for-2002 -q 1'
  docker exec "$M" mosquitto_pub -h 127.0.0.1 -u dev2002 -P s3cret2 -t dev/2002/cmd -m allowed-for-2002 -q 1 2>&1; echo "rc=$?"
  sleep 5
  echo '$ cat /tmp/denysub.out'; docker exec "$M" cat /tmp/denysub.out 2>&1
  echo '# 对照：换 dev2002 凭据订阅同一主题，就能收到'
  docker exec -d "$M" sh -c 'mosquitto_sub -h 127.0.0.1 -u dev2002 -P s3cret2 -t "dev/2002/cmd" -v -C 1 -W 4 > /tmp/allow.out 2>&1'
  sleep 1
  docker exec "$M" mosquitto_pub -h 127.0.0.1 -u dev2002 -P s3cret2 -t dev/2002/cmd -m control-ok -q 1 2>&1
  sleep 2
  echo '$ cat /tmp/allow.out'; docker exec "$M" cat /tmp/allow.out 2>&1
  echo
  echo '### 7. 失败路径五：两台设备用同一个 clientId，后连的触发踢下线'
  docker exec -d "$M" sh -c 'mosquitto_sub -h 127.0.0.1 -u dev1001 -P s3cret -i dev1001 -t dev/1001/cmd -v -W 8 > /tmp/dup1.out 2>&1'
  sleep 1
  run docker exec "$M" sh -c 'mosquitto_sub -h 127.0.0.1 -u dev1001 -P s3cret -i dev1001 -t dev/1001/cmd -v -W 2'
  sleep 1
  echo '$ grep "already connected" /tmp/broker.log | tail -1'
  docker exec "$M" sh -c 'grep "already connected" /tmp/broker.log | tail -1'
} > raw/04-auth-failures.txt 2>&1

# ---------- raw/05-rollback.txt ----------
{
  echo '### 0. 回滚：把上一版配置拷回来并重启 broker'
  echo '$ cp /tmp/mosquitto.conf.bak /tmp/mosquitto.conf'
  docker exec "$M" sh -c 'cp /tmp/mosquitto.conf.bak /tmp/mosquitto.conf'
  docker exec "$M" pkill -x mosquitto || true
  sleep 1
  docker exec -d "$M" sh -c 'mosquitto -c /tmp/mosquitto.conf >> /tmp/broker.log 2>&1'
  wait_broker "mosquitto_pub -h 127.0.0.1 -t dev/1001/cmd -m probe" || echo "broker 未就绪"
  echo
  echo '### 1. 回滚后匿名发布恢复'
  run docker exec "$M" mosquitto_pub -h 127.0.0.1 -t dev/1001/cmd -m after-rollback -q 1
  echo
  echo '### 2. broker 日志里的重启与配置行'
  docker exec "$M" sh -c 'grep -E "Config loaded|mosquitto version .* (starting|running)" /tmp/broker.log | tail -3'
} > raw/05-rollback.txt 2>&1

echo "fail done: raw/04-auth-failures.txt raw/05-rollback.txt"