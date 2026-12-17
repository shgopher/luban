#!/usr/bin/env bash
# 用法：./probe.sh [次数] [cookie 文件]；每行打印：server=输出 session=状态 http=状态码
set -euo pipefail
n=${1:-6}
jar=${2:-}
for _ in $(seq 1 "$n"); do
  if [ -n "$jar" ]; then
    r=$(curl -s -b "$jar" -c "$jar" -w $'\n%{http_code}' http://127.0.0.1:18086/)
  else
    r=$(curl -s -w $'\n%{http_code}' http://127.0.0.1:18086/)
  fi
  body=${r%$'\n'*}
  code=${r##*$'\n'}
  echo "$(echo "$body" | tr -d '\n') http=$code"
done
