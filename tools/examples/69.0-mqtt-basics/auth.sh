#!/usr/bin/env bash
# 安全下限的最小加固：开密码认证 → 错密码被拒 → 对密码通过 → 删掉认证器回退。
# 默认 admin/public 是 EMQX 出厂账号，只在回环地址上用于实验。
set -u
H=127.0.0.1
P=1883
DASH=http://127.0.0.1:18083
AUTH=password_based:built_in_database

step() { printf '\n\n======== %s ========\n\n' "$*"; }
cmd()  { printf '$ %s\n' "$*"; eval "$@" 2>&1; }
cmdx() { printf '$ %s\n' "$*"; eval "$@" 2>&1; printf '[exit=%d]\n' $?; }

step "0：开启认证之前的匿名连接（谁都能发）"
cmdx "mosquitto_pub -h $H -p $P -i anon -t home/room1/cmd -m 'no auth' -q 1"

step "1：登录拿 token，建一个密码认证器"
TOKEN=$(curl -s --noproxy '*' -X POST $DASH/api/v5/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"public"}' \
  | python3 -c 'import sys,json;print(json.load(sys.stdin)["token"])')
echo "token 长度: ${#TOKEN}"
cmd "curl -s --noproxy '*' -X POST $DASH/api/v5/authentication -H \"Authorization: Bearer \$TOKEN\"  -H 'Content-Type: application/json' -d '{\"mechanism\":\"password_based\",\"backend\":\"built_in_database\",\"user_id_type\":\"username\",\"password_hash_algorithm\":{\"name\":\"sha256\",\"salt_position\":\"suffix\"},\"enable\":true}' -w ' http=%{http_code}\\n'"

step "2：建一台设备的账号"
cmd "curl -s --noproxy '*' -X POST \"$DASH/api/v5/authentication/password_based%3Abuilt_in_database/users\" -H \"Authorization: Bearer \$TOKEN\"  -H 'Content-Type: application/json' -d '{\"user_id\":\"device-001\",\"password\":\"S3cret!2026\"}' -w ' http=%{http_code}\\n'"

step "3：错密码 / 匿名 / 对密码，三种结果"
cmdx "mosquitto_pub -h $H -p $P -i f5a -u device-001 -P wrongpass -t home/room1/cmd -m x -q 1"
cmdx "mosquitto_pub -h $H -p $P -i f5b -t home/room1/cmd -m x -q 1"
cmdx "mosquitto_pub -h $H -p $P -i f5c -u device-001 -P 'S3cret!2026' -t home/room1/cmd -m x -q 1"

step "4：回退——删掉认证器，匿名连接恢复"
cmd "curl -s --noproxy '*' -X DELETE \"$DASH/api/v5/authentication/password_based%3Abuilt_in_database\" -H \"Authorization: Bearer \$TOKEN\"  -w ' http=%{http_code}\\n'"
cmdx "mosquitto_pub -h $H -p $P -i anon2 -t home/room1/cmd -m 'anonymous again' -q 1"
