#!/usr/bin/env python3
"""用 Prometheus HTTP API 按租户算 QPS、错误率、P99 与成本占比。"""
import json
import sys
import urllib.parse
import urllib.request

BASE = "http://127.0.0.1:19090"

QUERIES = [
    ("QPS（成功请求/秒）", 'sum by (tenant) (rate(http_requests_total{status="200"}[10s]))'),
    ("错误率（非200占比）", 'sum by (tenant) (rate(http_requests_total{status!="200"}[10s])) / clamp_min(sum by (tenant) (rate(http_requests_total[10s])), 0.001)'),
    ("P99 延迟（秒，成功请求）", 'histogram_quantile(0.99, sum by (le, tenant) (rate(http_request_duration_seconds_bucket[10s])))'),
    ("阶段成本（分，10s 增量）", 'sum by (tenant) (increase(tenant_cost_cents_total[10s]))'),
    ("成本占比", 'sum by (tenant) (increase(tenant_cost_cents_total[10s])) / scalar(sum(increase(tenant_cost_cents_total[10s])))'),
]

def query(expr, at):
    url = BASE + "/api/v1/query?" + urllib.parse.urlencode({"query": expr, "time": at})
    with urllib.request.urlopen(url, timeout=10) as r:
        return json.load(r)["data"]["result"]

def main():
    at = sys.argv[1] if len(sys.argv) > 1 else None
    for title, expr in QUERIES:
        rows = query(expr, at) if at else query(expr, None)
        vals = {}
        for r in rows:
            t = r["metric"].get("tenant", "?")
            vals[t] = float(r["value"][1])
        line = "  ".join(f"{t}={vals[t]:.3f}" for t in sorted(vals))
        print(f"  {title}: {line}")

if __name__ == "__main__":
    main()
