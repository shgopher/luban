#!/bin/bash
# 73.8 生产版实验矩阵。输出留存到 raw.txt。
cd "$(dirname "$0")"
BIN="${BIN:-$PWD/gql738}"

start() {  # start <flags...>：起服务
  pkill -f gql738 2>/dev/null; sleep 0.4
  $BIN "$@" > serve.log 2>&1 &
  SRV=$!
  sleep 0.8
}
stop() { kill $SRV 2>/dev/null; wait $SRV 2>/dev/null; }
post() { curl -s "$@" --noproxy "*" -X POST -H "content-type: application/json" http://127.0.0.1:18090/graphql; }

Q_ORDER_PAGE='{ "query": "query OrderPage { orders(first: 20) { id totalCents status user { id name } } }" }'
Q_ONE_USER='{ "query": "{ user(id: \"u-007\") { id name } }" }'
Q_MISSING='{ "query": "{ user(id: \"missing\") { id name } }" }'
Q_DEEP='{ "query": "{ orders(first: 5) { user { friends { friends { friends { friends { friends { id } } } } } } } }" }'
Q_WIDE='{ "query": "{ orders(first: 100) { id user { friends { id } } } }" }'
Q_INTROSPECTION='{ "query": "{ __schema { queryType { name } } }" }'
Q_UNKNOWN_FIELD='{ "query": "{ orders(first: 2) { id bogus } }" }'

echo "== 实验 A：裸 resolver（-preload=false，每次下游 3ms）"
start -preload=false -latency 3
# 预热一次不计
curl -s -o /dev/null --noproxy "*" -X POST -H "content-type: application/json" -d "$Q_ORDER_PAGE" http://127.0.0.1:18090/graphql
curl -s -o /dev/null --noproxy "*" "http://127.0.0.1:18090/downstats?reset=1"
T_A=$(curl -s -o /dev/null -w "%{time_total}" --noproxy "*" -X POST -H "content-type: application/json" -d "$Q_ORDER_PAGE" http://127.0.0.1:18090/graphql)
S_A=$(curl -s --noproxy "*" "http://127.0.0.1:18090/downstats")
echo "一次 OrderPage 请求（20 条订单 + 20 个下单人）：耗时 ${T_A}s  下游计数=$S_A"
post -d "$Q_ONE_USER" | head -c 200; echo
stop

echo
echo "== 实验 B：批量合并（-preload=true，等价 DataLoader）"
start -preload=true -latency 3
curl -s -o /dev/null --noproxy "*" -X POST -H "content-type: application/json" -d "$Q_ORDER_PAGE" http://127.0.0.1:18090/graphql
curl -s -o /dev/null --noproxy "*" "http://127.0.0.1:18090/downstats?reset=1"
T_B=$(curl -s -o /dev/null -w "%{time_total}" --noproxy "*" -X POST -H "content-type: application/json" -d "$Q_ORDER_PAGE" http://127.0.0.1:18090/graphql)
S_B=$(curl -s --noproxy "*" "http://127.0.0.1:18090/downstats")
echo "同样的 OrderPage 请求：耗时 ${T_B}s  下游计数=$S_B"
stop

echo
echo "== 实验 C：护栏"
start -preload=true -latency 1
echo "--- C1 错误装在 200 里（id=missing）：注意 HTTP 状态行"
post -d "$Q_MISSING" -w "\nHTTP=%{http_code}\n"
echo "--- C2 深度超限（8 层 > 5）"
post -d "$Q_DEEP" -w "\nHTTP=%{http_code}\n"
echo "--- C3 成本超限（first:100 + friends 嵌套）"
post -d "$Q_WIDE" -w "\nHTTP=%{http_code}\n"
echo "--- C4 introspection 被拒"
post -d "$Q_INTROSPECTION" -w "\nHTTP=%{http_code}\n"
echo "--- C5 未知字段：护栏在执行前拦成 400"
post -d "$Q_UNKNOWN_FIELD" -w "\nHTTP=%{http_code}\n"
stop

echo
echo "== 实验 D：persisted query 白名单"
start -preload=true -persisted -latency 1
echo "--- D1 未登记的查询被拒（附 sha256，便于登记）"
post -d "$Q_ORDER_PAGE" -w "\nHTTP=%{http_code}\n"
stop

echo
echo "== 实验 E：可退（-fallback，网关把 /graphql 切回 REST）"
start -preload=true -fallback
curl -s -i --noproxy "*" -X POST -H "content-type: application/json" -d "$Q_ORDER_PAGE" http://127.0.0.1:18090/graphql | sed -n '1p;/^{/p'
stop

echo
echo "== 实验 F：REST 对照 —— 同一个订单页，REST 要 1+20 次请求"
start -preload=false -latency 3
curl -s -o /dev/null --noproxy "*" "http://127.0.0.1:18090/downstats?reset=1"
ORDERS=$(curl -s --noproxy "*" http://127.0.0.1:18090/rest/orders)
IDS=$(echo "$ORDERS" | python3 -c 'import sys,json;print(" ".join(o["userId"] for o in json.load(sys.stdin)["orders"][:20]))')
T0=$(python3 -c "import time;print(time.time())")
N=0
for id in $IDS; do curl -s -o /dev/null --noproxy "*" "http://127.0.0.1:18090/rest/users/$id"; N=$((N+1)); done
T1=$(python3 -c "import time;print(time.time())")
echo "REST 请求次数=$((1+N))（1 次 /rest/orders + $N 次 /rest/users/...）  耗时=$(python3 -c "print(f'{$T1-$T0:.3f}s')")"
echo "下游计数=$(curl -s --noproxy '*' 'http://127.0.0.1:18090/downstats')"
echo "对照：同样 20 条订单 + 20 个下单人，GraphQL 一次请求（实验 A）=${T_A}s / 实验 B=${T_B}s"
stop

echo
echo "== 实验 G：墙钟时间为什么不差 —— gqlgen 并发解析列表字段（-latency 30）"
Q_G='{ "query": "{ orders(first: 20) { id user { name } } }" }'
start -preload=false -latency 30
curl -s -o /dev/null --noproxy "*" -X POST -H "content-type: application/json" -d "$Q_G" http://127.0.0.1:18090/graphql
curl -s -o /dev/null --noproxy "*" "http://127.0.0.1:18090/downstats?reset=1"
T_G1=$(curl -s -o /dev/null -w "%{time_total}" --noproxy "*" -X POST -H "content-type: application/json" -d "$Q_G" http://127.0.0.1:18090/graphql)
S_G1=$(curl -s --noproxy "*" "http://127.0.0.1:18090/downstats")
stop
start -preload=true -latency 30
curl -s -o /dev/null --noproxy "*" -X POST -H "content-type: application/json" -d "$Q_G" http://127.0.0.1:18090/graphql
curl -s -o /dev/null --noproxy "*" "http://127.0.0.1:18090/downstats?reset=1"
T_G2=$(curl -s -o /dev/null -w "%{time_total}" --noproxy "*" -X POST -H "content-type: application/json" -d "$Q_G" http://127.0.0.1:18090/graphql)
S_G2=$(curl -s --noproxy "*" "http://127.0.0.1:18090/downstats")
echo "Q=$Q_G"
echo "裸 resolver（20 次下游 × 30ms）：time=${T_G1}s   下游计数=$S_G1   ← 20 个 resolver 并发跑，墙钟 ≈ 1 次调用"
echo "批量合并（1 次下游 × 30ms）：  time=${T_G2}s   下游计数=$S_G2"
stop

echo
echo "== 实验 H：gqlgen 默认行为对照（/graphql/raw 直通，无护栏）"
start -preload=true -latency 1
rawpost() { curl -s "$@" --noproxy "*" -X POST -H "content-type: application/json" http://127.0.0.1:18090/graphql/raw; }
echo "未知字段："
rawpost -d "$Q_UNKNOWN_FIELD" -w "\nHTTP=%{http_code}\n"
echo "__schema："
rawpost -d "$Q_INTROSPECTION" -w "\nHTTP=%{http_code}\n"
echo "执行期业务错误（user not found）："
rawpost -d "$Q_MISSING" -w "\nHTTP=%{http_code}\n"
stop

pkill -f gql738 2>/dev/null
echo done
