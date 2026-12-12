#!/usr/bin/env bash
# 兼容入口：生产版的查询全部走 HTTP，避免共享服务器 SSH 偶发卡住。
# 实际回显由 run-ch-http.sh 采集，见 raw/04-ch-all.txt 与各拆分文件。
set -eu
bash "$(dirname "$0")/run-ch-http.sh"
