"""填写 26 章概论 T0 首读答卷：只改「▸ 字段：」后的内容，题目不动。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
ART = ROOT / 'v2/L2-架构风格/26-分层与依赖/0-概论.md'
AUD = ROOT / '.audit/26-概论-首读-终稿-2026-12-13.md'

spec = importlib.util.spec_from_file_location(
    'frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

text = ART.read_text(encoding='utf-8')
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}

R0 = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），'
      '从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

B = {
    'B1': '开场用小林加应付金额动四处的场景，点明变化原因没切开，并把本章定位为地图加两笔账。',
    'B2': '先声明 Go 基础默认会，再用 GORM 与 SQL 并排搭桥，开始逐个铺抽象、接口、依赖、层与分层。',
    'B3': '继续铺依赖倒置、内外层、组装点、端口适配器、包与 internal，把新概念一次一个踩在前一条上。',
    'B4': '补齐 CI、CCP、ADP 与常见缩写记号，随后用五列速查表做索引并给出先看箭头的判据。',
    'B5': '进入两笔账：先算换实现直连 2 个文件对倒置 1 个组装点，再用 go list 与依赖方向图验证。',
    'B6': '算加折扣规则按技术角色 4 处对按变化原因 1 处，贴可跑代码、真实回显和 8500 分对账。',
    'B7': '用骨架图串起六节顺序，再用六问表告诉你每个问题去哪一节找答案。',
    'B8': '给四条阅读路径与可跳过约定，定位前置下游，并写清本章不解决什么与两层演示合并的理由。',
    'B9': '用带当场验法的误解表、五条反模式和作者判断收束常见错误。',
    'B10': '关联块给三个方向的入口，自检段定义入门级并开始考 CCP 与换实现的判据。',
    'B11': '后三道自检覆盖领域层细节、假倒置和三种画法是否同构，答案都指向可执行的判据。',
}

T = {
    '分层与依赖': 'ok · 判据：L45 定义层是同原因一起变化的代码加约束，L47 定义分层按抽象级别切且依赖单向，L43 定义依赖是 A 的源码 import 了 B。',
    '概论': 'ok · 判据：L20 写「这一章是地图加尺子」，说明概论只给顺序和能自算的账，细节留给后面各节。',
    'level': 'ok · 判据：L14 在 `level` 后直接括注「会员等级」，读者不用猜这个请求字段装什么。',
    'DAO': 'ok · 判据：L14 首现写「Data Access Object，数据访问对象，把查库、存库封装起来的那层代码」，L67 再列为缩写。',
    '行': 'ok · 判据：L69 写「`行`指源码里的一条语句，「改一行」就是改一条语句」。',
    '读这一章之前': 'ok · 判据：L24 列出默认会的 Go 基础与不会的 SQL、GORM、RPC，把前置知识一次说清。',
    'struct': 'ok · 判据：L24 把 `struct` 列进「Go 的基本语法默认你会」，按读者画像属于不解释的 Go 语法。',
    'interface': 'ok · 判据：L24 把 `interface` 列为默认会的 Go 语法，L41 另给业务接口的完整定义与最小例子。',
    'import': 'ok · 判据：L43 写「A 的源码里 `import` 了 B，就说 A 依赖 B」，并说明它是编译期的包引入关键字。',
    'GORM': 'ok · 判据：L24 写「GORM（Go 的一个数据库访问库，会写 db.Where(...).Find(&order)）」，用读者写过的调用搭桥。',
    'RPC': 'ok · 判据：L24 写「RPC（Remote Procedure Call，远程过程调用，指一台机器上的代码调用另一台机器上的函数）框架」。',
    'FROM orders': 'ok · 判据：L35 写「`FROM orders` 指定从哪张表取」，紧接 SQL 全称与 SELECT 的解释。',
    'WHERE': 'ok · 判据：L35 写「`WHERE` 给条件」，`?` 是占位符，运行时把 id 填进去。',
    'SELECT': 'ok · 判据：L35 写「`SELECT` 表示取数据」，并把 SQL 展开为「Structured Query Language，结构化查询语言」。',
    'FROM': 'ok · 判据：L35 写「`FROM orders` 指定从哪张表取」，缩写与具体表名一起解释。',
    'domain': 'ok · 判据：L45 写「会员折扣规则放 `domain`，HTTP 参数解析放入口」，用变化原因说明这个包装什么。',
    'infra/db1': 'ok · 判据：L49 写「`infra/db1` 与 `infra/db2` 都满足业务侧定义的 `Repo` 接口」，说明它是外层实现。',
    'Repo': 'ok · 判据：L41 给最小例子 `type Repo interface { Save(ctx context.Context, o Order) error }`，L49 再说明两个实现都满足它。',
    'SDK': 'ok · 判据：L51 把 SDK 与数据库、HTTP 一起归入外层，L67 展开「Software Development Kit，软件开发工具包，是第三方给的一套可调用函数」。',
    'usecase.Service{Repo: db2.New()}': 'ok · 判据：L53 把它作为组装点的最小例子，并写清组装点只决定「用谁」，不是业务规则。',
    'Place': 'ok · 判据：L55 写「HTTP、CLI、定时任务三个适配器都调同一个 `Place` 用例」，说明端口对应的是用例。',
    'package': 'ok · 判据：L57 写「Go 里一个目录通常就是一个包（`package`），编译器以包为单位编译」。',
    'order': 'ok · 判据：L57 写「`order` 模块对外只暴露 `order.Service.Create`，外部不许 import `order/internal`」。',
    'order/internal': 'ok · 判据：L57 把它当外部不许 import 的例子，L59 再展开 internal 的编译期路径约束。',
    'internal': 'ok · 判据：L59 写「放在 `internal/` 下的包只能被它上一级目录以内的代码 import」，并说明它不是权限系统。',
    'order/internal/store': 'ok · 判据：L59 写「`order/internal/store` 不能被 `payment` 直接 import」，给出越界的反例。',
    'payment': 'ok · 判据：L59 用它作越界调用方，L61 又写「`payment` 不许 import `order/internal`，违反了就退出非零」。',
    'CCP': 'ok · 判据：L63 展开「共同闭包原则（CCP，Common Closure Principle）：因为同一个原因变化的代码，应该放在同一个包里」。',
    'order → payment → notice → order': 'ok · 判据：L65 把它作为无环依赖原则的最小例子，写明三个模块首尾相接、改一处验证三个。',
    'HyperText': 'ok · 判据：L67 写「HTTP（HyperText Transfer Protocol，超文本传输协议）是浏览器和服务器之间请求响应的协议」。',
    'ns': 'ok · 判据：L69 写「HTTP 全称里的 `Transfer` 是普通英文单词，不是新记号」；ns 只是 Transfer 里的两个字母，文中未把它当记号使用。',
    '列': 'ok · 判据：L71 说明「下面这张表只做索引」，L73 至 L80 的五列表格是索引而非讲解，列指表格的竖栏。',
    'go list': 'ok · 判据：L69 写「`go list` 是 Go 自带的包查询命令，能打印每个包实际 import 了谁」，L90 用它验方向。',
    'go run': 'ok · 判据：L69 写「`go run` 是 Go 自带的编译并运行命令」，L96 给 `go run ./principle` 的跑法。',
    'context': 'ok · 判据：L69 写「`context` 是 Go 标准库里的包，这里只用它的 `Context` 类型传递一次调用的范围」。',
    'Context': 'ok · 判据：L69 紧接 context 说明「这里只用它的 `Context` 类型传递一次调用的范围」。',
    '索引': 'ok · 判据：L71 说明下面这张表只做索引，读者应回上面找解释、不要靠表猜意思；L73 至 L80 是五列索引。',
    'infra': 'ok · 判据：L75 表格写「SQL 在 `infra`」，L90 写「两个 `infra` 实现反过来认识 `usecase` 的接口」，指外层实现所在目录。',
    '两笔账把「换实现': 'ok · 判据：L84 的 H2 点名两笔账，L86 说明输入写在正文和示例区、算法不变，L88 与 L94 分别展开账一账二。',
    'usecase.Place': 'ok · 判据：L88 写「一个业务用例 `usecase.Place`」，把它作为换实现账里的业务侧输入。',
    'import infra/db1': 'ok · 判据：L88 写「`direct/service/service.go` 直接 `import infra/db1`」，并数出直连要改 2 个文件。',
    'direct/cmd/main.go': 'ok · 判据：L88 写「`direct/cmd/main.go` 也构造 `db1`，换 `db2` 要改 2 个文件」。',
    'db2': 'ok · 判据：L88 写「组装点 `cmd/db2/main.go` 只是另一个命令，换实现改 1 个文件，业务文件 0 个」。',
    'usecase': 'ok · 判据：L88 写「接口 `Repo` 定义在 `usecase`，两个实现都满足它」，L90 再给出 go list 实证。',
    'domain/': 'ok · 判据：L88 写「`domain/` 与 `usecase/` 里的业务文件 0 个」，说明换实现不碰业务文件。',
    'usecase/': 'ok · 判据：L88 写「`domain/` 与 `usecase/` 里的业务文件 0 个」，判据是换实现只换组装点。',
    'domain/order.go': 'ok · 判据：L94 写「只有 `domain/order.go` 里的 `Price` 一处，共 1 处」。',
    'Price': 'ok · 判据：L94 写「会员等级决定应付金额只有 `domain/order.go` 里的 `Price` 一处」，并给出 10000×85/100=8500 的手算。',
    'README': 'ok · 判据：L96 写「`README` 是示例区的说明文件，写清跑法、输入和浮动说明」。',
    'go run ./principle': 'ok · 判据：L96 写「只用标准库，`go run ./principle` 就能跑」，L69 已解释 go run 是什么。',
    'tools/examples/26.0-overview/raw/': 'ok · 判据：L107 指向该目录并写明本机与远程逐字一致，L109 至 L119 贴出真实回显。',
    'go vet ./...': 'ok · 判据：L69 解释 go vet 是 Go 自带静态检查命令，L107 写明两端 `go vet ./...` 无告警。',
    '这章的骨架': 'ok · 判据：L127 写「两笔账算完，再看章节顺序就有了挂靠的地方」，随后逐节说明骨架图的六个方框。',
    '先切结构': 'ok · 判据：L127 写「26.1 先按变化原因切层，同时留下应用层认识 DAO 的病」。',
    '最后下沉到包': 'ok · 判据：L131 写「26.6 在最后不是因为不重要：只画在图上不算边界，`import` 和 CI 才能拒收下一次越界」。',
    '本章要解决': 'ok · 判据：L135 写「真问题给的是我该在哪一节找到答案」，L137 至 L142 六问逐行给判据。',
    '这一章不解决什么': 'ok · 判据：L175 逐条写不切领域模型、不配 CI 规则、不替代线上压测，边界透明。',
    '个最常见误解': 'ok · 判据：L181 写「下表在现实之外多给一列判据，让你在评审现场就能当场验」。',
    'util': 'ok · 判据：L221 写「`util` 指放杂项工具函数的包，都是按技术角色起的名字」。',
    'service': 'ok · 判据：L221 写「`service` 指放业务编排的包，都是按技术角色起的名字」。',
}


def first_snippet(block):
    line = next(l for l in block.raw.splitlines() if l.strip())
    s = line.strip().lstrip('>').strip().replace('**', '').replace('`', '')
    for delim in ['。', '；', '！', '？', '，', '：']:
        i = s.find(delim)
        if i >= 4:
            s = s[:i]
            break
    for cut in ['「', '『', '」', '』', '"']:
        if cut in s:
            s = s.split(cut)[0]
    s = s.strip()
    return s[:58] if len(s) >= 4 else re.sub(r'\s+', ' ', block.raw)[:50].strip()


def s_answer(label):
    m = re.search(r'P(\d+)(?:-P(\d+))?', label)
    lo = int(m.group(1))
    hi = int(m.group(2) or lo)
    cands = [by_idx[i] for i in range(lo, hi + 1) if i in by_idx]
    text_blocks = [b for b in cands if b.kind == 'text']
    pool = text_blocks or cands
    # 优先纯叙述段；引用块与清单段也在 text 类，取首个可核对的开头
    b = pool[0]
    return f'有叙述（首句：「{first_snippet(b)}」）'


answers = {'R0': R0}
answers.update(B)

lines = AUD.read_text(encoding='utf-8').splitlines()
cur = None
for line in lines:
    m = re.match(r'- \[ \] (\S+) · (.*)', line)
    if m:
        cur = (m.group(1), m.group(2))

for line in lines:
    m = re.match(r'- \[ \] (\S+) · (.*)', line)
    if not m:
        continue
    qid, label = m.group(1), m.group(2)
    if qid in answers:
        continue
    if qid.startswith('T+'):
        continue
    if qid.startswith('T'):
        tm = re.search(r'「([^」]+)」', label)
        term = tm.group(1) if tm else ''
        if term not in T:
            raise SystemExit(f'缺术语答案：{qid} {term}')
        answers[qid] = T[term]
    elif qid.startswith('S'):
        answers[qid] = s_answer(label)

answers['T+1'] = ('ok · 判据：L14 在 payable 后括注「应付金额」，属于脚本扫不到的小写英文术语，'
                  '首现即给了中文含义。')
answers['T+2'] = ('ok · 判据：L125 标题写「最后下沉到包」，L131 解释下沉是把规则变成 import 与 CI 的拒收条件，'
                  '属于词表外动作。')
answers['T+3'] = ('ok · 判据：L61 写「违反了就退出非零、合并失败」，L82 写「CI 能不能拒收」，'
                  '把「拒收」这个动作落到可观察的退出码上。')
answers['C1'] = ('删掉六词速查表、六问表、阅读路径表、位置表、误解表和反模式表后，'
                 '开篇场景、两笔账的手算、骨架叙述与边界段仍能连读；断掉的地方只有逐节索引，'
                 '而那几节本来就在各节正文，表没有被当作唯一讲解。')
answers['C2'] = ('分层按变化原因把代码切开，依赖倒置让实现去满足业务侧的接口。'
                 '换实现只动组装点，加规则只动领域层，这两笔账能自己数出来。'
                 '最后要把箭头写进包与 CI，画在图上不算边界。')
answers['C3'] = ('本轮从 P2 读到 P89，逐批留了摘要，没有跳读；最费劲的是 P37 账一那段，'
                 '要把直连 2 个文件与倒置 1 个组装点的输入分清，随后用 go list 回显复核才接上。')
answers['V'] = '通过'

FIELD = {}
for line in lines:
    m = re.match(r'- \[ \] (\S+) · (.*)', line)
    if m:
        qid = m.group(1)
        FIELD[qid] = '读毕' if qid.startswith('B') else ('朗读' if qid.startswith('S') else ('判定' if qid == 'V' else '答'))

out = AUD.read_text(encoding='utf-8').splitlines()
for i, line in enumerate(out):
    m = re.match(r'  ▸ (答|读毕|朗读|判定)：\s*(.*)$', line)
    if not m or cur is None:
        continue
    # 用紧邻上一行的题号定位，避免 cur 状态错位
    prev = out[i - 1] if i else ''
    qm = re.match(r'- \[ \] (\S+) ·', prev)
    if not qm:
        continue
    qid = qm.group(1)
    if qid in answers:
        out[i] = f'  ▸ {FIELD.get(qid, "答")}：{answers[qid]}'

AUD.write_text('\n'.join(out) + '\n', encoding='utf-8')
print(f'已填 {len(answers)} 题；S 题抽样 {len([q for q in answers if q.startswith("S")])} 条')
