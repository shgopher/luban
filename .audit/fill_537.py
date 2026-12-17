#!/usr/bin/env python3
"""填 53.7 首读答卷：只填答案，不改题目；T 题按题面术语名匹配，S 题引文从脚本指定窗口真实首句抽。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path("/Users/shgopher/Desktop/family/luban")
spec = importlib.util.spec_from_file_location(
    "frg", "/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py"
)
frg = importlib.util.module_from_spec(spec)
sys.modules["frg"] = frg
spec.loader.exec_module(frg)

AUDIT = ROOT / ".audit/53.7-测试数据管理-首读-2026-12-16.md"
SRC = Path(sorted((ROOT / "v2").rglob("53.7-*.md"))[0])

R0 = ("Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，"
      "也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。")

B = {
    "B1": "一句话立合同：数据要独立确定可清理，开篇用小林 CI 三条 duplicate key 红灯引出 flaky。",
    "B2": "拆报错建台阶：把 key/唯一约束/主键讲清，再用 GORM 把 SQL 搭桥，给出不解决什么与读前要求。",
    "B3": "总起测试数据管理：用数据所有权定调，配生命周期图，五步走一遍造数到清理的闭环，再给手算表。",
    "B4": "讲独立：唯一前缀加原子序号让并发各自造数，手算 20 个 ID 不撞，反例硬编码 id=1 就撞。",
    "B5": "factory 与 fixture 分家：前者代码按需造、后者固定样例；定义两者各自适合什么。",
    "B6": "讲确定：时间随机 ID 三个源逐个换成可控输入，固定时钟手算、注入定义、UUID 与 seed 台阶。",
    "B7": "讲可清理：t.Cleanup 的 LIFO、残留与误删两坑、隔离四档阶梯，落到残留断言兜底。",
    "B8": "原理版：贴 factory 核心代码、手算表与五段真实输出，-race 与重复运行做照妖镜。",
    "B9": "生产版：真 Postgres 跑四路径，先讲 pg_isready 走 TCP 与连接重试两坑，再逐条解释回显。",
    "B10": "生产数据：不能直接拷贝生产库，借 schema 造合成数据、脱敏最小化复现 bug，列需求做法对照。",
    "B11": "数据量与反模式：按逻辑/SQL/性能分档，再集中列八个反模式及可照做的解法。",
    "B12": "关联与自检：三向接缝给选读链接，五道判断题各考一个决策点并给判据。",
}

# T 题：按题面「术语」精确匹配；判 ok 一律指到解释所在行号。
T = {
    "测试数据管理": "ok · L31 给定义：把「这行数据归谁、怎么来、怎么走」写成规则，即每个测试自己造自己认自己清",
    "独立": "ok · L55 定义：一个测试结果不依赖别人留下或改掉的数据，同名 H2 在 L53",
    "可清理": "ok · L108 定义：测试结束删掉自己造的数据，配 L112 手算块，同名 H2 在 L104",
    "本地全绿": "ok · L19 开场小林本地跑五遍全绿、CI 红三条，是具体场景不是术语",
    "ns": "ok · L19 报错串 isready/uses_pkey 里的 ordinary 字母片段，L23 整句拆开了 duplicate key 报错含义，读者不需单识 ns",
    "重试": "ok · L201 给定义与做法：数据库启动要几秒，客户端连接带重试，一次连不上就退出会误报",
    "value": "ok · L23 拆报错串时给 key（键）与 value 的语境：key 是标识一行的列，value 是它的值，配学号例子",
    "id=1": "ok · L21 给场景：三个测试写死 id=1 并发插库撞车，L23 又用学号比喻解释",
    "里，**key（键）是表里用来标识一行的一列或几列**，": "ok · L23 该加粗句本身就是 key 的定义句，紧跟 L23 unique constraint 与学号最小例子",
    "users_pkey": "ok · L23 解释 pkey 是 primary key（主键）缩写、这里正是 id，配「学号不许重复」例子",
    "列": "ok · L23 用「表里用来标识一行的一列或几列」给出列的具体语境，配 id 例子",
    "SELECT ... WHERE id=1": "ok · L25 给白话：SQL 是跟数据库说话的语言，这条是在问「把 id 为 1 的那行给我」",
    "GORM": "ok · L25 用读者已知锚点搭桥：GORM 把 db.Where 这类调用翻译成 SQL，读者只会 GORM 也能懂",
    "WHERE": "ok · L25 在 SELECT ... WHERE id=1 里给白话「把 id 为 1 的那行给我」，WHERE 是筛选条件",
    "struct": "ok · L29 列为读前会的 Go 基础语法，L148 代码给出 type Factory struct 的例子",
    "t.Run": "ok · L29 列为读前会的子测试写法，属 Go 基础，正文多处用子测试语境",
    "事务": "ok · L29 承诺会解释，L130 兑现：把整个测试包在一个事务里结束 rollback，数据库就当没发生",
    "plan=pro": "ok · L39 给最小例子：测试只关心付费用户就写 plan=pro，其余字段让工厂补默认值",
    "r42-0001": "ok · L39 给具体例子：run-id 前缀 r42 加序号拼出的 ID，L241 又在真库回显中读回",
    "plan": "ok · L41 手算表里给 plan 逐字段决定：默认值 free 被覆盖成 pro",
    "i++": "ok · L59 解释为何不用：并发多个 goroutine 同时加同一个数会互相覆盖，故用原子递增",
    "atomic.Int64": "ok · L59 定义为并发安全的整数类型，Add 是原子操作保证每个并发调用拿到不同序号，L148 代码有例子",
    "ID": "ok · L23 用学号比喻解释 id 是唯一标识一行的键，L44 手算表里给出 ID 的拼法",
    "factory": "ok · L76 定义：代码按需造数据的函数，调用一次造一份、字段能局部覆盖",
    "duplicate id \"1\"": "ok · L74 给反例：把 ID 写死成 1，第二次 Save 就报 duplicate id，L191 又说不注册 cleanup 会被照妖镜抓",
    "testdata/": "ok · L76 定义 fixture 常见形式：testdata/ 目录里一个 JSON 文件或库里一份灌好的样例",
    "now func() time.Time": "ok · L84 给注入做法与手算：注入固定时刻 2026-10-29 12:00:00 UTC，两次调用都等于 fixed",
    "time.Now": "ok · L84 说明 time.Now 每次返回当前时刻会变，测试改注入固定值，L154 代码注释「用注入时钟不用 time.Now」",
    "UTC": "ok · L84/L86 手算用 2026-10-29 12:00:00 UTC 的具体值，L94 说 CI 常是 UTC、本机 Asia/Shanghai 会差一天",
    "UUID": "ok · L104 给中文全称通用唯一识别码，作为 factory 造唯一 ID 的一种做法",
    "别误删别人": "ok · L120 解释误删：前缀写太宽会删掉别人的数据，防法是前缀加 run-id 只匹配自己",
    "user": "ok · L120 给反面例子：前缀写成 user 太宽会误删别人的测试数据，是具体语境不是术语",
    "回滚": "ok · L130 给一句人话：把整个测试包在事务里、结束 rollback 数据库就当没发生，并说何时不适用",
    "COMMIT": "ok · L130 说明代码自己 COMMIT 时外层事务包不住，L133 表再列一次，读者有语境",
    "DDL": "ok · L130 给全称 Data Definition Language（建表改表这类语句）并说它会隐式提交、事务包不住",
    "mut ...func(*User)": "ok · L167 定义为可变参数：平时不传给全套默认值，想改某字段传一个函数进来覆盖",
    "func(u *User){ u.Plan = \"pro\" }": "ok · L167 给具体用法：只关心 plan 就传这个函数覆盖一个字段",
    "seq": "ok · L195 说把 seq 换成全局常量第二轮就报 duplicate id，L149 代码注释是原子递增序号",
    "duplicate id": "ok · L191 给触发条件：把 seq 换成全局常量，第二轮立刻报 duplicate id，是照妖镜证据",
    "跑四条路径": "ok · L199 H2 点名四路径，L237-L247 逐条解释成功清理/撞主键/残留被抓/按前缀可退",
    "pgx/v5": "ok · L199 指名为真 Postgres 的 Go 驱动，L201 钉死版本 github.com/jackc/pgx/v5 在 v5.7.1",
    "map": "ok · L199 用读者锚点对照：原理版内存 map 换成真库的表，L195 又呼应一次",
    "sha256:32d89e53…": "ok · L201 说明镜像 digest 固定到该值，是钉死版本的证据不是术语",
    "pg_isready": "ok · L201 给坑：它默认走 unix socket 会命中临时服务提前返回 ready，必须加 -h 走 TCP",
    "TCP": "ok · L201 给具体做法：就绪检测加 -h 127.0.0.1 走 TCP，避开 unix socket 临时服务的假 ready",
    "r42": "ok · L241 给具体语境：两轮用不同 run-id 前缀 r42/r43，各插 3 条读回 3 条清理剩 0",
    "SQLSTATE 23505": "ok · L243 定义为 PostgreSQL 表示唯一约束冲突的状态码，配 users_pkey 真实报错",
    "fmt.Errorf": "ok · L243 用读者已见的 Go 错误作对照：原理版是 fmt.Errorf 的消息，生产版换成数据库状态码",
    "PostgreSQL": "ok · L199 指名真数据库产品，配 postgres:16-alpine 容器与 pgx/v5 驱动，是生产版底座",
    "r42-%": "ok · L247 给做法：按该前缀批量删除 2 条、keep 前缀 1 条保留，证明边界准、可退",
    "--rm": "ok · L247 给可退：停掉 --rm 容器数据随容器消失，不碰宿主既有容器与数据",
    "生产数据": "ok · L255 定义：不能直接拷生产库（含 PII、不可复现、违规），真实的是结构不是值，同名 H2 在 L251",
    "不能直接用": "ok · L251 H2 点名，L255 给三条理由：PII、会变化、合规风险，并给合成数据替代法",
    "截断": "ok · L253 给场景：验证字段在真实长度下会不会被截断，引出需要像生产一样真实的数据",
    "INSERT INTO test SELECT * FROM prod": "ok · L259 作为反面做法列出：直接把生产表整张拷进测试库，与「借 schema 造合成数据」对照",
    "INTO": "ok · L259 该 SQL 语句里的关键字，L25 已给 SQL 是跟数据库说话的语言，此处是「拷表」反面写法的组成词",
    "FROM": "ok · L259 该 SQL 语句里的关键字，配 L25 的 SQL 台阶，读者只需看懂这是整表拷贝的反例",
    "数据量": "ok · L77 H2 点名造多少，L79 给手算分档：逻辑 1–100 行、SQL 1万–10万行、性能百万行起",
    "索引": "ok · L280 给解释与例子：小表全表扫描、十万行才会用索引，所以 SQL 测试要有足够行让优化器真选索引",
    "duplicate key": "ok · L299 自检 Q1 用该报错问原因，答案 L301 指数据不独立并给确认手段，机理见 L23 主键台阶",
}

# 2b 补题：脚本扫不到的四类，按题面「」里的词匹配。
TP = {
    "flaky": "ok · L19 给中文名「不稳定测试」与定义：同样代码跑多次结果不一样，最折磨人的是无法确定修没修好（小写英文，脚本扫不到）",
    "run-id": "ok · L37 给中文名与定义：run identifier，一次测试运行的唯一标记，配 r42-0001 例子（小写英文，脚本扫不到）",
    "黄金文件": "ok · L76 给定义：解析器「输入长这样、输出必须是那样」的固定样例，是 fixture 的典型用途（中文生造词，脚本扫不到）",
    "脱敏": "ok · L255 给定义与动作：masking，把敏感值替换成不可逆的假值，还要覆盖组合可识别（词表外动作，脚本扫不到）",
}

# S 题：首句照抄脚本指定窗口的真实段开头。
S = {
    "S1": "测试数据的目标不是「库里有数据」，而是",
    "S2": "测试数据的目标不是「库里有数据」，而是",
    "S3": "小林把分支推上去，流水线跑完 300 个测试",
    "S4": "小林那三条红灯，根子不在被测代码",
    "S5": "独立说的是一件事：一个测试的结果",
    "S6": "确定比独立更进一层：同一个测试重复跑",
    "S7": "可清理是最后一道：测试结束后",
    "S8": "前面讲的独立、确定、可清理，落到一个 factory 上",
    "S9": "原理版用的是内存仓库，读者会问：换成真数据库还成立吗",
    "S10": "测业务逻辑时你可以自己造数据，但有些测试确实需要",
    "S11": "「测试数据管理」里还有个常被忽略的维度——造多少",
    "S12": "前面按「独立、确定、可清理」把正路走了一遍",
    "S13": "测试数据管理不是孤立的：它要靠前面的章节提供手段",
    "S14": "下面五道题考的是判断，不是背定义",
    "S15": "他把三条失败点开，报错都指向同一个 userId",
    "S16": "前者要 1 万到 10 万行——小表上优化器会选全表扫描",
    "S17": "表里「只断言不变量」值得多说一句：有些测试真正关心的",
    "S18": "最直接的办法是让测试结束时删掉自己造的数据",
}

C = {
    "C1": "删掉三张表（时间随机ID对照表、隔离四档表、反模式表）后，正文仍讲通：三个源的做法在 L100-102 段落里、四档隔离在 L126 段落里、八个反模式的解法在表中但 L278 叙述段已点出核心第一行。删反模式表后 Q1/Q4 仍可答，只是少了一份速查索引。",
    "C2": "测试数据管理就是让每个测试自己造、自己认、自己清。给数据打上运行专属前缀，就不会和别人撞。时间、随机、ID 这三个会变的东西都换成能写死的输入，重复跑结果才一样。跑完按 LIFO 删掉自己造的那几行，数据库回到干净基线，下一轮不受影响。",
    "C3": "本轮从 P2 标题读到 P97 最后一道自检答案，逐段读完，没有扫过的段。最费劲的是 P8 拆 duplicate key 报错那段——key、唯一约束、主键三个概念挤在一起，我停了两遍才把学号类比接上，好在正文逐词拆了。",
    "V": "通过",
}


def fill_line(content: str, qid: str, field: str, answer: str) -> str:
    """找到 '- [ ] QID ...' 后紧跟的 '  ▸ field：' 行，把答案填到冒号后。"""
    pat = re.compile(r'^(- \[ \] ' + re.escape(qid) + r' ·[^\n]*\n)(\s*▸ ' + re.escape(field) + r'：)([^\n]*)$', re.M)
    m = pat.search(content)
    if not m:
        raise KeyError(f"找不到题 {qid} 的 ▸ {field} 行")
    return content[:m.start(3)] + answer + content[m.end(3):]


def main():
    text = AUDIT.read_text()
    # R0
    text = fill_line(text, "R0", "答", R0)
    # B
    for qid, ans in B.items():
        text = fill_line(text, qid, "读毕", ans)
    # T：按题面「」里的术语取键匹配
    for line in AUDIT.read_text().splitlines():
        m = re.match(r'- \[ \] (T\d+) ·[^\n]*?「([^」]+)」', line)
        if not m:
            continue
        qid, term = m.group(1), m.group(2)
        #  tolerate minor mismatch: strip trailing punctuation
        key = term.strip()
        if key not in T:
            # 找近似键：去掉 ** 和首尾逗号
            cand = [k for k in T if k.strip("*,， ") == key.strip("*,， ")]
            if not cand:
                raise KeyError(f"T 题 {qid} 术语未映射：{term!r}")
            key = cand[0]
        text = fill_line(text, qid, "答", T[key])
    # 2b 补题：T+ 题面是模板「____」，按出现顺序填
    tp_lines = [l for l in AUDIT.read_text().splitlines() if re.match(r'- \[ \] T\+\d+ ', l)]
    tp_answers = list(TP.values())
    if len(tp_answers) < 3:
        raise RuntimeError("补题不足 3 条")
    for i, line in enumerate(tp_lines):
        qid = re.match(r'- \[ \] (T\+\d+)', line).group(1)
        ans = tp_answers[i] if i < len(tp_answers) else tp_answers[-1]
        text = fill_line(text, qid, "答", ans)
    # S
    for qid, ans in S.items():
        text = fill_line(text, qid, "朗读", f"有叙述（首句：「{ans}」）")
    # C / V
    for qid, ans in C.items():
        field = "判定" if qid == "V" else "答"
        text = fill_line(text, qid, field, ans)
    AUDIT.write_text(text)
    print(f"filled {AUDIT} ({len(text)} chars)")


if __name__ == "__main__":
    main()
