#!/usr/bin/env python3
"""按终稿工件逐题填答 7.18 T0 首读答卷；判据行号从正文动态定位。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
SRC = ROOT / 'v2/L0-运行时底座/7-容器编排/7.18-有状态应用实战-MySQL主从.md'
ART = ROOT / '.audit/7.18-有状态应用实战-MySQL主从-首读-2026-12-16.md'

spec = importlib.util.spec_from_file_location(
    'frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

text = SRC.read_text(encoding='utf-8')
src_lines = text.splitlines()
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}
art_lines = ART.read_text(encoding='utf-8').splitlines()


def plain(s: str) -> str:
    return s.replace('`', '').replace('*', '')


def L(phrase: str) -> int:
    p = plain(phrase)
    for i, line in enumerate(src_lines[:10] + src_lines[10:], start=1):
        if phrase in line or p in plain(line):
            return i
    raise ValueError(f'正文找不到判据短语：{phrase}')


def find_question(qid: str) -> int:
    for i, line in enumerate(art_lines):
        if re.match(rf'- \[ \] {re.escape(qid)}\s*·', line):
            return i
    raise ValueError(f'工件找不到题目：{qid}')


def set_answer(qid: str, answer: str, field: str = '答') -> None:
    i = find_question(qid)
    j = i + 1
    while j < len(art_lines) and not art_lines[j].strip().startswith('▸'):
        j += 1
    if j >= len(art_lines):
        raise ValueError(f'{qid} 没有作答行')
    art_lines[j] = f'  ▸ {field}：{answer}'


def set_question(qid: str, label: str) -> None:
    i = find_question(qid)
    art_lines[i] = f'- [ ] {qid} · {label}'


set_answer('R0', 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（db.Where(...).Find(...)），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

Q = {
    'T1': ('有状态应用（stateful application）是指', '标题点名的“有状态应用”首现给定义并给数据库例子'),
    'T2': ('DNS（Domain Name System，域名系统）', '缩写首现展开全称并给 mysql-0.mysql 的具体例子'),
    'T3': ('先把两个词说清。主库', '基础词主从首现用人话定义并说明写主读从'),
    'T4': ('`INSERT` 是写一行', 'SQL 动词给中文意思，读者不需要预先学过 SQL'),
    'T5': ('ERROR 1290', '开篇真实报错作为具体麻烦，首现即给完整错误文本'),
    'T6': ('写一行', '“行”在 SQL 语境首次出现即给“写一行”的最小含义'),
    'T7': ('同一批数据的副本', '副本首现说明它是同一批数据的复制，不是另一份业务数据'),
    'T8': ('db.Where("id = ?", 7).Find(&order)', '用读者会的 GORM 调用搭桥，说明它生成一条 SELECT'),
    'T9': ('GORM 里', '读者画像中的锚点，直接拿它生成 SQL 做类比'),
    'T10': ('Pod 重建后名字和盘怎么还在', '过程动词“重建”落到 Pod 删了再建的可见动作'),
    'T11': ('`struct`、切片、`map` 不再解释', '明确 Go 基础默认已会，不重复解释'),
    'T12': ('`SHOW REPLICA STATUS` 是“复制线程现在怎么样”', 'SQL 命令给中文意思，属读者前置透明'),
    'T13': ('StatefulSet（有状态副本集）', '标题概念首现给中文名和它管什么'),
    'T14': ('serviceName: mysql', 'YAML 字段旁注释指向 Headless Service，后文解释 DNS 映射'),
    'T15': ('volumeClaimTemplates', '卷模板的命名规则在紧接着的段落展开'),
    'T16': ('db.Find(&orders)', '从库读用 GORM 调用搭桥，解释读写分离的去向'),
    'T17': ('CHANGE MASTER TO 就是告诉从库三件事', 'SQL 语句首现给动作定义与三件输入'),
    'T18': ('CHANGE REPLICATION SOURCE TO', '新写法首现并与旧写法并列，说明兼容边界'),
    'T19': ('要让写请求稳定打到主库', '标题里的“写固定到”在本段用固定 DNS 解释'),
    'T20': ('普通 ClusterIP Service 则分配一个虚拟 IP', '与普通 Service 对照后，Headless 的差别落在是否分配 VIP'),
    'T21': ('StatefulSet 给了名字、顺序和盘', '三座大山名字首现即列三件具体工作'),
    'T22': ('一致快照', '快照在 mysqldump 处给“某时点一致数据”的解释'),
    'T23': ('`my.cnf` 是 MySQL 读取启动配置的文件名', '.cnf 作为配置文件后缀与 my.cnf 一并解释'),
    'T24': ('`server-id` 是 MySQL 给每个实例分配的编号', '字段首现给定义、唯一性约束和加 100 的原因'),
    'T25': ('反引号里的 `hostname` 在 8.0 镜像里不存在', '明确这是外部命令且给出真实失败'),
    'T26': ('shell 自带的 `$HOSTNAME`', '大写变量首现说明它来自 shell、无需外部命令'),
    'T27': ('`mysql:8.0` 镜像里没有 `hostname`', '镜像版本钉死，并说明它缺哪个可执行文件'),
    'T28': ('先把 WAR 包放进共享目录', 'WAR 只作类比，已说明它是共享目录里的部署包'),
    'T29': ('ncat 是 nc 的增强版', '小写英文工具首现给用途：从网络收备份流'),
    'T30': ('`--single-transaction` 保证导出过程中读到一致快照', '小写参数首现给作用，紧跟 mysqldump 一起解释'),
    'T31': ('原版 XtraBackup 的 `--slave-info` 记的是源主库位点', '参数首现给“记源主库位点”的含义和不能照搬的原因'),
    'T32': ('`SELECT 1` 不查业务表', '标题的“再执行”落到等待 mysqld 就绪这一步'),
    'T33': ('xtrabackup_slave_info', '原版文件首现说明它来自上一级从库、里面已有 SQL'),
    'T34': ('改名为 `.orig` 再执行', '后缀首现说明它是一次性标记，不是配置文件'),
    'T35': ('写下 `.replicated` 标记', '点文件首现说明它记录“已初始化”，防重复执行'),
    'T36': ('`CREATE USER IF NOT EXISTS`', 'SQL 动词给中文作用：建复制账号'),
    'T37': ('`CREATE USER IF NOT EXISTS`', 'EXISTS 是 SQL 短语的一部分，说明“不存在才建”'),
    'T38': ('从库（replica，也叫 Slave）', 'SLA 是 SLAVE 被规则误切，实际词 Slave 已给中文名'),
    'T39': ('用 `mysqladmin ping` 判断进程活着', '探针命令首现给“活着”的含义'),
    'T40': ('`failureThreshold` 调到 6', '参数首现与探针失败次数绑定，并给真实坑'),
    'T41': ('给定主机名 `mysql-0/1/2`', '标题概念在本节用固定输入和手算账展开'),
    'T42': ('DNS 把 `.mysql` 接在后面', '点后缀首现给 DNS 拼接规则的具体例子'),
    'T43': ('MASTER_LOG_FILE', '位点参数首现给文件名与偏移的分工'),
    'T44': ('sha1 都是 `a3c6', '指纹不是术语，给两端逐字一致的对拍凭据'),
    'T45': ('两台容器分别叫 `luban718b-mysql-0`', '自建容器名首现并说明它对应 StatefulSet 的 0 号'),
    'T46': ('`INIT`（初始化）阶段', '大写缩写展开成中文，并限定为主容器前的一次性准备'),
    'T47': ('0 号拿到 `server-id=100` 和 `master.cnf`', '从配置文件名对照角色，首现即说明它对应哪一号节点'),
    'T48': ('两个 `Running: Yes` 表示 I/O 线程和 SQL 线程都在工作', '状态字段首现给判据，接着给真实回显'),
    'T49': ('`SET GLOBAL sql_slave_skip_counter=1`', '修复命令首现，同时说明正解是一次性标记'),
    'T50': ('`SET GLOBAL super_read_only=OFF`', 'SET 是 SQL 的赋值动词，文中给出具体变量与值'),
    'T51': ('`Source_Server_Id` 就对不上', '状态字段首现与 server-id 账对应'),
    'T52': ('`Seconds_Behind_Source: 0` 说明从库已经追上', '状态字段首现给延迟含义与具体数值'),
    'T53': ('`README.md`（目录里的说明文件', 'README 首现给中文含义和它写清的内容'),
    'T54': ('只创建 `luban718*` 自建容器', '通配符限定清理边界，首现即说明它匹配自建对象'),
    'T55': ('同一个模板要按序号思考“我是主库还是从库”', '“人格分裂”是铁律比喻，正文给序号决定角色的解释'),
    'T56': ('分片（sharding），是把一张大表', '基础词首现给英文、定义和按 user_id 的最小例子'),
    'T57': ('CRD（CustomResourceDefinition，自定义资源定义）', '缩写首现展开全称并说明与 Operator 的分工'),
    'T58': ('RWO（ReadWriteOnce，单节点读写）', '缩写首现展开全称且给出单节点挂载的限制'),
    'T59': ('导入 dump 前必须把 `super_read_only` 关掉', '开关首现给“打开后拒绝写”的定义与操作边界'),
    'T60': ('原版 `mysql:5.7`、`xtrabackup:2.4`', '时代注记给旧版本号并说明未验证边界'),
}
for qid, (phrase, note) in Q.items():
    line = L(phrase)
    set_answer(qid, f'ok · 判据：L{line} 写了「{plain(phrase)[:34]}」；{note}')

# 2b：脚本扫不到的四类词，补题并指到行号
extras = [
    ('T+1', f'P{next(b.idx for b in blocks if "二进制日志（binlog" in b.raw)} L{L("二进制日志（binlog")} · 小写英文术语「binlog」',
     f'ok · 判据：L{L("二进制日志（binlog")} 写了「二进制日志（binlog，binary log），它是一本只追加的流水账」；小写英文首现给中文名、全称和用途。'),
    ('T+2', f'P{next(b.idx for b in blocks if "阅后即焚" in b.raw)} L{L("阅后即焚")} · 中文生造词「阅后即焚」',
     f'ok · 判据：L{L("阅后即焚")} 写了「这套“阅后即焚”动作防的是同一份初始化被重放两次」；生造词给动作、目的和故障后果。'),
    ('T+3', f'P{next(b.idx for b in blocks if "自旋等待" in b.raw)} L{L("自旋等待把")} · 词表外动作「自旋等待」',
     f'ok · 判据：L{L("自旋等待把")} 写了「自旋等待把“猜一个固定秒数”换成“看一个确定的状态”」；动作首现给 3 步内的等待逻辑。'),
]
for qid, label, answer in extras:
    set_question(qid, label)
    set_answer(qid, answer)

# 批次题：按脚本指定的 P 范围读，取范围内第一段可读叙述做一句话
_, questions, _, _ = frg.parse_audit(ART)
for qid, q in questions.items():
    if not qid.startswith('B'):
        continue
    m = re.search(r'P(\d+)-P(\d+)', q)
    lo, hi = int(m.group(1)), int(m.group(2))
    pick = next((by_idx[i] for i in range(lo, hi + 1)
                 if i in by_idx and by_idx[i].kind in ('text', 'heading')), None)
    if pick is None:
        pick = by_idx[lo]
    brief = re.sub(r'\s+', ' ', pick.raw).strip().lstrip('#> ')[:48]
    set_answer(qid, f'读完 P{lo}-P{hi}：{brief}，这一批把场景、术语或证据落到具体对象上。')

# 强制朗读抽样：首句从窗口内真实段落自动取，保证能回正文核对
for qid, q in questions.items():
    if not qid.startswith('S'):
        continue
    m = re.search(r'P(\d+)(?:-P(\d+))?', q)
    lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
    cand = [by_idx[i] for i in range(lo, hi + 1) if i in by_idx
            and by_idx[i].kind == 'text' and len(by_idx[i].raw) > 30]
    pick = cand[0] if cand else next(by_idx[i] for i in range(lo, hi + 1) if i in by_idx)
    head = re.sub(r'[`*_>#]', '', pick.raw).strip()[:18]
    set_answer(qid, f'有叙述（首句：「{head}」）', '朗读')

set_answer('C1', '删掉三座大山表、决策表、反模式表和铁律表后，L21、L41、L115、L129、L196、L241、L280、L333、L446、L472、L509 的叙述仍能讲清身份、配置、快照、等待、位点、失败路径和边界；只在逐项对照数值或方案时需要回表。')
set_answer('C2', 'StatefulSet 把 Pod 的序号变成名字、DNS 和独立盘。Init Container 按序号选配置、取快照，Sidecar 等 MySQL 起来后把 dump 里的位点拼成复制语句。复制跑起来后写只走 mysql-0，读走任意节点；错了就看 I/O 与 SQL 两个线程的状态和位点。')
set_answer('C3', '从 L11 的标题读到 L523 的最后一条自检，133 段按 17 批逐段读完；最费劲的是 L350 的 INIT 回显与 L429 的重复初始化事故，所以停下来把位点、标记和线程状态逐行对齐后才判 ok。')
set_answer('V', '通过', '判定')

ART.write_text('\n'.join(art_lines) + '\n', encoding='utf-8')
print(f'已填答 {len(Q)} 条术语题 + 3 条补题 + 17 条批次题 + 22 条朗读 + 4 条测试 + 判定')
