# 0.15-redos：把「回溯的代价」量出来

[0.15 正则的代价](../../../v2/内功/0-内功/0.15-正则的代价.md) 的配套代码。三组实验，各自回答一个问题。

```bash
cd tools/examples/0.15-redos
python3 re_cost.py        # 嵌套量词 / 原子组 / 线性，同一段输入
python3 branch_cost.py    # 分支里重复字符类 vs 提取公共部分
go run .                  # RE2 线性、RE2 不支持的语法、超时守卫
```

前提：Python 3.11+（`(?>…)` 原子组从 3.11 开始支持；本节在 3.14.8 上跑）、Go 1.21+（本节在 go1.27.1 上跑）。

## 为什么两组实验用两种语言

- `re_cost.py` / `branch_cost.py` 必须用**回溯引擎**才量得出来。Go 标准库 `regexp` 是 RE2，不回溯，同一条 `(a+)+$` 在它手里只有微秒级结果，量不出「回溯」这件事。
- `main.go` 反过来，专门用 RE2 做对照：同一段输入在不回溯的引擎上有多快，以及为了快它丢掉了哪些语法。

## 真实输出

### `python3 re_cost.py`（Python 3.14.8，macOS arm64）

```text
    输入长度         嵌套量词 (a+)+$        原子组 (?>a+)+$            线性   a+$
      16             2.97ms             0.00ms             0.00ms
      20            46.55ms             0.00ms             0.00ms
      24           801.58ms             0.07ms             0.00ms
      26          3075.02ms             0.02ms             0.00ms
      28         11780.94ms             0.03ms             0.00ms
```

读法：每多一个 `a` 耗时约翻倍（16→28 是 12 个字符，约 3966 倍，`2¹²=4096`）；原子组把同一个病直接消掉，代价是语义变了。

### `python3 branch_cost.py`

```text
    输入长度     重复分支 ^(a|a)+$         去重   ^a+$
      12           0.32ms           0.00ms
      16           4.95ms           0.00ms
      20          80.57ms           0.00ms
      24        1288.60ms           0.00ms
```

两条正则接受的语言完全一样（一个以上、只含小写字母）。差别只在「一个字母写成两个分支」还是「写成一个类」。

### `go run .`

```text
== 1. RE2：同一条 (a+)+$，只随长度线性增长 ==
  输入    28 字符  匹配=false  耗时=33.709µs
  输入   200 字符  匹配=false  耗时=20.542µs
  输入  2000 字符  匹配=false  耗时=234.458µs
  输入 20000 字符  匹配=false  耗时=2.893542ms

== 2. RE2 是子集：这些写法编译期就失败 ==
  (?>a+)+$     -> 拒绝：error parsing regexp: invalid or unsupported Perl syntax: `(?>`
  (a)\1        -> 拒绝：error parsing regexp: invalid escape sequence: `\1`
  (?<=x)a      -> 拒绝：error parsing regexp: invalid named capture: `(?<=x)a`
  a*+          -> 拒绝：error parsing regexp: invalid nested repetition operator: `*+`

== 3. 超时守卫：到点就放弃，且不留下僵住的 goroutine ==
  结局 A  正常匹配  结果=true err=<nil>
  结局 B  守卫 100ms 后返回  err=超过 100ms 仍未返回，放弃
  守卫返回 450ms 后：工作 goroutine 已退出，没有阻塞在 send 上
```

### `SIGALRM` 能真的打断匹配（正文第七节引用）

```python
import re, signal

class TooSlow(Exception):
    pass

def on_alarm(signum, frame):
    raise TooSlow          # 闹钟到点，直接在匹配循环里抛异常

signal.signal(signal.SIGALRM, on_alarm)
signal.setitimer(signal.ITIMER_REAL, 0.5)
try:
    re.match(r"(a+)+$", "a" * 60 + "!")   # 不打断的话要跑很久
except TooSlow:
    print("0.5 秒被 SIGALRM 打断")
```

本机输出：`0.5 秒被 SIGALRM 打断，实际经过 504.4ms`（打印里加了 `time.perf_counter()` 计时）。

## 哪些数字会漂

- 绝对耗时受机器负载影响，本机同一段代码连跑两次，28 字符可能在 10~12 秒之间浮动。**看趋势（每加 1 个字符约 ×2），别死记某一毫秒。**
- Go 那组前两个数（28、200 字符）受进程启动与内存分配影响偏大，看 2000 / 20000 之间的线性关系更稳。
- `0.00ms` 是「小于计时精度」，不是零成本。

## 两处刻意留的坑

- `withTimeout` 的 `done` 必须带缓冲（`make(chan bool, 1)`）。不加缓冲，超时之后工作 goroutine 会永远卡在 send 上——每次超时泄漏一个 goroutine。
- 超时只让调用方不再等，被放弃的计算还在后台跑。它占着锁或连接时，「慢」会变成「堆积」；所以超时是兜底，不是解决方案。

## GIF 与图的重生成

正文两张 SVG 是手写的（`v2/内功/0-内功/assets/0.15/`）。回溯动画由脚本生成：

```bash
/Users/shgopher/.dsh/dsh-runtimes/dsh-primary-runtime/dependencies/python/bin/python3 \
  v2/内功/0-内功/assets/0.15/gen_backtrack_gif.py
```

输出 `gif/backtrack.gif`（8 帧，约 110 KB）与静态兜底 `png/backtrack.png`。
