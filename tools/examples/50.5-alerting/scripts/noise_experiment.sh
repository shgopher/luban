#!/usr/bin/env bash
# 50.5 告警：降噪对照实验。四个 Alertmanager 配置 + 静默 + 路由写错，
# 用同一个 webhook 接收端统计「一共发了几次通知、每次打包几条告警」。
#
# 每次实验都重启 Alertmanager（不留历史告警），并在开始前 reset 计数器，
# 这样每个场景的数字互不污染。
set -euo pipefail
cd "$(dirname "$0")/.."

stat_of() { # $1 = 端口
  curl -s "http://127.0.0.1:$1/api/v2/alerts" | python3 -c "
import json,sys,collections
c=collections.Counter()
for a in json.load(sys.stdin):
    c['silenced' if a['status']['silencedBy'] else ('inhibited' if a['status']['inhibitedBy'] else 'active')]+=1
print(json.dumps(dict(c), ensure_ascii=False))
"
}

hook_stat() { # $1 = run 标签；只统计这次实验发出/没有发出的通知
  curl -s http://127.0.0.1:9300/stats | python3 -c "
import json,sys
d=json.load(sys.stdin)
run='$1'
calls=[c for c in (d['calls'] or []) if c['run']==run]
names=sorted({n for c in calls for n in c['alertnames']})
print(json.dumps({'notifications': len(calls), 'alerts': sum(c['alerts'] for c in calls),
                  'void': d['void_calls'], 'alertnames': names}, ensure_ascii=False))
"
}

run_case() { # $1=名字 $2=端口 $3=配置文件
  local name=$1 port=$2 cfg=$3
  bash scripts/am_demo.sh "$port" "$cfg" "am-$name" >/dev/null
  curl -s localhost:9300/reset >/dev/null
  python3 scripts/post_alerts.py --am "http://127.0.0.1:$port" --run "$name" >/dev/null
  sleep 25
  echo "== $name"
  echo "hook: $(hook_stat "$name")"
  echo "state: $(stat_of "$port")"
}

# 先清掉上一轮遗留的实验容器，避免它们在后台继续往 webhook 发通知。
docker ps -q --filter "name=am-" | xargs -r docker rm -f >/dev/null 2>&1 || true

echo "### 降噪对照实验（17 条告警：1 根因 + 12 下游 + 3 副本 + 1 异机房）"
run_case ungrouped 9094 alertmanager-ungrouped.yml
run_case grouped 9095 alertmanager-noinhibit.yml
run_case inhibited 9096 alertmanager.yml
run_case overinhibit 9097 alertmanager-bad-inhibit.yml

# 静默：先建静默再灌告警，否则告警已经发出去，静默只能阻止下一次重复通知。
bash scripts/am_demo.sh 9098 alertmanager-noinhibit.yml am-silence >/dev/null
sleep 11
docker exec am-silence amtool --alertmanager.url=http://localhost:9093 silence add \
  --duration=3m --comment="发布窗口" 'cluster="prod-a"' 'severity=~"P2|P3"' >/dev/null
curl -s localhost:9300/reset >/dev/null
python3 scripts/post_alerts.py --am http://127.0.0.1:9098 --run silence >/dev/null
sleep 25
echo "== silenced"
echo "hook: $(hook_stat silence)"
echo "state: $(stat_of 9098)"

# 路由写错：severity 写成小写，P0/P1 全掉进默认黑洞接收端。
bash scripts/am_demo.sh 9099 alertmanager-misroute.yml am-misroute >/dev/null
curl -s localhost:9300/reset >/dev/null
python3 scripts/post_alerts.py --am http://127.0.0.1:9099 --run misroute >/dev/null
sleep 45
echo "== misroute"
echo "hook: $(hook_stat misroute)"
