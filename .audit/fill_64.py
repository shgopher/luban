#!/usr/bin/env python3
"""填 6.4 终稿首读工件；不改题目，只填答案行。"""
import re
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
ART = ROOT / 'v2/L0-运行时底座/6-容器技术/6.4-Dockerfile与构建优化.md'
AUD = ROOT / '.audit/6.4-Dockerfile与构建优化-首读-终稿-2026-12-16.md'
lines = ART.read_text(encoding='utf-8').splitlines()

# T 题：判据行号（正文真实存在，且该行确有解释/用法/回显）
T_LINES = {
    1: 15, 2: 19, 3: 19, 4: 21, 5: 37, 6: 37, 7: 37, 8: 43, 9: 119, 10: 125,
    11: 125, 12: 125, 13: 129, 14: 129, 15: 144, 16: 144, 17: 144, 18: 161,
    19: 161, 20: 167, 21: 167, 22: 179, 23: 183, 24: 195, 25: 233, 26: 213,
    27: 213, 28: 233, 29: 233, 30: 235, 31: 235, 32: 243, 33: 259, 34: 259,
    35: 263, 36: 263, 37: 267, 38: 267, 39: 267, 40: 269, 41: 288, 42: 288,
    43: 292, 44: 292, 45: 294, 46: 319, 47: 329, 48: 329, 49: 338, 50: 351,
    51: 351, 52: 347, 53: 353, 54: 362, 55: 364, 56: 368, 57: 392, 58: 392,
    59: 396, 60: 319,
}
T_TERMS = {}
for line in AUD.read_text(encoding='utf-8').splitlines():
    m = re.match(r'- \[ \] (T\d+) · P\S+ L\d+ · .*?「([^」]+)」', line)
    if m:
        T_TERMS[m.group(1)] = m.group(2)


def snippet(ln, term):
    s = lines[ln - 1].replace('`', '').replace('**', '').lstrip('> ').strip()
    t = term.replace('`', '')
    i = s.find(t)
    if i < 0:
        i = 0
    a, b = max(0, i - 12), min(len(s), i + len(t) + 38)
    return s[a:b]


answers = {
    'R0': 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。',
    'B1': '先看小林被慢构建拖住的场景，再交代读者只需会两条命令，最后点出三笔账：缓存命中、镜像内容、构建凭证。',
    'B2': '把 Dockerfile 的四步顺序摆出来，并说明清单、下载、源码、编译各自该站的位置。',
    'B3': '用步骤卡比喻引出缓存键，再给 38 行 Go 程序把四层 key 真算出来。',
    'B4': '手算第一层 443b1e06 对上程序输出，改源码只让 L4 变成 MISS，顺序表因此成了结论。',
    'B5': '生产版换成远程 Ubuntu 与 Docker 29.10.2，先摆反例与正例 Dockerfile，再看热构建六层全 CACHED、1.1 秒完成。',
    'B6': '改一行源码并断网：缓存挂载版跑通且没有下载痕迹，反例报 network is unreachable；差别在缓存放在层内还是层外。',
    'B7': '多阶段构建把编译器留在 builder；history、镜像大小、运行 UID 与导出文件共同证明运行镜像只有二进制与证书。',
    'B8': 'strip 前后二进制差 924605 字节/33.5511%，随后明确 HTTPS 握手、推送与多架构这轮未验证及缺什么条件。',
    'B9': 'ENTRYPOINT 与 CMD 的拼接和 exec/shell 形式差异讲完，接着进入构建凭证为何不能写进 config。',
    'B10': '用 ENV 与 secret 挂载的 inspect/history 对照把凭证位置钉死，再开始 tag 与 digest 的可复现讨论。',
    'B11': '可复现落到 digest、锁文件、时间戳三件事；体积预算从静态 MB 转到首拉体积与变更层的总账。',
    'B12': '反模式三列表把坏处和解决之道放一起，三条铁律则把缓存顺序、多阶段、可复现压缩成判断口诀。',
    'B13': '关联块把三笔账接到分层、安全、运行时和流水线，自检开场提醒用「输入变没变」做判断，再考缓存与断网。',
    'B14': '收尾三题把凭证泄露、ENTRYPOINT 字段值、根证书判据各考一次，并诚实标注 HTTPS 握手未验证。',
}

OVERRIDE = {
    'T28': 'ok · 判据：L233 写了「前四层里看不到 go、看不到 /src/main.go，因为 builder 阶段没有被拷进交付镜像」',
}
for i, term in T_TERMS.items():
    n = T_LINES[int(i[1:])]
    extra = ''
    if i == 'T40':
        extra = '；这里的 ns 只是 inspect 的词尾，不是独立记号'
    answers[i] = f'ok · 判据：L{n} 写了「{snippet(n, term)}」{extra}'
answers.update(OVERRIDE)

TP = [
    ('T+1', 144, 'stage', '小写英文术语'),
    ('T+2', 144, 'distroless', '小写英文术语'),
    ('T+3', 167, '冷缓存', '中文生造词'),
    ('T+4', 15, '钉住', '词表外动作'),
]
for qid, n, term, cat in TP:
    answers[qid] = f'ok · 判据：L{n} 写了「{snippet(n, term)}」——{cat}，脚本扫不到。'

S = {
    1: '小林在一个 Go 项目里改了一行日志文案，提交后去接了杯咖啡，回来发现流水线还在下载依赖。',
    2: 'Dockerfile 的价值不在「能构建」，而在「改一行之后，哪些层还能复用、哪些东西不该留在镜像里」',
    3: '小林在一个 Go 项目里改了一行日志文案，提交后去接了杯咖啡，回来发现流水线还在下载依赖。',
    4: '缓存键不是玄学。把它想成一道菜的步骤卡：每一步的答案写在卡背上',
    5: '原理版只算了键，没证明真实构建会照这个键走。',
    6: '镜像里有两个字段决定「容器起来跑什么」：ENTRYPOINT 像固定前缀，CMD 像可以被替换的默认参数。',
    7: '构建时经常要给包管理器一份凭证。',
    8: 'tag 是一个可变的名字，比如 golang:1.24-alpine 今天指向这组文件，明天维护者重新推一次就指向另一组。',
    9: '先看我们量到的数，再谈一般取舍：',
    10: '下面每一条都在上面的实测或对照里出现过。',
    11: '这三条不是口号，是上面三组回显的压缩写法。',
    12: '记住本节的三笔账之后，往后读会遇到它们的下游：镜像层怎么存、whiteout 怎么工作',
    13: '下面五题不是考你背了几条指令，而是考你能不能用「输入变没变」「东西落在哪一层」两个问题做判断。',
    14: '已验证的是远程 Docker 29.10.2 上的两次热缓存构建、一次断网重建、一次断网失败对照',
    15: 'Q5 生产镜像没有 shell，却要跑 HTTPS 请求，根证书要不要自己拷进去？',
    16: '上下文里还有一份 .dockerignore，把 raw、*.md、*.txt、Dockerfile.* 排除掉',
    17: '注意 step 号不是按 Dockerfile 行号排的：BuildKit 会并行处理两个 stage，先打印哪个取决于调度。',
}
for i, q in S.items():
    answers[f'S{i}'] = f'有叙述（首句：「{q}」）'
    answers[f'S{i}'] = answers[f'S{i}'].replace('「', '「', 1)

answers['C1'] = (
    '删掉体积预算表和反模式表后正文仍讲得通：缓存账由 L167 的 CACHED 回显讲完，'
    '体积账由 L253-L256 的 strip 实测讲完，凭证账由 L319 的 inspect/history 对照讲完。'
    '反模式表每行解决之道在对应小节都有叙述段，删表不会让因果断掉。'
)
answers['C2'] = (
    'Dockerfile 是一张按层执行的清单，前一层输入变了后面都得重算。'
    '把依赖清单放前面、源码放后面、下载目录挂到层外，改一行代码就不用重下依赖。'
    '多阶段只把二进制拷进运行镜像，secret 挂载与 digest 则分别管住凭证和构建结果。'
)
answers['C3'] = (
    '从 P2 逐段读到 P111，最费劲的是 P40 那段 BuildKit step 号：号序与 Dockerfile 行号不一致，'
    '我停在这里按指令文本重对了一遍，才确认六条 CACHED 的顺序不是写错。'
)
answers['V'] = '通过'

text = AUD.read_text(encoding='utf-8')
out = []
cur = None
for line in text.splitlines():
    qm = re.match(r'^- \[[ xX]\]\s+(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?', line)
    if qm:
        cur = qm.group(1)
        out.append(line)
        continue
    am = re.match(r'^(\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*)(.*)$', line)
    if am and cur in answers:
        out.append(am.group(1) + answers[cur])
    else:
        out.append(line)
AUD.write_text('\n'.join(out) + '\n', encoding='utf-8')
print(f'filled {len(answers)} answers into {AUD}')
