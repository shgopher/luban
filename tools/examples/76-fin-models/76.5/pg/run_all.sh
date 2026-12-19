#!/usr/bin/env bash
# run_all.sh：在远程实验机上一口气重跑整套验证（同步阻塞 → 切换 → 审计）
set -uo pipefail
cd "$(dirname "$0")"
bash teardown.sh > /root/luban765/out_teardown-pre.txt 2>&1
bash setup.sh       > /root/luban765/out_setup.txt 2>&1
bash demo_a_sync.sh > /root/luban765/out_a.txt 2>&1
bash demo_b_failover.sh > /root/luban765/out_b.txt 2>&1
bash demo_c_audit.sh > /root/luban765/out_c.txt 2>&1
echo "ALL_DONE $(date '+%F %T')" > /root/luban765/out_done.txt