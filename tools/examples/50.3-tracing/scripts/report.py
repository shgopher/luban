#!/usr/bin/env python3
"""把 file exporter 的 JSONL 摊平成 span 列表并统计：span 数、trace 数、错误 trace 数、完整树数。"""
import json, sys, collections

def load(path):
    spans = []
    with open(path) as f:
        for line in f:
            for rs in json.loads(line)["resourceSpans"]:
                svc = {a["key"]: list(a["value"].values())[0] for a in rs["resource"]["attributes"]}
                for ss in rs["scopeSpans"]:
                    for s in ss["spans"]:
                        s["svc"] = svc.get("service.name")
                        spans.append(s)
    return spans

def main(path):
    spans = load(path)
    by_trace = collections.defaultdict(list)
    for s in spans:
        by_trace[s["traceId"]].append(s)
    err = [t for t, ss in by_trace.items() if any(s.get("status", {}).get("code") == 2 for s in ss)]
    slow = [t for t, ss in by_trace.items() if any((int(s["endTimeUnixNano"]) - int(s["startTimeUnixNano"])) >= 500_000_000 for s in ss)]
    # 完整树：每棵 trace 里 server 根 span 存在，且所有 span 的 parent 都能在本 trace 找到（或为空）
    complete = 0
    for t, ss in by_trace.items():
        ids = {s["spanId"] for s in ss}
        roots = [s for s in ss if not s.get("parentSpanId") and s["kind"] == 2]
        if roots and all((not s.get("parentSpanId")) or s["parentSpanId"] in ids for s in ss):
            complete += 1
    print(f"文件           {path}")
    print(f"span 数        {len(spans)}")
    print(f"trace 数       {len(by_trace)}")
    print(f"错误 trace     {len(err)}")
    print(f"慢 trace(>=500ms) {len(slow)}")
    print(f"完整 trace 树  {complete}")
    print(f"按服务         {dict(collections.Counter(s['svc'] for s in spans))}")

if __name__ == "__main__":
    main(sys.argv[1])
