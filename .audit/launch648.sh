#!/usr/bin/env bash
chmod +x /root/luban648/64.8-agent-harness/raw/rp.sh
setsid nohup /root/luban648/64.8-agent-harness/raw/rp.sh >/dev/null 2>&1 < /dev/null &
exit 0