#!/usr/bin/env bash
# 按易失性顺序采集只读证据；默认只打印计划，MODE=collect 才真正执行。
# 不删除、不修改被取证主机上的任何文件；所有输出写到 OUT 目录。
set -u

OUT="${1:-/tmp/sec-forensics-$(date -u +%Y%m%dT%H%M%SZ)}"
MODE="${MODE:-plan}"

PLAN=$(cat <<'EOF'
1 内存工具是否在位：bash -c 'command -v avml'; bash -c 'command -v winpmem'
2 网络连接：ss -antp；lsof -i
3 进程与定时任务：ps auxf；crontab -l；systemctl list-timers --all；bash -c 'command -v atq'
4 磁盘只读样本：dd if=/dev/vda of=$OUT/vda-head.img bs=1M count=1
5 日志：journalctl --disk-usage；journalctl --no-pager -n 5；journalctl --no-pager -u k3s --since '1 hour ago'
6 配置基线：git --version；ls -l /etc/ssh
EOF
)

if [ "$MODE" = "plan" ]; then
  printf 'MODE=plan：只打印采集计划，不执行命令。\nOUT=%s\n\n%s\n' "$OUT" "$PLAN"
  exit 0
fi
if [ "$MODE" != "collect" ]; then
  printf 'MODE 只能是 plan 或 collect，收到：%s\n' "$MODE" >&2
  exit 2
fi

mkdir -p "$OUT"
MANIFEST="$OUT/manifest.tsv"
printf 'name\tcommand\trc\n' > "$MANIFEST"

run() {
  name="$1"
  shift
  "$@" > "$OUT/$name.out" 2> "$OUT/$name.err"
  rc=$?
  printf '%s\t%s\t%d\n' "$name" "$*" "$rc" >> "$MANIFEST"
}

run avml_present   bash -c 'command -v avml'
run winpmem_present bash -c 'command -v winpmem'
run ss_antp        ss -antp
run lsof_i         lsof -i
run ps_auxf        ps auxf
run crontab_l      crontab -l
run timers         systemctl list-timers --all
run atq_present    bash -c 'command -v atq'
run dd_head        dd if=/dev/vda of="$OUT/vda-head.img" bs=1M count=1
run journal_usage  journalctl --disk-usage
run journal_tail   journalctl --no-pager -n 5
run k3s_1h         bash -c "journalctl --no-pager -u k3s --since '1 hour ago' | wc -l"
run git_version    git --version
run ssh_baseline   ls -l /etc/ssh

printf '采集完成：%s\n清单：%s\n' "$OUT" "$MANIFEST"
