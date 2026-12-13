#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

jq -r '.status' history.ndjson | sort -u > seen.txt
jq -r '.enum[]' schema.json | sort -u > allowed.txt
comm -23 seen.txt allowed.txt > gone.txt

if [ -s gone.txt ]; then
  echo "发现已删除但仍可能出现在历史事件里的枚举值："
  cat gone.txt
  echo "结论：不能直接删；先让这些事件消费完，或保留 default 分支并告警。"
  exit 1
fi

echo "历史事件枚举值全部仍被当前 schema 接受"
