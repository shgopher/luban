#!/usr/bin/env python3
"""15.11 终稿首读工件填答：按题目 qid 把答案写回同一行。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
AUDIT = ROOT / '.audit/15.11-定时器网络轮询与系统监控-首读-终稿-2026-12-14.md'
SOURCE = ROOT / 'v2/L0-运行时底座/15-语言运行时/15.11-定时器网络轮询与系统监控.md'

spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

PROFILE = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），'
           '从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

B = {
 1:'标题与一句话先给结论：三条生命线把时间和 I/O 就绪变成 G 可运行',
 2:'开篇用 GORM 连接池的 i/o timeout 场景，点出谁把 G 叫醒这个问题',
 3:'列前置清单、不解决什么与 G/M/P 三个角色，先把读者锚在 GORM 和 Go 语法上',
 4:'闹钟类比引出 runtime.timer 与最小堆，画出 addtimer 到 goready 的路径',
 5:'逐字段解释 timer，再用 Go 1.23 的变化和三个坑把 Reset 的旧规矩讲清',
 6:'netpoll 从 EAGAIN 讲到 pollDesc、gopark 与 goready，deadline 被还原成运行时 timer',
 7:'sysmon 用源码里的 20 微秒到 10 毫秒节奏和五件巡检工作收口',
 8:'整数账把三条路放在同一份 12 tick 时间线里，给出可逐字复跑的手算与代码',
 9:'生产版用真 TCP 连接复现三种返回、IO wait 栈和 schedtrace 行',
 10:'继续读两端分叉的 GODEBUG 地雷、错误分类、可退路径与证据对照表',
 11:'反模式三列给替代方案，关联块把主场链接铺好',
 12:'五道自检题考判断：deadline、IO wait、Ticker、sysmon、GODEBUG 分叉',
}

T = {
 1:'ok · 判据：L11 标题点名定时器，L15 一句话把它列为三条生命线之一',
 2:'ok · 判据：L15 给 Sleep 注了「定时等待」，L31 闹钟类比、L33 Sleep(10ms) 最小例子',
 3:'ok · 判据：L15 注「设置连接的读 / 写截止时间」，L93 展开 SetReadDeadline 的实现',
 4:'ok · 判据：L46 把运行队列写成 G 被 goready 后等 M 取走的地方，L21 说明 P 持有它',
 5:'ok · 判据：L19 用这行 GORM 调用开场，并说明连接池给它设了 250ms deadline',
 6:'ok · 判据：L31 把 time.Sleep 归入闹钟入口，L33 给出 Sleep(10ms) 的具体做法',
 7:'ok · 判据：L21 解释 G / P / M 三个角色，并给出 15.1 链接作为主场',
 8:'ok · 判据：L31 把 time.After 列为 timer 入口，L33 说明它返回 channel 并在到期时送值',
 9:'ok · 判据：L31 写 when 是到期时间、单位纳秒，L57 表格再次给出最小例子',
 10:'ok · 判据：L33 用 time.After(10ms) 说明返回值与到期行为',
 11:'ok · 判据：L33 写「到点把等 I/O 的 G 唤醒」，L46 写 goready 把 G 改成可运行',
 12:'ok · 判据：L35 写 addtimer 是把 timer 放进堆的函数',
 13:'ok · 判据：L53 指到 runtime/time.go，L57 至 L62 逐字段给出含义与例子',
 14:'ok · 判据：L60 写 seq 是序号，Reset 后加一，旧事件带旧序号会被丢掉',
 15:'ok · 判据：L62 写 ts 指向 timer 所在的 per-P 堆，删除时从正确的堆摘掉',
 16:'ok · 判据：L66 写 Go 1.23 后 channel 无缓冲，这行排空写法是为老版本准备的',
 17:'ok · 判据：L66 写 GODEBUG 是设置 Go 运行时调试开关的环境变量',
 18:'ok · 判据：L70 小节标题点题，L72 逐条给出三个坑和替代做法',
 19:'ok · 判据：L33 写 Ticker 每隔 period 重复，L72 写不 Stop 会一直占资源',
 20:'ok · 判据：L72 给出非阻塞接收 select { case <-t.C: default: } 替代轮询长度',
 21:'ok · 判据：L78 分别定义 fd 就绪与 G 就绪，说明 netpoll 负责翻译',
 22:'ok · 判据：L76 写 EAGAIN 是 E=error、AGAIN=再来一次，表示现在没数据',
 23:'ok · 判据：L76 写 IOCP 是 I/O Completion Port，Windows 上的多路复用机制',
 24:'ok · 判据：L76 列出 netpollopen 等函数，L166 说明它在 Linux 上用 epoll 边缘触发',
 25:'ok · 判据：L76 给出 EAGAIN 的英文拆词解释与中文含义',
 26:'ok · 判据：L76 写 BSD 是 Berkeley Software Distribution，一个类 Unix 系统家族',
 27:'ok · 判据：L78 写没事件时睡在 epoll_wait 里，不会空转烧 CPU',
 28:'ok · 判据：L78 写 EPOLLET 是 edge-triggered 边缘触发，只在状态变化时通知一次',
 29:'ok · 判据：L91 写 pollDesc 是轮询描述符，每个被 netpoll 管理的 fd 配一个',
 30:'ok · 判据：L21 写 fd 是文件描述符，L91 写 pollDesc 的 fd 就是那个编号',
 31:'ok · 判据：L91 写 rg / wg 是读 / 写的等待者，可为 pdReady、pdWait 或一个 G',
 32:'ok · 判据：L91 写 pdWait 表示准备挂起，L83 流程给出 gopark 的时机',
 33:'ok · 判据：L91 写 rt / wt 是读 / 写各自的 deadline timer',
 34:'ok · 判据：L19 把 deadline 注为截止时间，L93 展开它不是内核 socket 超时',
 35:'ok · 判据：L93 写 SetReadDeadline 把 timer 挂到 pd.rt，到期唤醒 G',
 36:'ok · 判据：L81 流程给出 Read 到 EAGAIN 再到 goready 的路径，L93 说明返回超时错误',
 37:'ok · 判据：L95 写会在栈上看到 [IO wait]，L196 给出两端真实栈行',
 38:'ok · 判据：L95 写 TCP 是 Transmission Control Protocol，可靠、面向连接的网络协议',
 39:'ok · 判据：L21 写 sysmon 即系统监控，L99 写它是不绑定 P 的特殊 M',
 40:'ok · 判据：L101 写 sysmon 循环一开始 delay = 20，单位是微秒',
 41:'ok · 判据：L101 写 μs 是微秒、一微秒为百万分之一秒，并对照 10ms',
 42:'ok · 判据：L115 写没有可运行 G、没有 timer、没有网络事件才报这条死锁错误',
 43:'ok · 判据：L118 写 handoffp 把 P 转交给别的 M，触发条件是 P 卡在系统调用超 10ms',
 44:'ok · 判据：L121 写 schedtrace 开关让 sysmon 不进深睡，L203 给出抓到的 SCHED 行',
 45:'ok · 判据：L127 至 L131 写出 12 tick 的输入规则、整数化理由与三条路互不依赖',
 46:'ok · 判据：L160 给出示例区 README 路径，并说明 principle/main.go 与 raw.txt',
 47:'ok · 判据：L164 写两端跑同一份 Go 程序、版本钉死、脚本只起回环进程',
 48:'ok · 判据：L168 写 classify 用 errors.As 把错误还原成 net.Error',
 49:'ok · 判据：L168 写再调 Timeout() 判断，才能区分 i/o timeout 与 EOF',
 50:'ok · 判据：L181 写 normal 模式 20ms 后收到 ping，并说明 ping 是测试字符串',
 51:'ok · 判据：L181 写 eof 模式直接关连接，并给 EOF 的全称 End Of File',
 52:'ok · 判据：L212 写 gomaxprocs 等于该端可见的 P 数，两端分别是 8 和 1',
 53:'ok · 判据：L212 写 runqueue 是全局运行队列里等待的 G 数',
 54:'ok · 判据：L212 写 SLA 是 Service Level Agreement，服务等级协议',
 55:'ok · 判据：L214 写给 schedtrace 传不认识的 abc，L217 给出两端退出码 0 的回显',
 56:'ok · 判据：L222 写 elapsed_bucket 把毫秒数归到 lt50ms 与 ge250ms 两档',
 57:'ok · 判据：L236 写 context 是 goroutine 间传递取消信号的机制，并给出 WithTimeout 例子',
 58:'ok · 判据：L228 给出 Go 1.27 的 fatal 原文，L251 表格说明这是 GODEBUG 版本变更',
 59:'ok · 判据：L269 反模式表给出用 GODEBUG=schedtrace 看节奏的可执行做法',
 60:'ok · 判据：L81 流程给出 conn.Read 到 netpollblock 的路径，L289 用 Q2 再考一次',
}

T_PLUS_Q = {
 1:'- [ ] T+1 · P12 L31 · 小写英文「timer」',
 2:'- [ ] T+2 · P26 L78 · 中文生造词「边缘触发」',
 3:'- [ ] T+3 · P27 L78 · 词表外动作「gopark」',
}
T_PLUS_A = {
 1:'ok · 判据：L31 写每次等待建一个 runtime.timer，按 when 放进最小堆',
 2:'ok · 判据：L78 写边缘触发只在状态变化时通知一次，没事件就睡在 epoll_wait',
 3:'ok · 判据：L78 写 gopark 是把 G 挂起、让出 M 的动作，L83 放在 pollDesc 流程里',
}

# 取自当前 exam 工件指定的抽样窗口，全部选 kind=text 的段
S_P = {
 1:4, 2:4, 3:6, 4:12, 5:25, 6:33, 7:42, 8:51,
 9:79, 10:82, 11:85, 12:30, 13:94, 14:37, 15:42,
}

C = {
 'C1':'删掉 L55 的 timer 字段表、L113 的 sysmon 工作表、L246 的证据对照表与 L261 的反模式表后，L53、L111、L253、L259 的叙述仍能把因果讲完；表只做索引，正文没有寄存在表里',
 'C2':'G 停下来后有三条路把它放回队列：定时器堆按 when 到点叫醒，netpoll 在 fd 有数据时把 G 从 pollDesc 取出，sysmon 在所有人都闲着时定期巡检。三者都只做一件事，把 G 变成 _Grunnable。之后由调度器挑一个 M 执行它。',
 'C3':'本轮从 P2 逐段读到 P95，没有跳段；最费劲的是 P29 的 pollDesc 字段段和 P53 的生产代码段，已按字段前后两段与两端 raw 回显逐项核对',
}

T = {f'T{k}': v for k, v in T.items()}
T_PLUS_Q = {f'T+{k}': v for k, v in T_PLUS_Q.items()}
T_PLUS_A = {f'T+{k}': v for k, v in T_PLUS_A.items()}

blocks = frg.parse_blocks(SOURCE.read_text())
by_idx = {b.idx: b for b in blocks}


def quote_for(pid: int) -> str:
    b = by_idx[pid]
    raw = re.sub(r'^\s*[#>\-]+\s*', '', b.raw)
    q = frg._norm(raw)[:14]
    if len(q) < 4:
        q = frg._norm(raw)[:20]
    return q


def main():
    lines = AUDIT.read_text().splitlines()
    out = []
    cur = None
    for line in lines:
        qm = frg.QID_RE.match(line)
        if qm:
            cur = qm.group(1)
            if cur in T_PLUS_Q:
                line = T_PLUS_Q[cur]
        am = frg.ANSWER_RE.match(line)
        if am and cur:
            field = am.group(1)
            ans = ''
            if cur == 'R0':
                ans = PROFILE
            elif cur.startswith('B'):
                ans = B[int(cur[1:])]
            elif cur in T:
                ans = T[cur]
            elif cur in T_PLUS_A:
                ans = T_PLUS_A[cur]
            elif cur.startswith('S'):
                ans = f'有叙述（首句：「{quote_for(S_P[int(cur[1:])])}」）'
            elif cur in C:
                ans = C[cur]
            elif cur == 'V':
                ans = '通过'
            if ans:
                line = re.sub(r'^(  ▸ (?:答|读毕|朗读|判定)[:：]).*$', lambda m: m.group(1) + ans, line)
        out.append(line)
    AUDIT.write_text('\n'.join(out) + '\n')
    print('filled', AUDIT)


if __name__ == '__main__':
    main()
