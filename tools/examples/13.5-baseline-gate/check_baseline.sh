#!/usr/bin/env bash
# 13.5 生产检查器：在真实 Linux 主机上取值，按 13.5 原理版的同一套判据打分。
# 用法：STATE=before ROLE=gateway SSHD_CONFIG=... HOST_KEY=... AUDIT_RULES=... CONTAINER=... ./check_baseline.sh
set -u

STATE=${STATE:-before}
ROLE=${ROLE:-gateway}
SSHD_CONFIG=${SSHD_CONFIG:-/etc/ssh/sshd_config}
HOST_KEY=${HOST_KEY:-/etc/ssh/ssh_host_ed25519_key}
AUDIT_RULES=${AUDIT_RULES:-/etc/audit/rules.d/audit.rules}
CONTAINER=${CONTAINER:-}

pass=0
scored=0
blocked=0

emit() {
  printf "%-4s %-26s %-10s -> %-10s%s\n" "$1" "$2" "$3" "$4" "$5"
}

record() {
  local name=$1 observed=$2 expected=$3 blocker=$4 ok=$5 note=""
  if [ "$name" = "net.ipv4.ip_forward" ] && [ "$ok" != "1" ] && [ "$ROLE" = "gateway" ]; then
    emit "EXEMPT" "$name" "$observed" "$expected" " (gateway 例外，出分母)"
    return
  fi
  scored=$((scored + 1))
  if [ "$ok" = "1" ]; then
    pass=$((pass + 1))
    emit "PASS" "$name" "$observed" "$expected" ""
  else
    if [ "$blocker" = "1" ] || { [ "$name" = "net.ipv4.ip_forward" ] && [ "$ROLE" = "host" ]; }; then
      blocked=$((blocked + 1))
      note=" [阻断项]"
    fi
    emit "FAIL" "$name" "$observed" "$expected" "$note"
  fi
}

sshd_err=$(mktemp)
if ! sshd_out=$(sshd -T -f "$SSHD_CONFIG" -h "$HOST_KEY" 2>"$sshd_err"); then
  echo "ERROR: sshd -T 失败，未产生判定"
  sed -n '1,4p' "$sshd_err"
  exit 1
fi
val() { printf '%s\n' "$sshd_out" | awk -v k="$1" '$1==k {print $2; exit}'; }

password_auth=$(val passwordauthentication)
permit_root=$(val permitrootlogin)
client_alive=$(val clientaliveinterval)
ip_forward=$(sysctl -n net.ipv4.ip_forward 2>/dev/null || echo unknown)
accept_redirects=$(sysctl -n net.ipv4.conf.all.accept_redirects 2>/dev/null || echo unknown)
aslr=$(sysctl -n kernel.randomize_va_space 2>/dev/null || echo unknown)

audit_count=0
if [ -r "$AUDIT_RULES" ]; then
  grep -Eq -- '-S execve' "$AUDIT_RULES" && audit_count=$((audit_count + 1))
  grep -Eq -- '/etc/(passwd|shadow)' "$AUDIT_RULES" && audit_count=$((audit_count + 1))
  grep -Eq -- '(sudo|privilege)' "$AUDIT_RULES" && audit_count=$((audit_count + 1))
  grep -Eq -- '(sshd_config|ssh)' "$AUDIT_RULES" && audit_count=$((audit_count + 1))
fi
audit_rules="$audit_count/4"

empty_accounts=$(awk -F: 'length($2)==0 {print $1}' /etc/shadow 2>/dev/null | wc -l | tr -d ' ')
uid0=$(awk -F: '$3==0 {print $1}' /etc/passwd 2>/dev/null | paste -sd, -)

if [ -n "$CONTAINER" ]; then
  c_user=$(docker inspect -f '{{.Config.User}}' "$CONTAINER" 2>/dev/null || echo inspect-error)
  c_user=${c_user%%:*}
  [ -z "$c_user" ] && c_user=0
  c_ro=$(docker inspect -f '{{.HostConfig.ReadonlyRootfs}}' "$CONTAINER" 2>/dev/null || echo inspect-error)
else
  c_user=unknown
  c_ro=unknown
fi

client_ok=0
if [ "$client_alive" -gt 0 ] 2>/dev/null && [ "$client_alive" -le 300 ] 2>/dev/null; then client_ok=1; fi
ip_ok=0; [ "$ip_forward" = "0" ] && ip_ok=1
redir_ok=0; [ "$accept_redirects" = "0" ] && redir_ok=1
aslr_ok=0; [ "$aslr" = "2" ] && aslr_ok=1
audit_ok=0; [ "$audit_rules" = "4/4" ] && audit_ok=1
empty_ok=0; [ "$empty_accounts" = "0" ] && empty_ok=1
uid_ok=0; [ "$uid0" = "root" ] && uid_ok=1
user_ok=0; case "$c_user" in 0|root|unknown|inspect-error) ;; *) user_ok=1 ;; esac
ro_ok=0; [ "$c_ro" = "true" ] && ro_ok=1

printf "输入：state=%s role=%s\n" "$STATE" "$ROLE"
echo "== 逐项判定 =="
record passwordauthentication "$password_auth" no 1 $([ "$password_auth" = "no" ] && echo 1 || echo 0)
record permitrootlogin "$permit_root" no 1 $([ "$permit_root" = "no" ] && echo 1 || echo 0)
record clientaliveinterval "$client_alive" '<=300 且 >0' 0 "$client_ok"
record net.ipv4.ip_forward "$ip_forward" 0 0 "$ip_ok"
record accept_redirects "$accept_redirects" 0 0 "$redir_ok"
record randomize_va_space "$aslr" 2 0 "$aslr_ok"
record audit_rules "$audit_rules" 4/4 1 "$audit_ok"
record empty_password_accounts "$empty_accounts" 0 1 "$empty_ok"
record uid0_only_root "$uid0" root 1 "$uid_ok"
record container_user "$c_user" '非 root' 1 "$user_ok"
record container_rootfs_ro "$c_ro" true 0 "$ro_ok"

tenths=0
[ "$scored" -gt 0 ] && tenths=$((pass * 1000 / scored))
echo "== 统计 =="
printf "计分 %d/%d = %d.%d%%；阻断项失败 %d；门禁 " "$pass" "$scored" "$((tenths / 10))" "$((tenths % 10))" "$blocked"
if [ "$tenths" -ge 900 ] && [ "$blocked" -eq 0 ]; then
  echo "PASS"
  exit 0
fi
echo "FAIL"
exit 2
