#!/usr/bin/env bash
# 45.0 生产版：装起连验退中的「验」与「退」。
# 前置：先跑过 setup.sh。执行：bash run.sh > raw.txt 2>&1
set -uo pipefail
cd "$(dirname "$0")"

s() { printf '\n===== %s =====\n' "$1"; }
c() {
  printf '\n$ %s\n' "$1"
  sh -c "$1"
  printf '\n'
}

s '起：确认容器、版本与健康'
c 'docker ps --format "{{.Names}}\t{{.Image}}\t{{.Status}}\t{{.Ports}}" | grep es450'
c 'docker logs es450 2>&1 | grep -E "Security is disabled|started" | tail -3'
c 'curl --noproxy "*" -sS "http://127.0.0.1:9200/?pretty"'

s '连：集群与节点'
c 'curl --noproxy "*" -sS "http://127.0.0.1:9200/_cat/health?v"'
c 'curl --noproxy "*" -sS "http://127.0.0.1:9200/_cat/nodes?v"'
c 'curl --noproxy "*" -sS "http://127.0.0.1:9200/_cat/shards?v"'

s '验 1：分词对账——写侧和读侧必须切出同一份词'
c 'curl --noproxy "*" -sS -X POST "http://127.0.0.1:9200/_analyze?pretty" -H "Content-Type: application/json" --data-binary @analyze-standard.json'
c 'curl --noproxy "*" -sS -X POST "http://127.0.0.1:9200/_analyze?pretty" -H "Content-Type: application/json" --data-binary @analyze-smartcn.json'

s '验 2：PUT mapping——先定字段怎么存、怎么切'
c 'curl --noproxy "*" -sS -X PUT "http://127.0.0.1:9200/shop_products?pretty" -H "Content-Type: application/json" --data-binary @mapping.json'
c 'curl --noproxy "*" -sS "http://127.0.0.1:9200/shop_products/_mapping?pretty"'

s '验 3：_bulk 写 6 条文档并立刻可搜'
c 'curl --noproxy "*" -sS -X POST "http://127.0.0.1:9200/shop_products/_bulk?refresh=wait_for&pretty" -H "Content-Type: application/x-ndjson" --data-binary @products.ndjson'
c 'curl --noproxy "*" -sS "http://127.0.0.1:9200/_cat/indices?v"'
c 'curl --noproxy "*" -sS "http://127.0.0.1:9200/shop_products/_doc/doc0?pretty"'

s '验 4：查询 DSL——match / term / range / bool'
c 'curl --noproxy "*" -sS -X POST "http://127.0.0.1:9200/shop_products/_search?pretty&filter_path=hits.total.value,hits.hits._id,hits.hits._source.title,hits.hits._source.category,hits.hits._source.price" -H "Content-Type: application/json" --data-binary @q-match.json'
c 'curl --noproxy "*" -sS -X POST "http://127.0.0.1:9200/shop_products/_search?pretty&filter_path=hits.total.value,hits.hits._id,hits.hits._source.title,hits.hits._source.category,hits.hits._source.price" -H "Content-Type: application/json" --data-binary @q-match-and.json'
c 'curl --noproxy "*" -sS -X POST "http://127.0.0.1:9200/shop_products/_search?pretty&filter_path=hits.total.value,hits.hits._id,hits.hits._source.title,hits.hits._source.category,hits.hits._source.price" -H "Content-Type: application/json" --data-binary @q-term-text-whole.json'
c 'curl --noproxy "*" -sS -X POST "http://127.0.0.1:9200/shop_products/_search?pretty&filter_path=hits.total.value,hits.hits._id,hits.hits._source.title,hits.hits._source.category,hits.hits._source.price" -H "Content-Type: application/json" --data-binary @q-term-text-token.json'
c 'curl --noproxy "*" -sS -X POST "http://127.0.0.1:9200/shop_products/_search?pretty&filter_path=hits.total.value,hits.hits._id,hits.hits._source.title,hits.hits._source.category,hits.hits._source.price" -H "Content-Type: application/json" --data-binary @q-term-keyword.json'
c 'curl --noproxy "*" -sS -X POST "http://127.0.0.1:9200/shop_products/_search?pretty&filter_path=hits.total.value,hits.hits._id,hits.hits._source.title,hits.hits._source.category,hits.hits._source.price" -H "Content-Type: application/json" --data-binary @q-range.json'
c 'curl --noproxy "*" -sS -X POST "http://127.0.0.1:9200/shop_products/_search?pretty&filter_path=hits.total.value,hits.hits._id,hits.hits._source.title,hits.hits._source.category,hits.hits._source.price" -H "Content-Type: application/json" --data-binary @q-bool.json'

s '失败路径 1：连错端口'
c 'curl --noproxy "*" -sS -i "http://127.0.0.1:9201/" 2>&1'

s '失败路径 2：DSL 参数写错——operator 只认 and / or'
c 'curl --noproxy "*" -sS -X POST "http://127.0.0.1:9200/shop_products/_search?pretty" -H "Content-Type: application/json" --data-binary @fail-bad-operator.json'

s '失败路径 3：字段类型不匹配——float 字段塞中文字符串'
c 'curl --noproxy "*" -sS -X POST "http://127.0.0.1:9200/shop_products/_doc/doc0?pretty" -H "Content-Type: application/json" --data-binary @fail-bad-price.json'

s '失败路径 4：深分页被拒——默认最多取前 10000 条'
c 'curl --noproxy "*" -sS "http://127.0.0.1:9200/shop_products/_search?pretty&from=10001&size=10"'

s '退：删掉实验索引，确认回到空库'
c 'curl --noproxy "*" -sS -X DELETE "http://127.0.0.1:9200/shop_products?pretty"'
c 'curl --noproxy "*" -sS "http://127.0.0.1:9200/_cat/indices?v"'
