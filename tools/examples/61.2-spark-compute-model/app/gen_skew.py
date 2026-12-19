#!/usr/bin/env python3
"""90% 记录集中到 hot key，其余分散到 199 个 key，共 20 万条，每条 100 字节。"""
import random, sys
out = sys.argv[1]
rng = random.Random(7)
with open(out, "w", encoding="utf-8") as f:
    chunk = []
    for i in range(200_000):
        key = "hot" if i % 10 < 9 else "key-%03d" % (i % 199)
        payload = rng.getrandbits(360).to_bytes(45, "big").hex()
        chunk.append("%s %s\n" % (key, payload))
        if len(chunk) == 10000:
            f.write("".join(chunk)); chunk.clear()
    if chunk: f.write("".join(chunk))
print("wrote", out)
