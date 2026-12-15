#!/usr/bin/env python3
"""按首读工件逐题填入 11.1 的答卷；只改答案行，不改题目。"""
import importlib.util
import re
import sys
from pathlib import Path

# 按仓库惯例：先把模块放进 sys.modules，再 exec_module，避免 dataclass 在 exec 中解析失败。
spec = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

AUDIT = Path("/Users/shgopher/Desktop/family/luban/.audit/11.1-进程-线程与调度-首读-2026-12-14.md")

answers = {
    "R0": "Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。",

    "B1": "开场用订单服务加线程反而变慢的场景，解释粮票与配额，摆平 vruntime 和 nr_throttled，给出前置与全文地图。",
    "B2": "定义进程是资源包，用两个服务实例说明 mm/files/cred 隔离，讲 task_struct 与 pid/tgid，配图后用字段表做索引。",
    "B3": "用 ps -L 回显说明 pid 等于 tgid 的单线程进程，接着讲 R/S/D/T/Z 状态、fork 的 COW 三步与 clone/exec 的共享选择。",
    "B4": "定义线程是共享资源的执行序列，解释加线程不分 CPU 反而增加切换，用 workers=4/threads=8 回显区分 goroutine 与操作系统线程，再给多进程和多线程的选择边界。",
    "B5": "把调度定义为挑人规则，讲 CFS 的 vruntime 与权重、红黑树、EEVDF 旋钮变化、抢占两步和调度类顺序，并用两行账本引出图。",
    "B6": "给出调度手算图，转入原理版：程序不依赖真实组件，用三个任务和小整数把排序账本跑一遍。",
    "B7": "给出固定输入与 Go 核心代码，逐行解释 pick、delta、sliceNs，再用手算表、真实双端回显和边界说明把数字对齐。",
    "B8": "生产版说明为什么必须实测，钉死 Ubuntu、内核、Go、sysstat、cgroup 版本，解释 cpu.max、回滚与计数器字段，并贴环境初值。",
    "B9": "读 10 个周期全节流与 pidstat 的非自愿切换，指出 cache/TLB 未实测的边界，再给老 CFS 旋钮失效的失败路径。",
    "B10": "给 taskset 绑错 CPU 的第二条失败路径，说明 affinity 与 nproc，写回滚命令并总结按配额估并发的判断。",
    "B11": "反模式表把症状映射到改法，关联块给四篇边界链接，自检开头说明题目考判断。",
    "B12": "前四道自检题考 CPU 高吞吐不涨、每连接一进程、nice 是否绝对优先、容器配额与线程数。",
    "B13": "后四道自检题考 B 被多选是否等于优先级、D 状态、fork 成本与 nvcswch/cswch 的区分。",

    "T1": "ok · 判据：L27 有同名 H2「进程：一份资源和隔离的账单」，L29 写「进程不是一个抽象的『程序运行中』，它是一包能被内核一次性交出去、也能被隔离的资源」。",
    "T2": "ok · 判据：L63 有同名 H2「线程：共享同一份账单的多个执行流」，L65 写「一条能独立往前执行的序列」。",
    "T3": "ok · 判据：L21 写「nr_throttled 是 cgroup 统计里『这个周期被配额掐住』的次数」，L187 再给中文解释。",
    "T4": "ok · 判据：L19 写「µs（微秒，百万分之一秒）」，给了单位名和一个具体换算。",
    "T5": "ok · 判据：L17 写「top（一个按 CPU 占用排序看进程状态的命令）」，说明它是什么、看什么。",
    "T6": "ok · 判据：L17 写「CPU（Central Processing Unit，中央处理器，真正执行指令的芯片）」，缩写有全称和白话。",
    "T7": "ok · 判据：L17 的「一行」指命令行里的一行数字，是日常中文，不是本节引入的术语。",
    "T8": "ok · 判据：L39 表格的「列」指表格字段列，属日常中文；正文没有把它当名词解释。",
    "T9": "ok · 判据：L21 写「vruntime（虚拟运行时间，内核给任务记的欠账，欠得越少越早被挑中）是调度账本」。",
    "T10": "ok · 判据：L31 写「各自有一张 files（fd 表）」，L29 先解释 fd 是内核给打开文件或连接发的编号。",
    "T11": "ok · 判据：L31 写「cred（credentials，uid、gid 与 capabilities 等身份与权限）」。",
    "T12": "ok · 判据：L33 写「内核用一个叫 task_struct 的结构装下这些状态」，说明它是记录进程与线程状态的结构。",
    "T13": "ok · 判据：L33 写「tgid（Thread Group ID，线程组号）把一组线程归到同一个『进程』里」。",
    "T14": "ok · 判据：L33 写「group_leader 指向组长」，用线程组里的组长角色解释了它的作用。",
    "T15": "ok · 判据：L47 写「ps -L 把它的线程展开」，L33 也说明一行 tgid 展开后才是多个 pid。",
    "T16": "ok · 判据：L37 写「下面这张表只做索引，真正要看的是『哪张表被共享了』」，这里的索引指查阅目录，不是数据库索引。",
    "T17": "ok · 判据：L41 写「ls /proc/<pid>/（/proc 是内核导出的进程信息目录）」，命令与用途同格给出。",
    "T18": "ok · 判据：L42 写「ls -l /proc/<pid>/fd」用于查看打开的 fd 表，fd 定义在 L29。",
    "T19": "ok · 判据：L43 写「signal / sighand｜信号队列与处理函数表」，功能在同格说明。",
    "T20": "ok · 判据：L44 写「id <pid>（查看身份信息的命令，不同系统参数略有差异）」，用途与限制都给了。",
    "T21": "ok · 判据：L45 写「se / rt / dl｜普通 / 实时 / deadline 三类调度实体」，rt 的实时含义在表内给出；L98 再讲实时类顺序。",
    "T22": "ok · 判据：L45 写「观测用 /proc/<pid>/sched（内核导出的调度统计文件）」，路径是什么、能看什么同格给出。",
    "T23": "ok · 判据：L47 写「NLWP（Number of Threads，线程数）为 1」，L49 回显里也有对应列。",
    "T24": "ok · 判据：L47 对 NLWP 给出英文全称、中文名和具体值 1，缩写首现即展开。",
    "T25": "ok · 判据：L55 写「T 是停止（被 SIGSTOP（停止信号）或调试器按住）」，信号作用已白话说明。",
    "T26": "ok · 判据：L57 写「这叫 COW（Copy-On-Write，写时复制）」，前面三步手算说明只在写入时复制那一页。",
    "T27": "ok · 判据：L59 写「clone(flags) 是 fork() 的一般形式，flags 决定共享什么」，给出输入与输出关系。",
    "T28": "ok · 判据：L59 写「CLONE_VM（共享地址空间）」，标志作用就在括号里。",
    "T29": "ok · 判据：L59 写「CLONE_THREAD（放进同一线程组）」，标志作用就在括号里。",
    "T30": "ok · 判据：L59 写「clone(flags) 是 fork() 的一般形式」，L61 再收束为 fork 复制表、clone 选共享。",
    "T31": "ok · 判据：L59 写「exec()（把当前进程换成另一个程序）」，函数作用写在括号里。",
    "T32": "ok · 判据：L59 同一句解释 exec() 是「把当前进程换成另一个程序」，去掉括号即指同一调用。",
    "T33": "ok · 判据：L59 写「POSIX（Portable Operating System Interface，可移植操作系统接口，一套操作系统函数标准）线程」，缩写首现已有全称和白话。",
    "T34": "ok · 判据：L73 写程序会看到 workers=4 与 threads=8，L80 再说明 workers 是显式忙循环 goroutine 数。",
    "T35": "ok · 判据：L80 写「threads=8 是 /proc/<pid>/task 下数出来的操作系统线程数」，路径与用途同句说明。",
    "T36": "ok · 判据：L82 写「IPC（Inter-Process Communication，进程间通信）与内存开销」，L29 已说明 fd 表等资源为什么要隔离。",
    "T37": "ok · 判据：L90 写「CFS（Completely Fair Scheduler，完全公平调度器），核心字段是 vruntime」，缩写全称与机制都给了。",
    "T38": "ok · 判据：L94 写「sched_min_granularity_ns（单个任务一次至少跑多久）」，L247 的真实回显再证明该旋钮在本机不存在。",
    "T39": "ok · 判据：L94 说明照抄会直接报这个错，L249-L253 给出真实输出与 exit=1；它是「文件不存在」的信号，不是术语欠账。",
    "T40": "ok · 判据：L96 写「resched_curr() 只给当前任务贴一张 TIF_NEED_RESCHED 便签」，函数名与动作同句说明。",
    "T41": "ok · 判据：L96 定义「抢占（当前任务还没主动让位，内核决定稍后换人）」，并分贴便签与等安全点两步。",
    "T42": "ok · 判据：L98 写「SCHED_RR（轮转的实时策略）」，与 SCHED_FIFO 并列放在实时类里说明。",
    "T43": "ok · 判据：L98 写「SCHED_NORMAL（绝大多数业务进程用的策略）」，位置与用途都给了。",
    "T44": "ok · 判据：L113 写「README（README 是仓库约定的说明文件名）」，并把链接指向示例区说明页。",
    "T45": "ok · 判据：L151 写「delta 用 1,000,000ns 乘 1024 再除权重，于是 A 加 1ms、B 加 0.5ms、C 加 2ms」。",
    "T46": "ok · 判据：L152 写「sliceNs 只是固定步长，不是内核真实时间片」，同时说明换步长只会换数值。",
    "T47": "ok · 判据：L179 写「NUMA（Non-Uniform Memory Access，非一致内存访问，不同 CPU 访问不同内存的速度不一样）迁移」。",
    "T48": "ok · 判据：L179 写「补偿指给刚结束睡眠的任务补一点欠账，免得它总抢不到 CPU」，动作与目的都给了。",
    "T49": "ok · 判据：L181 有同名 H2「生产版：在 Ubuntu 24.04 上把节流跑出来」，L183 起给环境、回显、失败路径与可退。",
    "T50": "ok · 判据：L183 写「把 cpu.stat 和 pidstat 的回显摆出来」，L187 再定义 pidstat 是按进程采样上下文切换的命令。",
    "T51": "ok · 判据：L185 写「回滚（把实验改动恢复成原值）也只是把这个文件写回 max 100000」，动作、原因和命令都给了。",
    "T52": "ok · 判据：L187 写「cswch/s 是每秒自愿切换（任务自己等 IO、等锁而让出）」。",
    "T53": "ok · 判据：L187 写「nr_periods 是经历的配额周期数」，L189 又说明初值为 0、后面做差。",
    "T54": "ok · 判据：L187 写「LTS（Long-Term Support，长期支持版）」，缩写首现给了全称和白话。",
    "T55": "ok · 判据：L213 写「cgroup.procs（写进哪个 cgroup，就受哪个 cgroup 的配额约束）」，文件用途同句说明。",
    "T56": "ok · 判据：L257 写「taskset（设置进程能运行在哪些 CPU 上的命令）」，并说明编号从 0 开始。",
    "T57": "ok · 判据：L265 写「nproc（打印可用 CPU 数的命令）」，用途在同句给出。",
    "T58": "ok · 判据：L274 写「原始输出文件 sha1 为 7c93f889…（PID、时间戳和计时类数值会漂，判据不漂）」，说明它是回显文件指纹。",
    "T59": "ok · 判据：L287 是反模式表里「把 D 状态当成线程不够」这一行；D 状态定义在 L55「不可中断睡眠，等硬件回应」，表格行不是新术语。",
    "T60": "ok · 判据：L303 写「判据是 pidstat -w 的 cswch/s / nvcswch/s 与 cgroup 的 nr_throttled / nr_periods」，命令与判据同句给出。",

    "T+1": "ok · 判据：L19 写「cache（CPU 内部的高速小仓库，放最近用过的数据）」；脚本缩写正则只认大写串，漏了小写英文词。",
    "T+2": "ok · 判据：L19 用「粮票」比喻 cpu.max 给的可运行额度，L185 给出具体值 10000 100000；脚本词表没有这个中文比喻。",
    "T+3": "ok · 判据：L187 写「任务自己等 IO、等锁而让出」，说明让出是任务主动放弃 CPU；脚本过程动词表收「让渡」但漏了「让出」。",

    "S1": "有叙述（首句：「晚上 8 点，订单服务的慢请求突然变多」）",
    "S2": "有叙述（首句：「进程是资源与隔离的单位，线程是调度的单位」）",
    "S3": "有叙述（首句：“进程不是一个抽象的「程序运行中」”）",
    "S4": "有叙述（首句：“线程是什么？它是「一条能独立往前执行的序列」”）",
    "S5": "有叙述（首句：「调度就是内核在 CPU 空出来时执行的挑人规则」）",
    "S6": "有叙述（首句：「上面说的是规则，现在把它变成能跑的数字」）",
    "S7": "有叙述（首句：「规则讲完还得回答一个朴素的问题」）",
    "S8": "有叙述（首句：“下面这些坑的共同点是：把「多给任务」当成「多给 CPU」”）",
    "S9": "有叙述（首句：「把边界再说清，免得把邻近主题混进来」）",
    "S10": "有叙述（首句：「下面 8 道题考的是判断，不是背定义」）",
    "S11": "有叙述（首句：「进程还会经历几种状态，这些状态是排障时最直接的线索」）",
    "S12": "有叙述（首句：「nvcswch/s 高说明任务还想跑却被抢占」）",
    "S13": "有叙述（首句：「这两行不是笔误」）",
    "S14": "有叙述（首句：「上面说的是规则，现在把它变成能跑的数字」）",

    "C1": "删掉 L39-L45 字段表、L158-L165 手算表、L280-L287 反模式表后仍能讲通：L29-L37 与 L47-L57 已经用段落讲清资源共享与 COW，L151-L154 与 L169-L177 已把手算和回显对上，L278 与前文机制给出判断；三张表只做索引与对照。",
    "C2": "进程是一份资源和隔离的账单，线程是这份账单里真正被调度的执行序列。调度按虚拟运行时间挑欠账少的任务，权重高只是涨得慢，不等于绝对优先。线程开得超过配额时，cpu.stat 的 nr_throttled 会跟着 nr_periods 涨，继续加线程只会让排队更长。",
    "C3": "从第 1 段读到第 103 段，13 批逐批读完，没有扫过去的段落；最费劲的是 P38 抢占两步与 P61 计数器解释，已回到 L96 和 L187 对照原句确认。",
    "V": "通过",
}

lines = AUDIT.read_text(encoding="utf-8").splitlines()
qid_re = re.compile(r"^-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]")
ans_re = re.compile(r"^(\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*).*$")
cur = None
out = []
missing = set(answers)
for line in lines:
    m = qid_re.match(line)
    if m:
        cur = m.group(1)
    am = ans_re.match(line)
    if am and cur in answers:
        out.append(am.group(1) + answers[cur])
        missing.discard(cur)
    else:
        out.append(line)

if missing:
    raise SystemExit(f"未填答案：{sorted(missing)}")
AUDIT.write_text("\n".join(out) + "\n", encoding="utf-8")
print(f"已填 {len(answers)} 题 → {AUDIT}")
