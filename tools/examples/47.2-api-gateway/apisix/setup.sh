#!/usr/bin/env bash
# 用 Admin API 建消费者与四条路由，覆盖 401 / 200 / 429 / 504 / 503。
set -euo pipefail
ADMIN=${ADMIN:-http://127.0.0.1:9180}
KEY=${KEY:-edd1c9f034335f136f87ad84b625c8f1}
H=(-H "X-API-KEY: $KEY" -H "Content-Type: application/json")

# 重跑前先删掉旧对象：删除会一并清掉 limit-count 的本地计数，
# 否则窗口内的旧计数会让第二次验证直接 429。
for r in order-api order-slow order-breaker order-shared; do
  curl -sS -o /dev/null -X DELETE "$ADMIN/apisix/admin/routes/$r" "${H[@]}" || true
done
for c in alice bob; do curl -sS -o /dev/null -X DELETE "$ADMIN/apisix/admin/consumers/$c" "${H[@]}" || true; done

# 消费者：jwt-auth 用 HS256，token 里的 key 必须等于这里的 key。
for c in alice bob; do
  curl -sS -o /dev/null -w "consumer-$c  %{http_code}\n" -X PUT "$ADMIN/apisix/admin/consumers" "${H[@]}" -d "{
    \"username\": \"$c\",
    \"plugins\": {
      \"jwt-auth\": {\"key\": \"$c-key\", \"secret\": \"$c-secret\", \"algorithm\": \"HS256\"}
    }
  }"
done

# 路由一：认证 → 配额（按 consumer 计，60 秒 3 次）→ 改写 → 上游，读超时 1s。
curl -sS -o /dev/null -w 'route-1  %{http_code}\n' -X PUT "$ADMIN/apisix/admin/routes/order-api" "${H[@]}" -d '{
  "name": "order-api",
  "uri": "/api/order/*",
  "plugins": {
    "jwt-auth": {},
    "limit-count": {
      "count": 3,
      "time_window": 60,
      "key_type": "var",
      "key": "consumer_name",
      "rejected_code": 429,
      "rejected_msg": "quota exceeded for consumer"
    },
    "proxy-rewrite": {
      "regex_uri": ["^/api/(.*)", "/$1"],
      "headers": {"set": {"X-Consumer-Username": "$consumer_name"}}
    }
  },
  "upstream": {
    "type": "roundrobin",
    "nodes": {"upstream:8080": 1},
    "timeout": {"connect": 5, "send": 2, "read": 1}
  }
}'

# 路由四：同样的配额，但计数放 Redis，供两个网关实例共享。
curl -sS -o /dev/null -w 'route-4  %{http_code}\n' -X PUT "$ADMIN/apisix/admin/routes/order-shared" "${H[@]}" -d '{
  "name": "order-shared",
  "uri": "/api/shared/*",
  "plugins": {
    "jwt-auth": {},
    "limit-count": {
      "count": 3,
      "time_window": 60,
      "key_type": "var",
      "key": "consumer_name",
      "policy": "redis",
      "redis_host": "redis",
      "redis_port": 6379,
      "redis_timeout": 5000,
      "rejected_code": 429,
      "rejected_msg": "shared quota exceeded"
    },
    "proxy-rewrite": {
      "regex_uri": ["^/api/(.*)", "/$1"],
      "headers": {"set": {"X-Consumer-Username": "$consumer_name"}}
    }
  },
  "upstream": {
    "type": "roundrobin",
    "nodes": {"upstream:8080": 1},
    "timeout": {"connect": 5, "send": 2, "read": 1}
  }
}'

# 路由二：慢接口，单独一条，避免 429 干扰超时实验。
curl -sS -o /dev/null -w 'route-2  %{http_code}\n' -X PUT "$ADMIN/apisix/admin/routes/order-slow" "${H[@]}" -d '{
  "name": "order-slow",
  "uri": "/api/slow",
  "plugins": {"jwt-auth": {}},
  "upstream": {
    "type": "roundrobin",
    "nodes": {"upstream:8080": 1},
    "timeout": {"connect": 5, "send": 2, "read": 1}
  }
}'

# 路由三：熔断。连续 3 次 500 后打开，之后直接返回 503，60 秒后再试。
curl -sS -o /dev/null -w 'route-3  %{http_code}\n' -X PUT "$ADMIN/apisix/admin/routes/order-breaker" "${H[@]}" -d '{
  "name": "order-breaker",
  "uri": "/breaker/fail",
  "plugins": {
    "jwt-auth": {},
    "api-breaker": {
      "break_response_code": 503,
      "break_response_body": "{\"error\":\"circuit open\"}",
      "unhealthy": {"http_statuses": [500], "failures": 3},
      "healthy": {"http_statuses": [200], "successes": 2},
      "max_breaker_sec": 60
    },
    "proxy-rewrite": {"regex_uri": ["^/breaker/(.*)", "/order/$1"]}
  },
  "upstream": {
    "type": "roundrobin",
    "nodes": {"upstream:8080": 1},
    "timeout": {"connect": 5, "send": 2, "read": 1}
  }
}'
