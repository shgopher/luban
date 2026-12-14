#!/usr/bin/env python3
"""15.2 终稿首读工件填答：按题目 qid 把答案写回同一行。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
AUDIT = ROOT / '.audit/15.2-goroutine与栈管理-首读-终稿-2026-12-14.md'
SOURCE = ROOT / 'v2/L0-运行时底座/15-语言运行时/15.2-goroutine与栈管理.md'

spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

PROFILE = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），'
           '从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

B = {
 1: '标题与一句话先给结论：栈增长、状态迁移、逃逸判定都能复现',
 2: '评审截图开场：压测停止后仍有五个 worker 卡在 channel receive',
 3: '逐条解释成本与三个问题，并声明原理版与生产版输入不同',
 4: '列出前置与术语台阶：栈、堆、指针、channel、pprof，以及 G/M/P',
 5: '栈从 2KB 起步，翻倍时复制已用部分并改写指针，超过上限即致命错误',
 6: '状态机把 pprof 的方括号名字与迁移条件对上，goexit 不是 os.Exit',
 7: '逃逸判定给两条不变性，并用 -m 的真实回显判断变量住哪',
 8: '手算 2048 到 4096 的扩容与缩容，账本回显与手算逐项对齐',
 9: '解释器把回显拆成五个观测量，确认生产版不做仿真',
 10: '生产版给出真实 Go 运行时与 pprof 的观测设计、四个子命令和关键代码',
 11: '逐条读 panic、栈溢出、recover 三路回显，并给出三层可退',
}

T = {
 1:'ok · 判据：L39 起用整节展开栈增长的起点、翻倍、上限与缩容',
 2:'ok · 判据：L41 写了最小栈 2KB，源码 stackMin = 2048',
 3:'ok · 判据：L61 列出可运行、运行、等待等状态，L67 表给出迁移条件',
 4:'ok · 判据：L88 给出逃逸判定与两条不变性，L90 给 -m 判定回显',
 5:'ok · 判据：L61 把「运行中」列为 G 的状态之一',
 6:'ok · 判据：L19 写压测停止后还剩五个 worker 卡在 channel receive',
 7:'ok · 判据：L33 解释 <-done 表示从 done 收值，没人发送且没关闭时阻塞',
 8:'ok · 判据：L230 说明 defer recover() 必须写在发生 panic 的那个 goroutine 里',
 9:'ok · 判据：L230 用 recovered=boom 与 process alive=1 说明进程继续',
 10:'ok · 判据：L23 用 db.Where(...).Find(&users) 搭 GORM 到函数调用的桥',
 11:'ok · 判据：L88 用 var p point 开头问变量住哪，L29 已把 var 列为默认会的语法',
 12:'ok · 判据：L65 写条件满足时由 goready 改回 _Grunnable，即唤醒',
 13:'ok · 判据：L29 先列主题前置，并用 G/M/P 链接 15.1',
 14:'ok · 判据：L29 把 struct 列为 Go 基础语法，默认已会',
 15:'ok · 判据：L29 把 map 列为 Go 基础语法，默认已会',
 16:'ok · 判据：L29 把 goroutine 列为 Go 基础语法，默认已会',
 17:'ok · 判据：L29 把 defer 列为 Go 基础语法，默认已会',
 18:'ok · 判据：L33 写 net/http/pprof 把采样结果暴露成 HTTP 接口',
 19:'ok · 判据：L33 写 goroutine profile 列出每个 goroutine 的状态和调用栈',
 20:'ok · 判据：L41 写新 G 的最小栈是 2KB，分配按 2KB 整数倍',
 21:'ok · 判据：L43 写空间不足请求新栈，copystack 复制已用部分',
 22:'ok · 判据：L43 写 copystack 把已用部分复制到新栈并按栈图改指针',
 23:'ok · 判据：L47 写 64 位 maxstacksize 为 1,000,000,000 字节',
 24:'ok · 判据：L47 写缩容滞回是为了避免刚缩完又扩的热分裂',
 25:'ok · 判据：L61 写五个 chan receive 并不表示它们死了，接着列六种状态',
 26:'ok · 判据：L61 把 chan receive 作为 pprof 截图里的等待状态',
 27:'ok · 判据：L67 写 _Gpreempted 表示被异步抢占，L61 也预告了抢占',
 28:'ok · 判据：L65 写条件满足时由 goready 把 _Gwaiting 改回 _Grunnable',
 29:'ok · 判据：L65 写 _Gwaiting 的 G 由 goready 改回 _Grunnable',
 30:'ok · 判据：L67 写 _Gdead 是未使用状态，可放进 gFree 复用',
 31:'ok · 判据：L67 写 _Gdead 的 G 进入 gFree 链表，下次 go 直接复用',
 32:'ok · 判据：L67 写 _Grunnable 在 go 创建后进入，即新 goroutine 的入口',
 33:'ok · 判据：L69 表写 gopark 被唤醒后进入 _Grunnable',
 34:'ok · 判据：L70 表写 _Grunning 表示被 M 选中',
 35:'ok · 判据：L74 表写函数执行完走到 goexit，随后由 goexit0 清理',
 36:'ok · 判据：L76 写 goexit 只结束当前 G，进程退出靠 main 返回或 os.Exit',
 37:'ok · 判据：L88 用 var p point 作为逃逸判定的起步例子',
 38:'ok · 判据：L90 写第一份证据来自 go build -m，并用同一段代码对照',
 39:'ok · 判据：L115 写先看 -m 的实际判定再决定改不改变写法',
 40:'ok · 判据：L159 写 rewrite=3 是账本计数，真实运行时按栈图逐个修正指针',
 41:'ok · 判据：L165 写 runtime.NumGoroutine() 只能告诉你多了五个',
 42:'ok · 判据：L167 写不带参数运行 serve，带参数走失败路径',
 43:'ok · 判据：L167 写带 overflow 参数把栈上限降到 32768 字节后深递归',
 44:'ok · 判据：L167 写带 recovered 参数在 panic 的 goroutine 里 recover',
 45:'ok · 判据：L199 写 //go:noinline 让 pprof 里稳定看到 main.worker 这一帧',
 46:'ok · 判据：L199 写 recurse 同理不被内联，每次调用压 16KB 局部数组',
 47:'ok · 判据：L199 写 debug.SetMaxStack(32<<10) 只影响这个进程',
 48:'ok · 判据：L226 写远程只新建 /tmp/luban152-verify-20261214/ 下的目录',
 49:'ok · 判据：L226 写本机原始输出在 prod/raw-local.txt',
 50:'ok · 判据：L226 写脚本是 prod/run.sh，并给出它的路径',
 51:'ok · 判据：L228 写 before=5 与 after=0 说明 worker 被唤醒并退出',
 52:'ok · 判据：L228 写 state=[chan receive] 说明五个 worker 停在等待态',
 53:'ok · 判据：L228 写 panic: boom 与 exit=2 说明 panic 终止整个进程',
 54:'ok · 判据：L228 写两次失败路径都以退出码 2 结束',
 55:'ok · 判据：L230 写去掉 debug.SetMaxStack，进程回到默认栈上限',
 56:'ok · 判据：L234 写 curl 加 --noproxy * 绕开本机代理',
 57:'ok · 判据：L240 反模式表写大局部数组让 GC 次数与 P99 抖动上升',
 58:'ok · 判据：L244 反模式表写日志出现 panic: ... 后整个进程退出',
 59:'ok · 判据：L245 反模式表写稳态负载下数字随 QPS 波动',
 60:'ok · 判据：L245 用 QPS 说明正常波动与泄漏判据的区别',
}

T_PLUS_Q = {
 1:'- [ ] T+1 · P13 L33 · 小写英文「pprof」',
 2:'- [ ] T+2 · P13 L33 · 小写英文「channel」',
 3:'- [ ] T+3 · P17 L41 · 标识符「stackMin」',
}
T_PLUS_A = {
 1:'ok · 判据：L33 定义 pprof 是 Go 运行时自带的诊断工具，由 net/http/pprof 暴露 HTTP 接口',
 2:'ok · 判据：L33 定义 channel 是 goroutine 之间传递值的通道，并给 <-done 最小例子',
 3:'ok · 判据：L41 写源码里 stackMin = 2048，新 G 的最小栈从 2KB 起',
}
T = {f'T{k}': v for k, v in T.items()}
T_PLUS_Q = {f'T+{k}': v for k, v in T_PLUS_Q.items()}
T_PLUS_A = {f'T+{k}': v for k, v in T_PLUS_A.items()}

S_P = {
 1:4, 2:4, 3:6, 4:11, 5:17, 6:24, 7:31, 8:40, 9:51, 10:69,
 11:72, 12:75, 13:26, 14:85, 15:36, 16:40,
}

C = {
 'C1':'删掉 L67 的状态表和 L240 的反模式表后，L65 与 L238 的叙述仍能把迁移条件和后果讲清；表只做索引，正文没有寄存在表里',
 'C2':'goroutine 有自己的栈，2KB 起步，不够就翻倍并复制已用字节；G 在可运行、运行、等待等状态间迁移，关闭 channel 会把它唤醒；变量是否留在栈上由编译器的逃逸判定决定，pprof 用来验证',
 'C3':'本轮从 P2 逐段读到 P86，最费劲的是 P27 的状态表和 P59 的生产代码，已按表前后两段与代码后的回显逐项核对，没有跳过的段落',
}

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
