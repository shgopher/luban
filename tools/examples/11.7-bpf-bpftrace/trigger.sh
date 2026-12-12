#!/bin/bash
# 被 bpftrace -c 拉起来执行，制造三次可控的 execve 事件。
/bin/ls /tmp >/dev/null
/bin/echo trigger-marker
/usr/bin/id >/dev/null
