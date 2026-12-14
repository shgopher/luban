#!/usr/bin/env python3
"""填写 21.9 首读工件：按题号原位替换答案；写盘前用 prefix_match 预校验每条 S 首句。"""
import importlib.util, sys, re
from pathlib import Path

AUD = Path('.audit/21.9-ZAB-首读-终稿-2026-12-13.md')
SRC = Path('v2/L1-分布式原理/21-共识与选主/21.9-ZAB.md')

spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec); sys.modules['frg'] = frg; spec.loader.exec_module(frg)

R0 = 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。'

B = {
 1:'标题、一句话与开场事故：切主后已成功的写丢失、未成功的写却出现，随后给出前置与边界。',
 2:'全序广播与崩溃恢复的白话定义、三节点定序账，以及 ZAB 为 ZooKeeper 语义定制的定位与需求表导语。',
 3:'Paxos 与 ZAB 的需求对比表、🔑定位，进入 zxid 节：一个编号干三件事的定义与 64 位结构。',
 4:'zxid 三用途、场景 A 分段/整体比较回显、单调性结论，以及三角色表与 observer 扩展读的解释。',
 5:'恢复阶段总起、三阶段流程图、Discovery/Synchronization/Broadcast 逐段解释与顺序不可交换的理由。',
 6:'换主手算账、阶段对照表、广播节标题与两阶段时序、事务日志定义、2PC 差异表导语。',
 7:'2PC 差异表、COMMIT 前崩溃的细节、四条保证的标题与表、前缀性质与本地读需 sync 的一致性说明。',
 8:'三分支导语、DIFF/TRUNC/SNAP 表与图、快照定义、与 Raft 的等价关系、场景 C 回显与机制差异标题。',
 9:'ZAB 与 Raft 对比表、一句话记法，进入原理版：四笔账的说明、程序范围与核心代码。',
10:'原理版实测回显说明、场景 A-D 的真实输出，以及逐场景解读与"程序是证据不是讲解"的收尾。',
11:'生产版导语、启动脚本与配置、配置逐项理由、不硬拆内部消息的说明，以及场景 1 稳态写后读回显。',
12:'场景 2 切主后旧键保留与 epoch 抬升、场景 3 失去多数派拒绝写与 EndOfStreamException、场景 4 重启可退。',
13:'场景 5 只读核对回显、两层对账与场景信号表、反模式标题与三列导语。',
14:'关联索引导语与前置/并列/下游链接、自检导语、Q1/Q2 题干及答案（zxid 高位与 Discovery）。',
15:'Q3/Q4/Q5 的题干与答案：未提交后缀用 TRUNC、读需 sync、ZAB TRUNC 与 Raft 冲突删除之别。',
}

T = {
 1:'ok · 判据：L11 标题点名全序广播；L29 定义「全序广播（total order broadcast，把每条消息按同一个全局顺序送到所有节点的一种通信原语）」。',
 2:'ok · 判据：L103 标题「恢复阶段：Discovery 与 Synchronization 为什么不能跳」；L105 写「ZAB 把一次 leader 更替拆成两段只在选主后执行一次的阶段」。',
 3:'ok · 判据：L275 生产版写「ZooKeeper 3.9.x（一个用 ZAB 做共识的分布式协调服务，Kafka 曾用它存元数据）」，给出名词解释。',
 4:'ok · 判据：L17 标题「开场：切主之后，刚返回成功的写不见了」；L19 给具体切主事故，是场景而非定义堆叠。',
 5:'ok · 判据：L19 出现键名 `/app/timeout=30` 并说明写入返回成功、新主读到旧值 20，读者能懂这是配置键路径。',
 6:'ok · 判据：L19 写「另一条从没返回成功的写入 `/app/flag=on`，却在新主的日志里出现了」，路径自解释。',
 7:'ok · 判据：L21 写「你用 GORM 写单库时，db.Save(&cfg) 落到一台数据库进程，这台进程自己负责落盘」，用读者已有锚点搭桥。',
 8:'ok · 判据：L23 把 RPC 列为「不用会」的框架之一，并承诺文中首现术语都会先解释；正文未直接使用 RPC 概念。',
 9:'ok · 判据：L23 写「follower（跟随者，被动接收日志的节点）」，名词首现给中文名与一句定义。',
10:'ok · 判据：L25 给出 [22.2 FLP 不可能性] 链接并说明本节点不重复证明共识可能性，FLP 是链接标题里的缩写。',
11:'ok · 判据：L27 标题「ZAB 是什么：全序广播加上崩溃恢复」，L29-L31 用两个词拆开解释。',
12:'ok · 判据：L33「把全序这件事画成一行账」，此处「行」是量词（一行账），不是数据库的「行/记录」。',
13:'ok · 判据：L47「下面这张表把需求与做法压成索引」，此处「索引」指速查表，正文已用段落讲清因果。',
14:'ok · 判据：L52 表格写「恢复阶段显式 TRUNC（截断未提交后缀）或 DIFF（补齐）」，TRUNC 首现给了中文动作。',
15:'ok · 判据：L56 标题「zxid：一个编号，干三件事」；L58 写「得先给每条事务编号」。',
16:'ok · 判据：L58「ZooKeeper Transaction ID」里的 ns 是英文单词 Transaction 的尾部，不是独立记号或术语。',
17:'ok · 判据：L71 写「0x 是十六进制前缀，读作十六进制；0x00000005 就是十进制的 5」。',
18:'ok · 判据：L71-L73 举「第 6 任的第 0 条事务 0x00000006_00000000 一定大于第 5 任的第 999 条」的具体对照。',
19:'ok · 判据：L77 写「follower 上报自己的 lastZxid（本地最后一条事务的编号）」，首现给中文解释。',
20:'ok · 判据：L91 标题「三个角色，一个编号」；L93 写「区分它们的关键只有两条：参不参与投票、接不接写请求」。',
21:'ok · 判据：L117 写「收集各自的 acceptedEpoch（已接受的最高任期号）与 lastZxid」，首现给中文解释。',
22:'ok · 判据：L117 列出消息序列「FOLLOWERINFO → NEWEPOCH → ACKEPOCH」，并说明这是 Discovery 阶段的通信消息名。',
23:'ok · 判据：L117 消息序列含 NEWEPOCH；L119 解释「提出一个比所有人都大的新 epoch」，即该消息用途。',
24:'ok · 判据：L119 写「leader 发 NEWLEADER 并收到 UPTODATE，新 epoch 才正式生效」，给出消息作用。',
25:'ok · 判据：L119 写「落后的补（DIFF）」，首现给中文动作；L195 表再列为「补发缺失的事务」。',
26:'ok · 判据：L119 写「差太远的直接发快照（SNAP）」，首现给中文动作。',
27:'ok · 判据：L119 写「收到 UPTODATE，新 epoch 才正式生效」，给出该确认消息的含义。',
28:'ok · 判据：L121 列「PROPOSE / ACK / COMMIT」；L147 时序图写「follower: 写本地事务日志 → ACK(zxid)」。',
29:'ok · 判据：L150 时序图写「leader: 收到多数派 ACK → 发 COMMIT(zxid)（并本地提交）」，给出提交点。',
30:'ok · 判据：L149 时序图写「follower: 写本地事务日志 → ACK(zxid)」，L141 写「多数派落盘 ACK」，给出 ACK 是确认收到的响应。',
31:'ok · 判据：L117 分别解释 acceptedEpoch（已接受的最高任期号）与 lastZxid（本地最后一条事务编号）；L139 表复用。',
32:'ok · 判据：L117 消息序列含 NEWEPOCH，L119 解释其提出新 epoch 的用途。',
33:'ok · 判据：L140 表写「多数派没确认 → 新 epoch 不生效，回退重试」，给出重试的触发条件与动作。',
34:'ok · 判据：L143 标题「广播：两阶段提交，但没有回滚」；L145 写「一条写请求怎么走完」，是本节的场景问题。',
35:'ok · 判据：L143 标题点名「没有回滚」；L149 写「它的名字里有两阶段，却没有 2PC 的回滚能力」并展开差异。',
36:'ok · 判据：L155 写「你用 GORM 时一次 db.Save 的数据落盘由数据库负责」，用已有锚点解释落盘责任。',
37:'ok · 判据：L155 写「节点重启后靠回放它来重建状态」，重建即恢复出有状态的数据，给出动作对象。',
38:'ok · 判据：L169 写「ZAB 给出四条保证，逐条看它的工程含义」，标题概念在首段展开。',
39:'ok · 判据：L174 表写「所有副本 apply 的顺序一致」，此处的副本指各节点保存的同一份日志。',
40:'ok · 判据：L58 写 zxid「拆成两半看：高 32 位是 epoch、低 32 位是 counter」；L61-L62 结构图给具体数值 0x00000005_00000003。',
41:'ok · 判据：L182 标题「恢复时的三条分支：DIFF、TRUNC 与 SNAP」；L184 写「逐一对齐，只可能出现三种情况」。',
42:'ok · 判据：L196 写「这三条分支与 Raft 的 nextIndex 回退加 InstallSnapshot 是同一个问题的两种表达」，给出等价关系。',
43:'ok · 判据：L205 标题「与 Raft 的机制差异」；L207 写「差别在把恢复这件事放在哪里」。',
44:'ok · 判据：L211 表写「(term, index)，index 在 term 内连续」，与左侧 zxid 对照。',
45:'ok · 判据：L212 表写「同步靠 AppendEntries 回退」，此处是客场引用，主场见 21.6。',
46:'ok · 判据：L215 把「租约」列为 Raft 读一致性的方案之一（ReadIndex / 租约 / follower 读），主场见 21.12。',
47:'ok · 判据：L225 写「完整源码在 tools/examples/21.9-zab/principle/main.go，go run . 一条命令可跑」。',
48:'ok · 判据：L273 标题「生产版：用真实 ZooKeeper 观察 zxid 与选主」；L275 说明用真实组件观察选主结果。',
49:'ok · 判据：L275 写「镜像钉死为 zookeeper:3.9.3」，L261 已解释 ZooKeeper 是什么。',
50:'ok · 判据：L286 写「ZOO_SERVERS 列出全部三台的地址与端口，2888 是写同步端口、3888 是选举端口、2181 是对客户端端口」。',
51:'ok · 判据：L288 写「zkServer.sh status 报告谁是 leader」，给出该命令用途。',
52:'ok · 判据：L305 写「cZxid（节点创建时的 zxid）是 0x300000006」。',
53:'ok · 判据：L305 写「mZxid（最后一次修改的 zxid）是 0x300000007」。',
54:'ok · 判据：L305 写「高位 0x3 是当前 epoch、低位从 6 增到 7」，给出具体数值例子。',
55:'ok · 判据：L321 写「/app 仍是 v3 之前写入的 v2」，该键在 L19 开场已作为配置键出现。',
56:'ok · 判据：L321 写「/app 仍是 v3 之前写入的 v2」，v3 是 L319 场景 2 set 的新值。',
57:'ok · 判据：L323 写「试写 /blocked」并说明失去多数派拒绝写入，路径自解释。',
58:'ok · 判据：L334 写「EndOfStreamException（客户端读到流末尾、服务端主动关闭了连接的报错，常伴随 Connection loss）」。',
59:'ok · 判据：L360 写「每项在 raw/ 下的原始回显都有对应记录」，README 也说明 raw/ 存本机与远程回显。',
60:'ok · 判据：L379 反模式表写「按网络抖动分布设 sessionTimeout，客户端做重连与重建」，给出该参数处置。',
}

TP = {
 'T+1':('P93 L99 · 小写英文「observer」','ok · 判据：L99 角色表写「observer（观察者）｜否（不投票）｜转发给 leader｜只同步日志、用来扩展读与跨机房」，L101 再解释它只扩读不投票。'),
 'T+2':('P94 L323 · 中文生造词「脑裂」','ok · 判据：L323 写「脑裂（同一集群出现两个都以为自己是主、同时对外服务的状态）」，首现给定义。'),
 'T+3':('P48 L155 · 小写英文「apply」','ok · 判据：L155 写「apply（应用）指把已提交的事务按顺序交给状态机执行、对外真正生效」。'),
}

# S 题首句：都取自脚本指定窗口内某段的真实开头，去引号，待 prefix_match 预校验。
SQ = {
 1:'一次真实的评审事故是这样的',
 2:'ZAB 是给 ZooKeeper 定制的',
 3:'一次真实的评审事故是这样的',
 4:'先把两个词拆开',
 5:'得先给每条事务编号',
 6:'ZAB 里节点分三种角色',
 7:'开场那次事故的根子就在恢复阶段',
 8:'恢复完成进入 Broadcast 阶段后',
 9:'协议讲完机制，要回答',
10:'回到 Synchronization 阶段那句',
11:'ZAB 和 Raft 都解决',
12:'前面几节的手算需要有个能对号入座的地方',
13:'上线还要面对容器重启',
14:'上面各节提到的做法',
15:'前面几处链接只给了名字和用途',
16:'下面五题都考判断',
17:'第一段 Discovery',
18:'Q5 同样解决',
19:'第二段 Synchronization',
20:'这里的事务日志',
}

C1 = '删掉需求对比表（L49-54）、三角色表（L95-99）、三阶段表（L137-141）、2PC 差异表（L159-163）、四条保证表（L171-176）、三分支表（L186-190）、Raft 差异表（L209-215）、场景信号表（L362-366）和反模式表（L372-379）后，L29-L31、L93、L105-L123、L145-L165、L169-L180、L184-L196、L207-L217、L360、L370 仍能单独讲通因果；没有任何一段解释寄生在表里。'
C2 = '第一句：ZAB 是给 ZooKeeper 用的协议，它给每条写分配一个叫 zxid 的编号（高位是第几任主、低位是这一任第几条），靠这个编号让所有机器按同一顺序处理写。第二句：主节点换了之后，新主必须先收集大家的最新编号、把自己的日志和别人对齐（DIFF 补、TRUNC 截、SNAP 发快照），才敢继续广播。第三句：原理版用纯 Go 把编号比较和三种恢复分支跑成数字，生产版用真 ZooKeeper 三节点证明切主后旧写不丢、丢了多数派就拒写、重启后能恢复。'
C3 = '本轮从 P2 标题一路读到 P119 末题答案，共 118 个可读段；最费劲的是 P38-P40 三段（acceptedEpoch、NEWEPOCH、NEWLEADER、UPTODATE、DIFF、SNAP、ACK、COMMIT 八个词挤在一起），我把这三段逐字对着三阶段流程图读完、确认每段各自对应一个阶段才判 ok；没有扫过去的段落。'
V = '通过'

# ---------- 预校验 S 首句 ----------
blocks = frg.parse_blocks(SRC.read_text(encoding='utf-8'))
by_idx = {b.idx: b for b in blocks}
# 工件里题目行的 P 窗口
qtext = AUD.read_text(encoding='utf-8')
qwin = {}
for line in qtext.splitlines():
    m = re.match(r'-\s*\[[ xX]\]\s*(S\d+)\s*·\s*P(\d+)(?:-P(\d+))?', line)
    if m:
        qwin[m.group(1)] = (int(m.group(2)), int(m.group(3) or m.group(2)))
bad = []
for k, q in SQ.items():
    lo, hi = qwin[f'S{k}']
    ok = any(frg.prefix_match(q, by_idx[i].raw) for i in range(lo, hi + 1) if i in by_idx)
    if not ok:
        bad.append((k, f'S{k} P{lo}-P{hi}', q))
if bad:
    print('S 首句预校验失败：')
    for k, w, q in bad:
        print(' ', k, w, '「'+q+'」')
        lo, hi = qwin[f'S{k}']
        for i in range(lo, hi+1):
            if i in by_idx:
                print('     P%d 开头:'%i, ' '.join(by_idx[i].raw.splitlines())[:70])
    sys.exit(1)
print('S 首句预校验：全部', len(SQ), '条通过')

# ---------- 写入 ----------
lines = qtext.splitlines()
qidx = {}
for i, l in enumerate(lines):
    m = re.match(r'-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?', l)
    if m:
        qidx[m.group(1)] = i

def set_answer(qid, value, field=None):
    i = qidx[qid]
    for j in range(i + 1, min(i + 5, len(lines))):
        m = re.match(r'^(\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*).*$', lines[j])
        if m:
            prefix = m.group(1)
            if field:
                prefix = re.sub(r'(▸\s*)[^:：]+', r'\1' + field, prefix)
            lines[j] = prefix + value
            return
    raise RuntimeError('no answer line for ' + qid)

set_answer('R0', R0)
for i, v in B.items(): set_answer(f'B{i}', v, '读毕')
for i, v in T.items(): set_answer(f'T{i}', v)
for qid, (newq, ans) in TP.items():
    i = qidx[qid]
    lines[i] = re.sub(r'P__ L__[^\n]*', newq, lines[i])
    set_answer(qid, ans)
for i, q in SQ.items(): set_answer(f'S{i}', f'有叙述（首句：「{q}」）', '朗读')
set_answer('C1', C1); set_answer('C2', C2); set_answer('C3', C3)
set_answer('V', V, '判定')

AUD.write_text('\n'.join(lines) + '\n', encoding='utf-8')
print('filled', AUD)
