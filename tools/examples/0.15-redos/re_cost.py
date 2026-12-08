#!/usr/bin/env python3
"""re_cost.py —— 同一段输入，三种写法的实际耗时（度量「回溯」的代价）。

每次匹配加 20 秒看门狗（SIGALRM），防止某一行把整台机器拖住。
为什么这里没法用 Go：Go 标准库 regexp 就是 RE2，不回溯，
用同一条正则只会得到微秒级的结果，量不出「回溯」这件事。
"""
import re
import signal
import time


class TooSlow(Exception):
    """到点还没算完，等价于「这一行跑不完」。"""


def on_alarm(signum, frame):
    raise TooSlow


signal.signal(signal.SIGALRM, on_alarm)

PATTERNS = [
    ("嵌套量词 (a+)+$", r"(a+)+$"),
    ("原子组 (?>a+)+$", r"(?>a+)+$"),
    ("线性   a+$", r"a+$"),
]

print(f"{'输入长度':>8}" + "".join(f"{name:>20}" for name, _ in PATTERNS))
for n in (16, 20, 24, 26, 28):
    text = "a" * n + "!"  # 结尾加感叹号：必然失配，逼出全部回溯
    cells = []
    for name, pat in PATTERNS:
        rx = re.compile(pat)
        signal.setitimer(signal.ITIMER_REAL, 20.0)
        t0 = time.perf_counter()
        try:
            rx.match(text)
            cells.append(f"{(time.perf_counter() - t0) * 1000:>17.2f}ms")
        except TooSlow:
            cells.append(f"{'>20s':>19}")
        finally:
            signal.setitimer(signal.ITIMER_REAL, 0)
    print(f"{n:>8}" + "".join(cells))
