#!/usr/bin/env python3
"""把 Prometheus 的 /api/v1/query 返回整理成一行一个结果，方便贴进正文。"""
import json
import sys
import urllib.parse
import urllib.request


def main() -> None:
    query = sys.argv[1]
    url = "http://127.0.0.1:9090/api/v1/query?" + urllib.parse.urlencode({"query": query})
    with urllib.request.urlopen(url, timeout=10) as r:
        body = json.load(r)
    if body["status"] != "success":
        print("query failed:", body)
        sys.exit(1)
    rows = body["data"]["result"]
    if not rows:
        print("(empty)")
        return
    for row in rows:
        labels = ",".join(f"{k}={v}" for k, v in sorted(row["metric"].items()))
        print(f"{labels or '-'} => {row['value'][1]}")


if __name__ == "__main__":
    main()
