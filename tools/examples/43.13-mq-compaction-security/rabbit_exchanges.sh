#!/usr/bin/env bash
set -euo pipefail
API='http://127.0.0.1:15673/api'
AUTH='luban:LubanPass123!'
C() { curl --noproxy '*' -sS -u "$AUTH" "$@"; }
J='Content-Type: application/json'

echo "=== RabbitMQ 3.13.7：四种 exchange 路由实测 ==="
C -X DELETE "$API/queues/%2F/q.direct.a" >/dev/null 2>&1 || true
for q in q.direct.a q.fanout.1 q.fanout.2 q.topic.star q.topic.hash q.headers; do
  C -X DELETE "$API/queues/%2F/$q" >/dev/null 2>&1 || true
  C -X PUT "$API/queues/%2F/$q" -H "$J" -d '{"durable":false,"auto_delete":false,"arguments":{}}' >/dev/null
done
C -X PUT "$API/exchanges/%2F/ex.direct" -H "$J" -d '{"type":"direct","durable":false,"auto_delete":false,"arguments":{}}' >/dev/null
C -X PUT "$API/exchanges/%2F/ex.fanout" -H "$J" -d '{"type":"fanout","durable":false,"auto_delete":false,"arguments":{}}' >/dev/null
C -X PUT "$API/exchanges/%2F/ex.topic" -H "$J" -d '{"type":"topic","durable":false,"auto_delete":false,"arguments":{}}' >/dev/null
C -X PUT "$API/exchanges/%2F/ex.headers" -H "$J" -d '{"type":"headers","durable":false,"auto_delete":false,"arguments":{}}' >/dev/null

# bindings
C -X POST "$API/bindings/%2F/e/ex.direct/q/q.direct.a" -H "$J" -d '{"routing_key":"a","arguments":{}}' >/dev/null
C -X POST "$API/bindings/%2F/e/ex.fanout/q/q.fanout.1" -H "$J" -d '{"routing_key":"","arguments":{}}' >/dev/null
C -X POST "$API/bindings/%2F/e/ex.fanout/q/q.fanout.2" -H "$J" -d '{"routing_key":"","arguments":{}}' >/dev/null
C -X POST "$API/bindings/%2F/e/ex.topic/q/q.topic.star" -H "$J" -d '{"routing_key":"order.*","arguments":{}}' >/dev/null
C -X POST "$API/bindings/%2F/e/ex.topic/q/q.topic.hash" -H "$J" -d '{"routing_key":"order.#","arguments":{}}' >/dev/null
C -X POST "$API/bindings/%2F/e/ex.headers/q/q.headers" -H "$J" -d '{"routing_key":"","arguments":{"x-match":"all","format":"pdf","type":"report"}}' >/dev/null

pub() { # exchange routing_key payload properties_json
  C -X POST "$API/exchanges/%2F/$1/publish" -H "$J" -d "$(python3 -c 'import json,sys;print(json.dumps({"properties":json.loads(sys.argv[4]),"routing_key":sys.argv[2],"payload":sys.argv[3],"payload_encoding":"string"}))' "$1" "$2" "$3" "$4")"
}

echo "--- direct：routing_key=a 命中，routing_key=b 不命中 ---"
echo -n "publish a: "; pub ex.direct a 'direct-a' '{}'; echo
echo -n "publish b: "; pub ex.direct b 'direct-b' '{}'; echo
echo -n "q.direct.a: "; C -X POST "$API/queues/%2F/q.direct.a/get" -H "$J" -d '{"count":10,"ackmode":"ack_requeue_false","encoding":"auto"}' | python3 -c 'import sys,json; print([m["payload"] for m in json.load(sys.stdin)])'

echo "--- fanout：同一消息复制到所有绑定队列 ---"
echo -n "publish: "; pub ex.fanout ignored 'fanout-msg' '{}'; echo
for q in q.fanout.1 q.fanout.2; do
  echo -n "$q: "; C -X POST "$API/queues/%2F/$q/get" -H "$J" -d '{"count":10,"ackmode":"ack_requeue_false","encoding":"auto"}' | python3 -c 'import sys,json; print([m["payload"] for m in json.load(sys.stdin)])'
done

echo "--- topic：order.* 只匹配一个词，order.# 匹配多层 ---"
echo -n "publish order.created: "; pub ex.topic order.created 'topic-created' '{}'; echo
echo -n "publish order.created.v1: "; pub ex.topic order.created.v1 'topic-v1' '{}'; echo
for q in q.topic.star q.topic.hash; do
  echo -n "$q: "; C -X POST "$API/queues/%2F/$q/get" -H "$J" -d '{"count":10,"ackmode":"ack_requeue_false","encoding":"auto"}' | python3 -c 'import sys,json; print([m["payload"] for m in json.load(sys.stdin)])'
done

echo "--- headers：x-match=all，要求 format=pdf 且 type=report ---"
echo -n "headers match: "; pub ex.headers '' 'headers-match' '{"headers":{"format":"pdf","type":"report"}}'; echo
echo -n "headers missing one: "; pub ex.headers '' 'headers-miss' '{"headers":{"format":"pdf"}}'; echo
echo -n "q.headers: "; C -X POST "$API/queues/%2F/q.headers/get" -H "$J" -d '{"count":10,"ackmode":"ack_requeue_false","encoding":"auto"}' | python3 -c 'import sys,json; print([m["payload"] for m in json.load(sys.stdin)])'
