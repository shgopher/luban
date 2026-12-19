"""压测客户端：并发发 N 个请求，打印服务端实际批大小分布与客户端 p50/p99。"""
from __future__ import annotations

import argparse
import json
import time
import urllib.request
from concurrent.futures import ThreadPoolExecutor

def call(base: str, payload: dict) -> tuple[int, float, dict | str]:
    data = json.dumps(payload).encode()
    req = urllib.request.Request(base + "/predict", data=data, headers={"Content-Type": "application/json"})
    t0 = time.perf_counter()
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            body = resp.read().decode()
            return resp.status, (time.perf_counter() - t0) * 1000, json.loads(body)
    except urllib.error.HTTPError as e:
        return e.code, (time.perf_counter() - t0) * 1000, e.read().decode()[:200]

def pct(vals: list[float], p: float) -> float:
    s = sorted(vals)
    idx = min(len(s) - 1, int(round((p / 100) * (len(s) - 1))))
    return s[idx]

def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--base", default="http://127.0.0.1:3000")
    ap.add_argument("--n", type=int, default=120)
    ap.add_argument("--concurrency", type=int, default=32)
    args = ap.parse_args()

    payloads = [
        {"samples": [[25 + (i % 20), 2 + (i % 7)]]}
        for i in range(args.n)
    ]
    lat, codes = [], []
    with ThreadPoolExecutor(max_workers=args.concurrency) as ex:
        for status, ms, _ in ex.map(lambda p: call(args.base, p), payloads):
            codes.append(status)
            lat.append(ms)
    ok = sum(1 for c in codes if c == 200)
    from collections import Counter
    print(f"requests={args.n} concurrency={args.concurrency} ok={ok} failed={args.n - ok} codes={dict(sorted(Counter(codes).items()))}")
    print(f"latency_ms p50={pct(lat, 50):.1f} p95={pct(lat, 95):.1f} p99={pct(lat, 99):.1f} max={max(lat):.1f}")

if __name__ == "__main__":
    main()