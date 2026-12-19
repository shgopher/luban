#!/usr/bin/env python3
"""生成 200,000 条记录，每条 100 字节：8 字节 key + 空格 + 90 位随机十六进制载荷 + 换行。"""
import random, sys
out = sys.argv[1]
N, K = 200_000, 2_000
rng = random.Random(42)
with open(out, "w", encoding="utf-8") as f:
    chunk = []
    for i in range(N):
        payload = rng.getrandbits(360).to_bytes(45, "big").hex()  # 90 个随机十六进制字符
        chunk.append("key-%04d %s\n" % (i % K, payload))
        if len(chunk) == 10000:
            f.write("".join(chunk)); chunk.clear()
    if chunk: f.write("".join(chunk))
print("wrote", out, "lines=", N)
