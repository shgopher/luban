#!/usr/bin/env python3
"""生成同一批指标样本的两种文本格式，供 Prometheus backfill 与 VictoriaMetrics 导入对比。

用法: gen_dataset.py <series数> <每序列样本数> <起始epoch秒> <间隔秒> <输出前缀>
输出: <前缀>.om（OpenMetrics，时间戳为秒）与 <前缀>.vm（Prometheus 文本，时间戳为毫秒）
"""
import random
import sys

n_series = int(sys.argv[1])
n_samples = int(sys.argv[2])
t0 = int(sys.argv[3])
step = int(sys.argv[4])
prefix = sys.argv[5]

codes = ["200", "201", "404", "500"]
with open(prefix + ".om", "w") as om, open(prefix + ".vm", "w") as vm:
    om.write("# TYPE order_requests_total counter\n")
    for i in range(n_series):
        route = f"/api/r{i % 5}"
        code = codes[(i // 5) % 4]
        region = f"r{(i // 20) % 10:02d}"
        tenant = f"t{(i // 200) % 100:03d}"
        labels = f'route="{route}",code="{code}",region="{region}",tenant="{tenant}"'
        val = 100
        rng = random.Random(501_000 + i)  # 每条序列一个固定种子，可复现
        for s in range(n_samples):
            ts = t0 + s * step
            val += 1 + rng.randrange(10)  # 整数计数器，每步 +1..10，确定性伪随机
            om.write(f"order_requests_total{{{labels}}} {val} {ts}.000\n")
            vm.write(f"order_requests_total{{{labels}}} {val} {ts}000\n")
    om.write("# EOF\n")
print(f"series={n_series} samples/series={n_samples} total={n_series*n_samples}")
