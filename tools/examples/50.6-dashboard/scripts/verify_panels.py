#!/usr/bin/env python3
"""逐格核对：用 Grafana 的 /api/ds/query 跑 dashboard JSON 里的每条查询，打印真实返回。

用法：python3 scripts/verify_panels.py grafana/dashboards/oncall.json
前提：Grafana 在 localhost:3000，数据源 uid 为 prom-main。
"""
import json
import sys
import urllib.request

GRAFANA = "http://localhost:3000"


def post(path, body):
    req = urllib.request.Request(
        GRAFANA + path,
        data=json.dumps(body).encode(),
        headers={"Content-Type": "application/json"},
    )
    with urllib.request.urlopen(req) as r:
        return json.load(r)


def main(path):
    d = json.load(open(path))
    print(f"dashboard: {d['title']}  uid={d['uid']}  panels={len(d['panels'])}")
    print(f"{'id':>2}  {'title':<28} {'unit':<12} {'series':>6}  首个值 / 错误")
    print("-" * 78)
    for p in d["panels"]:
        queries = [
            {
                "refId": t["refId"],
                "datasource": t["datasource"],
                "expr": t["expr"],
                "instant": True,
                "range": False,
            }
            for t in p["targets"]
        ]
        body = {"queries": queries, "from": "now-6h", "to": "now"}
        try:
            res = post("/api/ds/query", body)
        except urllib.error.HTTPError as e:
            print(f"{p['id']:>2}  {p['title'][:28]:<28} {'':<12} {'':>6}  HTTP {e.code}: {e.read().decode()[:80]}")
            continue
        series = 0
        first = "-"
        err = ""
        for ref, r in res.get("results", {}).items():
            if r.get("error"):
                err = r["error"][:80]
                continue
            for frame in r.get("frames", []):
                vals = frame.get("data", {}).get("values", [])
                if len(vals) >= 2 and vals[1] and vals[1][0] is not None:
                    series += 1
                    if first == "-":
                        first = f"{vals[1][0]:.4g}"
        unit = p.get("fieldConfig", {}).get("defaults", {}).get("unit", "")
        print(f"{p['id']:>2}  {p['title'][:28]:<28} {unit:<12} {series:>6}  {first} {err}")


if __name__ == "__main__":
    main(sys.argv[1])
