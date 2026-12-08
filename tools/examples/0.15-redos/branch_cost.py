#!/usr/bin/env python3
"""branch_cost.py —— 多选分支里「重复写同一个字符类」的代价。

两条正则接受的语言完全一样：一个以上、只含小写字母的串。
唯一的差别是：上面那条把「一个字母」写了两遍（两个分支都认 a），
下面那条只写了一遍。失配时，引擎要枚举「每个 a 走哪个分支」的全部组合。

两处写法上的讲究：
  · re.compile 只做一次，不要在计时区间里构造 —— 否则测到的是编译成本；
  · 每条跑 3 次取最小值 —— 排掉调度抖动，留下的更接近「算法本身」的耗时。
n 最大 24，最慢约 1.4 秒，所以不需要看门狗。
"""
import re
import time

PATTERNS = [
    ("重复分支 ^(a|a)+$", re.compile(r"^(a|a)+$")),   # 两个分支都接受 a
    ("去重   ^a+$", re.compile(r"^a+$")),             # 只有一个分支
]


def best_of_3(rx, text):
    """跑 3 次取最小值：抖动只会让数字变大，不会让它变小。"""
    best = float("inf")
    for _ in range(3):
        t0 = time.perf_counter()
        rx.match(text)
        best = min(best, time.perf_counter() - t0)
    return best * 1000


print(f"{'输入长度':>8}" + "".join(f"{name:>18}" for name, _ in PATTERNS))
for n in (12, 16, 20, 24):
    text = "a" * n + "!"                  # 必然失配
    cells = [f"{best_of_3(rx, text):>15.2f}ms" for _, rx in PATTERNS]
    print(f"{n:>8}" + "".join(cells))
