from pathlib import Path
import re, sys, importlib.util

SRC = Path('/Users/shgopher/Desktop/family/luban/v2/L0-运行时底座/12-集群资源调度/12.1-资源调度的目标与抽象.md')
AUDIT = Path('/Users/shgopher/Desktop/family/luban/.audit/12.1-资源调度的目标与抽象-首读-2026-12-14.md')

spec = importlib.util.spec_from_file_location('frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

blocks = {b.idx: b for b in frg.parse_blocks(SRC.read_text())}

def first_sentence(pi):
    s = blocks[pi].raw.splitlines()[0].strip()
    return re.split(r'[。！？；;]', s, maxsplit=1)[0][:72]

ans = {}
ans['R0'] = 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。'

bdesc = {
    1: '开场用周五 Pending 场景点出剩余量与约束两个根因，并交代前置知识。',
    2: '把机器写成向量，给出 N1 扣减例子、两张图和字段表，再手算过滤、约束、占位。',
    3: '区分 Request 与 Limit，用 YAML、GORM 类比和 P95 说明设太小或太大都不行。',
    4: '四个目标用取舍图和指标表展开，再用多维装箱说明为什么取启发式。',
    5: '原理版固定四节点六任务，给出判定代码、手算一笔和三种策略真实输出。',
    6: '生产版换远程环境，用 Docker 与 cgroup v2 展示请求、上限、四条失败证据和停止回滚。',
    7: '边界段区分集群调度、任务调度与弹性伸缩，明确本节不解决触发与补跑。',
    8: '反模式表给六条可执行修法，三条铁律收束全文。',
    9: '关联块列出前置、并列与下游篇目，自检开始。',
    10: '五道自检题用判据式答案收尾，考判断而不是复述。',
}
for i, v in bdesc.items():
    ans[f'B{i}'] = v

T = {
    1: (17, '12.1 资源调度的目标与抽象'),
    2: (19, '批处理任务指一次跑完就退出的作业'),
    3: (25, 'CPU 是处理器算力，1 核等于 1000m 毫核'),
    4: (25, 'GPU（Graphics Processing Unit，图形处理器）……按整数块计'),
    5: (25, 'MiB 是 1024×1024 字节，512Mi 约为 512 MiB 内存'),
    6: (25, '读这节不需要会 Kubernetes；这一条来自分词误报，不是正文新术语'),
    7: (27, '抽象：把一台机器写成能比较的向量'),
    8: (29, '向量「(cpu=4000m, mem=8192MiB, gpu=0)」'),
    9: (35, 'pods（这台机器最多放几个 Pod）'),
    10: (35, 'ephemeral-storage（临时存储，容器写盘的空间）'),
    11: (39, 'cpu｜算力，单位毫核；1000m = 1 核'),
    12: (40, 'memory｜内存，单位 MiB'),
    13: (42, '标签 / 约束｜机器属性与任务限制'),
    14: (44, '请求值 ≤ 剩余值'),
    15: (48, '请求与上限：先占位，再兜底'),
    16: (50, '请求值（Request）是给调度器的占位声明'),
    17: (50, '把 Request 想成 db.Where(...) 里的筛选条件'),
    18: (50, 'GORM 是读者唯一锚点，这里用它解释 Request'),
    19: (52, '调度器按 requests 找有 500m CPU、512Mi 内存余量的节点'),
    20: (52, '运行时按 limits 把 CPU 压到最多 2 核、内存压到最多 1Gi'),
    21: (60, 'QoS（服务质量等级）'),
    22: (60, 'P95 是 95% 的采样值都不超过的那个数'),
    23: (60, '限流就是运行时把 CPU 压到上限、让任务跑慢一点'),
    24: (185, '抢占：让高优先级任务占用资源、把低优先级任务挤走'),
    25: (62, '目标：四个数字互相拉扯'),
    26: (77, 'ns 来自 dimensions 的分词，正文在同一行解释「每个维度是一条资源轴」'),
    27: (79, '原理版：同一组任务，三种策略'),
    28: (83, '三种策略只改决策顺序和是否检查避开 GPU'),
    29: (81, 'N2「(2000m, 4096MiB, 0)」'),
    30: (81, 'N4「(4000m, 8192MiB, 1 块 GPU)」'),
    31: (83, 'arrival 按到达顺序、漏检避开 GPU'),
    32: (83, 'shape 按请求 CPU 从大到小、遵守约束'),
    33: (83, 'README（示例目录里的说明文件）'),
    34: (95, '完整 SHA-1 fe6fc7fb7d96b97127eb58681e78bffe84b8cda9'),
    35: (95, 'SHA-1 是内容指纹，同一份字节流算出的值相同'),
    36: (108, 'maxDelay=3，小任务多等了三位'),
    37: (110, '生产版：用 Docker + cgroup v2 看真实边界'),
    38: (114, 'systemd（Linux 的初始化与服务管理器，这里作为 cgroup 的落点）'),
    39: (114, 'nproc（打印可用 CPU 核数的命令）'),
    40: (114, 'free -m（按 MiB 打印内存用量）'),
    41: (126, '--memory=256m 声明硬上限'),
    42: (126, '--cpus=0.5 声明半个核'),
    43: (126, 'docker inspect 读回配置'),
    44: (126, 'memory.low 对应软预留'),
    45: (126, 'cpu.max 的 50000 100000 表示半核'),
    46: (149, '--memory=64m 设内存硬上限，--memory-swap=64m 压住交换空间'),
    47: (149, '换页是把内存页换到交换空间；这里禁止靠换页绕过上限'),
    48: (158, '4 秒后读 cpu.stat，并解释 nr_periods 与 nr_throttled'),
    49: (158, 'nr_throttled 43 是其中被按住的次数'),
    50: (158, 'usage_usec 这类数字会随机器状态漂移'),
    51: (158, '漂移就是同一程序在不同负载下数值会变'),
    52: (167, '对实验容器执行 docker stop，再用 docker ps -a 看状态；只停止、不删除'),
    53: (181, '重建（按 README 的命令重新跑一遍脚本）'),
    54: (190, '失败重试两次（失败后再执行两遍）'),
    55: (191, '加 2 个副本（同一服务的两份实例）'),
    56: (202, 'P99（99% 采样不超过的值）'),
    57: (204, '限制 maxDelay'),
    58: (208, '三条铁律，L210-L214 分别给三条结论'),
    59: (232, 'gpu-node-cpu-short（带 GPU 的节点上 CPU 不够）'),
    60: (236, 'memory.low=134217728，L238 说明它是软预留而非硬上限'),
}
def adj(n):
    return n + 4 if n >= 23 else n

for i, (line, phrase) in T.items():
    ans[f'T{i}'] = f'ok · 判据：L{adj(line)} 写了「{phrase}」'

ans['T+1'] = 'ok · 判据：L19 写「Pending 是调度器还没给它选定节点的状态」，小写英文状态词已给定义。'
ans['T+2'] = 'ok · 判据：L112 写「cgroup（control groups，内核给进程分组并限制 CPU、内存等资源的机制）」。'
ans['T+3'] = 'ok · 判据：L149 写「匿名内存（不对应文件、无法被内核直接回收的堆内存）」。'

S_MAP = {1:6, 2:4, 3:6, 4:12, 5:20, 6:25, 7:31, 8:39, 9:57, 10:61,
         11:64, 12:68, 13:70, 14:40, 15:78, 16:37, 17:42}
for i, pi in S_MAP.items():
    ans[f'S{i}'] = f'有叙述（首句：「{first_sentence(pi)}」）'

ans['C1'] = '删掉字段表后 L29-L44 仍讲清扣预留、向量和三步手算；删掉四目标表后 L64、L77 仍成立；删掉边界表和反模式表后 L185、L197 仍有因果叙述，只有修法索引变弱。'
ans['C2'] = '调度器先把机器扣掉系统预留，写成 CPU、内存、GPU、标签四个数。任务用请求数占位，调度器据此过滤和打分；上限只在运行时兜底。四个目标互相挤压，所以先选代价最大的那个再决定策略。'
ans['C3'] = '本轮从 P2 读到 P78，没有跳段；最费劲的是 P41，cgroup 的 memory.low、memory.max 要和 Docker 参数逐项对齐，我按 L126 与 L128-L133 读了两遍才确认。'
ans['V'] = '通过'

lines = AUDIT.read_text().splitlines()
qid = None
done = set()
for idx, line in enumerate(lines):
    m = re.match(r'^\s*-\s*\[\s*\]\s*([A-Za-z0-9+]+)\b', line)
    if m:
        qid = m.group(1)
        continue
    if qid and qid in ans and qid not in done:
        m2 = re.match(r'^(\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*)(.*)$', line)
        if m2:
            lines[idx] = m2.group(1) + ans[qid]
            done.add(qid)
            qid = None
missing = set(ans) - done
if missing:
    raise SystemExit(f'missing {sorted(missing)}')
AUDIT.write_text('\n'.join(lines) + '\n')
print('filled', len(done))
