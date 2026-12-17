#!/usr/bin/env bash
# 45.6 实验：聚合、doc_values/fielddata、更新删除与乐观并发。前置：bash setup.sh
set -uo pipefail
export PATH=/opt/homebrew/bin:$PATH
cd "$(dirname "$0")"
ES=http://127.0.0.1:9200
CURL="curl --noproxy * -sS"
s(){ printf '\n===== %s =====\n' "$1"; }
c(){ printf '\n$ %s\n' "$1"; sh -c "$1"; printf '\n'; }

s '版本与清理'
c "curl --noproxy '*' -sS $ES/ | python3 -c 'import sys,json; d=json.load(sys.stdin); print(d[\"version\"][\"number\"], d[\"version\"][\"build_flavor\"])'"
c "curl --noproxy '*' -sS -X DELETE $ES/orders,orders_nodv,ticket?pretty >/dev/null || true"

s '建索引：三主分片、字段映射、嵌套 items'
cat > mapping.json <<'JSON'
{
  "settings": {"number_of_shards": 3, "number_of_replicas": 0},
  "mappings": {"properties": {
    "order_id": {"type": "keyword"},
    "tenant": {"type": "keyword"},
    "category": {"type": "keyword"},
    "status": {"type": "keyword"},
    "amount": {"type": "double"},
    "created_at": {"type": "date"},
    "user_id": {"type": "keyword"},
    "note": {"type": "text"},
    "items": {"type": "nested", "properties": {
      "sku": {"type": "keyword"}, "qty": {"type": "integer"}, "price": {"type": "double"}
    }}
  }}
}
JSON
c "curl --noproxy '*' -sS -X PUT $ES/orders -H 'Content-Type: application/json' --data-binary @mapping.json"
c "python3 gen.py && curl --noproxy '*' -sS -X POST \"$ES/orders/_bulk?refresh=true\" -H 'Content-Type: application/x-ndjson' --data-binary @orders.ndjson | python3 -c 'import sys,json; d=json.load(sys.stdin); print(\"errors=\", d[\"errors\"], \"items=\", len(d[\"items\"]))'"
c "curl --noproxy '*' -sS $ES/_cat/count/orders?v"

s '聚合一：terms 桶 + 误差上界（3 个分片各自先算）'
cat > agg_terms.json <<'JSON'
{
  "size": 0,
  "aggs": {
    "by_user": {"terms": {"field": "user_id", "size": 3, "show_term_doc_count_error": true}},
    "by_category": {"terms": {"field": "category", "size": 10}}
  }
}
JSON
c "curl --noproxy '*' -sS -X POST $ES/orders/_search -H 'Content-Type: application/json' --data-binary @agg_terms.json | python3 -m json.tool"

s '聚合二：cardinality 精度阈值（精确 5000 个 user_id）'
cat > agg_card.json <<'JSON'
{
  "size": 0,
  "aggs": {
    "low": {"cardinality": {"field": "user_id", "precision_threshold": 10}},
    "default": {"cardinality": {"field": "user_id"}},
    "high": {"cardinality": {"field": "user_id", "precision_threshold": 40000}}
  }
}
JSON
c "curl --noproxy '*' -sS -X POST $ES/orders/_search -H 'Content-Type: application/json' --data-binary @agg_card.json | python3 -m json.tool"

s '聚合三：日期直方图 + 子聚合'
cat > agg_hist.json <<'JSON'
{
  "size": 0,
  "aggs": {
    "per_day": {
      "date_histogram": {"field": "created_at", "calendar_interval": "day"},
      "aggs": {"avg_amount": {"avg": {"field": "amount"}}}
    }
  }
}
JSON
c "curl --noproxy '*' -sS -X POST $ES/orders/_search -H 'Content-Type: application/json' --data-binary @agg_hist.json | python3 -c 'import sys,json; b=json.load(sys.stdin)[\"aggregations\"][\"per_day\"][\"buckets\"]; print(\"buckets=\", len(b)); [print(x[\"key_as_string\"], x[\"doc_count\"], round(x[\"avg_amount\"][\"value\"],2)) for x in b[:3]]'"

s '聚合四：nested 聚合（对象数组必须走 nested，否则跨对象串台）'
cat > agg_nested.json <<'JSON'
{
  "size": 0,
  "aggs": {
    "items": {
      "nested": {"path": "items"},
      "aggs": {"top_sku": {"terms": {"field": "items.sku", "size": 5}}}
    }
  }
}
JSON
c "curl --noproxy '*' -sS -X POST $ES/orders/_search -H 'Content-Type: application/json' --data-binary @agg_nested.json | python3 -c 'import sys,json; b=json.load(sys.stdin)[\"aggregations\"][\"items\"][\"top_sku\"][\"buckets\"]; [print(x[\"key\"], x[\"doc_count\"]) for x in b]'"

s 'doc_values：文本字段不能排序聚合，keyword 关掉 doc_values 也不能'
c "curl --noproxy '*' -sS -X POST $ES/orders/_search -H 'Content-Type: application/json' -d '{\"size\":0,\"aggs\":{\"by_note\":{\"terms\":{\"field\":\"note\"}}}}' | python3 -m json.tool"
c "curl --noproxy '*' -sS -X PUT $ES/orders_nodv -H 'Content-Type: application/json' -d '{\"settings\":{\"number_of_shards\":1,\"number_of_replicas\":0},\"mappings\":{\"properties\":{\"category\":{\"type\":\"keyword\",\"doc_values\":false}}}}'"
c "curl --noproxy '*' -sS -X POST '$ES/orders_nodv/_doc/1?refresh=true' -H 'Content-Type: application/json' -d '{\"category\":\"books\"}'"
c "curl --noproxy '*' -sS -X POST $ES/orders_nodv/_search -H 'Content-Type: application/json' -d '{\"size\":0,\"aggs\":{\"by_cat\":{\"terms\":{\"field\":\"category\"}}}}' | python3 -m json.tool"

s '写入后的真相：更新 = 标记删除 + 新段'
c "curl --noproxy '*' -sS -X PUT $ES/ticket -H 'Content-Type: application/json' -d '{\"settings\":{\"number_of_shards\":1,\"number_of_replicas\":0}}' >/dev/null"
for n in 1 2 3 4 5; do
  c "curl --noproxy '*' -sS -X PUT '$ES/ticket/_doc/1?refresh=true' -H 'Content-Type: application/json' -d '{\"status\":\"open\",\"rev\":$n}' | python3 -c 'import sys,json; d=json.load(sys.stdin); print(d[\"_version\"], d[\"_seq_no\"], d[\"_primary_term\"], d[\"result\"])'"
done
c "curl --noproxy '*' -sS '$ES/ticket/_stats/docs,store?pretty' | python3 -c 'import sys,json; d=json.load(sys.stdin)[\"indices\"][\"ticket\"][\"primaries\"]; print(\"docs.count=\", d[\"docs\"][\"count\"], \"docs.deleted=\", d[\"docs\"][\"deleted\"], \"total_size_in_bytes=\", d[\"docs\"][\"total_size_in_bytes\"])'"
c "curl --noproxy '*' -sS '$ES/_cat/segments/ticket?v&h=segment,docs.count,docs.deleted,size'"
c "curl --noproxy '*' -sS -X POST '$ES/ticket/_forcemerge?max_num_segments=1&pretty'" 
sleep 3
c "curl --noproxy '*' -sS -X POST '$ES/ticket/_refresh' >/dev/null; curl --noproxy '*' -sS '$ES/_cat/segments/ticket?v&h=segment,docs.count,docs.deleted,size'" 
c "curl --noproxy '*' -sS '$ES/ticket/_stats/docs,store?pretty' | python3 -c 'import sys,json; d=json.load(sys.stdin)[\"indices\"][\"ticket\"][\"primaries\"]; print(\"after forcemerge: docs.count=\", d[\"docs\"][\"count\"], \"docs.deleted=\", d[\"docs\"][\"deleted\"], \"total_size_in_bytes=\", d[\"docs\"][\"total_size_in_bytes\"])'"

s '乐观并发：旧 _seq_no 再写一次 → 409'
c "curl --noproxy '*' -sS '$ES/ticket/_doc/1' | python3 -c 'import sys,json; d=json.load(sys.stdin); print(\"_seq_no=\", d[\"_seq_no\"], \"_primary_term=\", d[\"_primary_term\"], \"_source=\", d[\"_source\"])'"
SEQ=$(curl --noproxy '*' -sS $ES/ticket/_doc/1 | python3 -c 'import sys,json;print(json.load(sys.stdin)["_seq_no"])')
PT=$(curl --noproxy '*' -sS $ES/ticket/_doc/1 | python3 -c 'import sys,json;print(json.load(sys.stdin)["_primary_term"])')
c "curl --noproxy '*' -sS -X PUT \"$ES/ticket/_doc/1?if_seq_no=$SEQ&if_primary_term=$PT&refresh=true\" -H 'Content-Type: application/json' -d '{\"status\":\"done\",\"rev\":6}' | python3 -c 'import sys,json; d=json.load(sys.stdin); print(d[\"result\"], d[\"_version\"], d[\"_seq_no\"])'"
c "curl --noproxy '*' -sS -X PUT \"$ES/ticket/_doc/1?if_seq_no=$SEQ&if_primary_term=$PT&refresh=true\" -H 'Content-Type: application/json' -d '{\"status\":\"done\",\"rev\":6}' | python3 -m json.tool"

s '删除与 update_by_query 的版本冲突'
c "curl --noproxy '*' -sS -X DELETE '$ES/ticket/_doc/1?refresh=true' | python3 -c 'import sys,json; d=json.load(sys.stdin); print(d[\"result\"], d[\"_version\"])'"
printf '\n'
c "curl --noproxy '*' -sS '$ES/ticket/_stats/docs?pretty' | python3 -c 'import sys,json; d=json.load(sys.stdin)[\"indices\"][\"ticket\"][\"primaries\"][\"docs\"]; print(d)'"
