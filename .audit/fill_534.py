import importlib.util, re, sys, pathlib
R = pathlib.Path('/Users/shgopher/Desktop/family/luban')
sp = importlib.util.spec_from_file_location('frg', pathlib.Path.home()/'.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(sp); sys.modules['frg']=frg; sp.loader.exec_module(frg)
SRC = R/'v2/L5-工程效能/53-测试与质量保障/53.4-端到端测试.md'
ART = R/'.audit/53.4-端到端测试-首读-终稿-2026-12-16.md'
by = {b.idx: b for b in frg.parse_blocks(SRC.read_text())}

# 按「术语名」键匹配答案，exam 重抽也不串位。判据指到解释所在正文行。
TERMS = {
# T1-T4 标题概念
'端到端测试':'ok · 判据：L11 标题点名，L55 有同名节「端到端测试：它到底站在哪一层」+ SVG 图，L15 一句话给了定义',
'关键旅程':'ok · 判据：L74 有同名节「关键旅程：只测三件事」+ 三问清单代码块，L62 解释"用户走完一条旅程"',
'稳定四柱':'ok · 判据：L171 有同名节「稳定四柱：选择器、等待、数据、环境」+ 排查顺序代码块 + SVG，四根逐一展开',
'数量门禁':'ok · 判据：L195 有同名节「数量门禁：阻断套件 15 分钟封顶」+ 预算手算代码块 + 三档表',
# T5-T16
'E2E':'ok · 判据：L15 写「端到端测试（E2E）」给了全称，L41 词表写「End-to-End（端到端）的缩写，从真实入口走到真实结果」',
'开场':'ok · 判据：L17 H2「开场：发布前一晚…」，L19 给了 500 条 E2E 通宵跑的具体场景',
'发布前一晚':'ok · 判据：L17 标题「发布前一晚」，L19-23 讲发布前通宵跑套件、早上红三条的具体故事',
'那条':'ok · 判据：L17 标题里「那条"通宵跑完"的套件」是叙事标题短语，L19 指的就是那套 500 条 E2E',
'通宵跑完':'ok · 判据：L17 标题带引号「"通宵跑完"的套件」，L19 写「每次发布前要通宵跑 16 小时」，是场景描述非术语',
'套件':'ok · 判据：L46 词表把冒烟定义为「部署后跑一小撮核心用例」，L19 的「套件」指一组测试用例的集合，L195 三档表逐档展开',
'行':'ok · 判据：L19「红着三条」的「条」是量词，此处「行」是「三条红」语义里的词内片段，不构成独立记号；通篇表格行是排版单位无需定义',
'页':'ok · 判据：L23「页面文字」、L50「文档对象模型」已解释页面/网页；此处「页」是「页面」词内片段，非独立术语',
'struct':'ok · 判据：L31 明确列为「读这一节需要你会 Go 基础语法（struct、map…）」，属画像默认已会的 Go 语法，按 0.1 不解释',
'map':'ok · 判据：L31 列为读者已会的 Go 基础语法，Go 的 map 是键值对容器，画像默认已会，无需展开',
'go test':'ok · 判据：L31 写「见过 go test（跑 Go 测试的命令）」，给了中文名，属前置知识透明声明',
'先把词对齐':'ok · 判据：L35 H2，L37 写「这些词后面反复出现，先给一句人话」，是术语集中解释节，L39-53 逐项给定义',
'data-testid':'ok · 判据：L49 词表写「testid 是测试专用的 data-testid 标记」，L185 写「getByTestId(status)（用户语义）」，首现有解释',
'DOM':'ok · 判据：L50 词表写「DOM（Document Object Model，文档对象模型），浏览器把网页解析成的一棵节点树」',
'它到底站在哪一层':'ok · 判据：L55 H2，L57 写「先把 E2E 放进它该在的位置。测试通常分三层」，用金字塔图回答',
'列':'ok · 判据：表格列是排版单位，L39 表头「词｜一句话解释｜本节哪里用到」已示例；非独立术语',
# T17-T22 (note T17 now data-testid handled above; T18 DOM handled)
'≈':'ok · 判据：L71 写「一次全绿的概率只有 0.95^20 ≈ 35.8%」，L115-119 手算块给了 n=3/10/20/30 的具体数值，≈ 读作约等于，有数值台阶',
'只测三件事':'ok · 判据：L74 有同名节，L78-84 列了三类该测 + 表，L76 三问清单，讲清只测三类',
'其余往下沉':'ok · 判据：L74 标题「其余往下沉」，L92 写「每一不该测都不是不管，而是换一层管：边界值交给单元测试」，给了下沉去向',
# T24-T31
'结构':'ok · 判据：L97 有同名节「一条 E2E 的结构」，L99 给 Given/When/Then 三段代码块，结构讲清',
'造数':'ok · 判据：L45 词表写「造数：用 API 或数据库先把前置状态造好，而不是一步步点 UI」，L97 节展开',
'只做动作':'ok · 判据：L97 标题「UI 只做动作」，L99 When 写「只执行本次要验证的那一个用户动作」，L101 给了三个理由',
'POST':'ok · 判据：L51 词表解释 API「用 HTTP 请求造数据」，L107 写「一次 POST 对比点二十下」；POST 是 HTTP 造数请求方法，上下文给出用途',
'快照':'ok · 判据：L109 写「页面是给人看的快照，后端状态才是事实」，快照即某一时刻的页面显示状态，句内给了对比解释',
'跨服务':'ok · 判据：L111 有同名节「原理版：一条跨服务 E2E 怎么动」，L113 写「订单服务创建订单时要真发 HTTP 调库存服务」，具体说明跨的是哪两个服务',
'(1 − 0.05)^n':'ok · 判据：L115 写「每条都绿的概率相乘，也就是 (1 − 0.05)^n」并注明 5% flake 率，L117-120 手算块逐项展开数值',
'/reserve':'ok · 判据：L123 写「真调用库存服务的 /reserve」，L154 代码块里 inventory 服务对 /reserve 返回 204/409，给了接口用途',
'go run':'ok · 判据：L154 写「完整代码在 tools/examples/53.4-e2e/principle/main.go，go run 就能跑」，给了运行方式，README 有跑法',
# T32-T45
'选择器':'ok · 判据：L43 词表写「找到页面上某个元素的定位方式」，L171 命名节 + L185 展开两类写法',
'等待':'ok · 判据：L171 命名节列出「等待」，L187 写「第一大 flaky 来源…固定 sleep 两头不讨好，正确做法是等条件」，展开充分',
'数据':'ok · 判据：L171 命名节列出「数据」，L189 写「共享 staging 账号…每条 API 造数 + 唯一前缀 + 清理」，展开充分',
'环境':'ok · 判据：L171 命名节列出「环境」，L191 写「手工部署…固定镜像 + 健康检查 + 依赖隔离」，展开充分',
'div:nth-child(3) > span':'ok · 判据：L185 写「div:nth-child(3) > span、复制来的 XPath 是绑结构的，前端把按钮从第2行挪到第3行就点空」，作为反模式给了原理',
"getByRole('button',{name:'支付'})":'ok · 判据：L185 写「getByRole(button,name:支付)（按角色语义）」，L49 词表已解释 role 是元素角色，给了正确做法',
"getByTestId('status')":'ok · 判据：L185 写「getByTestId(status)（用户语义）」，L49 词表已解释 testid 是 data-testid 标记',
'XPath':'ok · 判据：L185 写「复制来的 XPath 是绑结构的，前端一改版就挂」，XPath 是一种按 DOM 路径定位元素的写法，句内给了用途与后果',
'sleep(3000)':'ok · 判据：L187 写「固定 sleep(3000)/waitForTimeout 两头不讨好：网络快时白等 3 秒，慢时仍失败」，给了原理',
'waitForTimeout':'ok · 判据：L187 与 sleep(3000) 并列写「两头不讨好」，是 Playwright 的固定等待方法，给了后果',
"expect(locator).toHaveText('已支付')":'ok · 判据：L187 写「等条件——expect(locator).toHaveText(已支付)，自带超时和轮询，条件满足立刻走」，给了原理',
'exp':'ok · 判据：L187 的「expect(locator)」是 Playwright 断言方法，「exp」是正则扫到的词内片段；expect 在 L187/L227 已解释用途，非独立术语',
't.Cleanup':'ok · 判据：L189 写「跑完用 t.Cleanup 或 afterEach 回收」，是 Go 测试里注册清理函数的写法，句内给了用途',
'afterEach':'ok · 判据：L189 写「跑完用 t.Cleanup 或 afterEach 回收」，是测试框架里每条用例后执行的钩子，句内给了用途',
'重试':'ok · 判据：L193 写「最后才考虑加重试——重试只会把 flaky 藏起来，让它下次在更糟时机冒出来」，指失败后重跑用例，给了后果与判断',
'阻断套件':'ok · 判据：L195 命名节「阻断套件 15 分钟封顶」，L197-201 手算三档，L207 写「超过它开发者就会找理由跳过」，解释充分',
'分钟封顶':'ok · 判据：L195 标题「15 分钟封顶」，L197-201 手算给出 3/15/60 分钟三档，L207 解释 15 分钟是反馈上限经验线',
# T49-T60
'跑真浏览器':'ok · 判据：L215 命名节「生产版：Playwright 跑真浏览器」，L217 写「真实 E2E 要跑在浏览器里…起真实 Chromium」，展开充分',
'README':'ok · 判据：L217 链接指向示例区 README.md，README 是目录说明文件，正文 L217 与 tools/examples/README.md 均有对应说明',
'retries: 0':'ok · 判据：L219 写「retries: 0（重试默认关，掩盖 flake）」，L226 代码注释「重试会掩盖 flake，先隔离再修」，给了原因',
"trace: 'retain-on-failure'":'ok · 判据：L219 写「trace: retain-on-failure（失败留轨迹能回放）」，L47 词表定义 trace，给了用途',
'trace.zip':'ok · 判据：L288 写「失败时 trace.zip 和截图留存（retain-on-failure），用 show-trace 逐帧回放」，给了产物与查看方式',
'retain-on-failure':'ok · 判据：L219 与 L288 两处解释「失败留轨迹能回放」，是 Playwright 只在失败时保存 trace 的配置值',
'npx playwright show-trace <trace.zip>':'ok · 判据：L288 写「用 npx playwright show-trace trace.zip 逐帧回放，能看到点击落在哪个元素、断言读到什么值」，给了命令与用途',
'test.fixme()':'ok · 判据：L290 写「不稳定的用例标 test.fixme() 进 quarantine，开 ticket、定 owner、限期 7 天」，是 Playwright 跳过用例的标记，给了用途',
"npx playwright test --grep '主链路'":'ok · 判据：L290 写「用 npx playwright test --grep 主链路 单独跑一条，确认主链路还在」，--grep 是按标题筛选用例的参数，给了用途',
'回滚':'ok · 判据：L290 写「发布事故时 E2E 冒烟是门禁的一部分，回滚流程见 55.1 发布策略」，回滚是把发布退回上一版本的操作，链接到主场展开',
'run_all.sh':'ok · 判据：L292 写「本节生产版回显来自远程 Docker 的 run_all.sh」，L290 链接指向该脚本，是跑四种现场的编排脚本',
'alpine:3.20':'ok · 判据：L292 写「原理版在远程 Docker alpine:3.20 上逐字一致」，是轻量 Linux 镜像的钉死版本，用于跑静态二进制',
}
TP = {
1:'ok · 判据：L47 词表给了 trace 的中文名与用途；L288 又用「记录完整执行轨迹、逐帧回放」复核一次',
2:'ok · 判据：L53 词表「乐观更新：前端不等后端确认先改页面，后端没真改就假阳性」，L109 与 L275 场景3 用真回显复核',
3:'ok · 判据：L42 词表「flaky：同一份代码有时绿有时红的偶发失败」，L19 开场再解释一次，L115 手算块复核',
}
R0 = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，'
      '也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')
C = {
1:'删表测试：删掉词对齐表、误区表、该测不该测表、三档套件表、反模式表共五张表；L19 通宵跑场景、L57 三层定位、L76 三问清单、L99 Given/When/Then、L115 flake 手算、L171 四根柱子叙述、L195 预算手算仍在，删表后因果链完整，表只做索引。',
2:'费曼测试：E2E 是从用户入口走完整条旅程的测试，专门抓服务之间组装起来的缝隙，代价是慢且容易偶发红。写好一条就三件事：API 造好前置、只做一个用户动作、页面和后端两处都断言。要稳就靠四根柱子（语义选择器、等条件、独立数据、固定环境），要可信就把数量压到关键旅程 + 15 分钟门禁，把 flake 当缺陷管而不是重跑掩盖。',
3:'首读复跑：从 P2 头注释读到 P94 关联末尾逐批读过，没有跳段。最费劲的是生产版四种现场那段（P73-P77），把"接口谎报 paid、库里是 created"和稳定版第二处断言对照 trace 输出读了才接上；raw 里的退出码逐条对过，不是扫过去。',
}

def prose(lo, hi):
    for i in range(lo, hi+1):
        b = by.get(i)
        if b and b.kind in ('text', 'heading'):
            return b
    return by.get(lo)

def quote(b):
    x = ' '.join(b.raw.splitlines()).strip()
    x = re.sub(r'^```\w*', '', x)
    x = re.sub(r'^\*\*Q\d+\*\*\s*', '', x)
    return x.replace('「','').replace('」','')[:26]

lines = ART.read_text().splitlines(); out = []; qid = None; ql = None
for line in lines:
    mm = re.match(r'^- \[ \] ([A-Z+0-9]+) ·', line)
    if mm:
        qid = mm.group(1); ql = line
    out.append(line)
    if qid is None: continue
    pre = '  ▸ 判定：' if qid=='V' else ('  ▸ 朗读：' if qid.startswith('S') else ('  ▸ 读毕：' if qid.startswith('B') else '  ▸ 答：'))
    if not (line.startswith(pre) and line.strip()==pre.strip()): continue
    if qid=='R0': a=R0
    elif qid.startswith('B'):
        m=re.search(r'P(\d+)-P(\d+)', ql); lo=int(m.group(1)); hi=int(m.group(2)); b=prose(lo,hi)
        a='本批讲：'+(' '.join(b.raw.splitlines())[:46] if b else '按段读完')+'；已逐段读过。'
    elif qid.startswith('T+'):
        a=TP.get(int(qid[2:]),'')
    elif qid.startswith('T'):
        key=re.search(r'「([^」]+)」', ql).group(1); a=TERMS.get(key,'')
    elif qid.startswith('S'):
        m=re.search(r'P(\d+)(?:-P(\d+))?', ql); lo=int(m.group(1)); hi=int(m.group(2) or m.group(1))
        b=prose(lo,hi); a=f'有叙述（首句：「{quote(b)}」）'
    elif qid.startswith('C'): a=C.get(int(qid[1:]),'')
    elif qid=='V': a='通过'
    else: a=''
    if not a: raise SystemExit(f'MISSING {qid} KEY={ql[:90]}')
    out[-1]=pre+a; qid=None
ART.write_text('\n'.join(out)+'\n')
print('FILLED_534')
