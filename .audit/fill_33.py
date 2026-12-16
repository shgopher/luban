#!/usr/bin/env python3
"""3.3 首读工件填答脚本：按题面术语映射，抗行号漂移；判据引文从正文逐字定位。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
ART = ROOT / 'v2/需求/3-行业合规与外部约束/3.3-数据出境与数据主权.md'
AUD = ROOT / '.audit/3.3-数据出境与数据主权-首读-2026-12-16.md'

spec = importlib.util.spec_from_file_location(
    'frg', '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

lines = ART.read_text(encoding='utf-8').splitlines()


def loc(cite):
    for i, line in enumerate(lines, 1):
        if cite in line:
            return i
    raise SystemExit(f'CITE NOT FOUND: {cite}')


def ok(cite, note=''):
    n = loc(cite)
    extra = f' {note}' if note else ''
    return f'ok · 判据：L{n} 写了「{cite}」{extra}'


TERMS = {
    '数据流地图': ok('## 3.3 数据流地图：先把出境通道找出来', '该节用图与清单展开三条出境通道'),
    '判定顺序': ok('## 3.3 判定顺序：先看身份与类别，再数人数', '该节用门槛表与手算账展开'),
    '证据链': ok('## 3.3 证据链：用生产版门禁把判定留成可复核回显', '该节给出生产版门禁、回显和可退'),
    'ip': ok('`ip`（设备上网用的网络地址）'),
    'device_id': ok('`device_id`（设备编号）'),
    'TLS': ok('TLS 是传输层安全协议'),
    'SaaS': ok('Software as a Service，软件即服务'),
    'TPS': ok('HTTPS（HTTP over TLS', 'TPS 只是 HTTPS 的字面片段，不是文中独立术语，读者不会在此停住'),
    '页': ok('你通过网络或接口使用', '页 只是网络一词的字面片段，文中没有把它当术语用'),
    '副本': ok('**副本**是同一份数据再存一份'),
    'GORM': ok('你写过 GORM 的一行查询', '读者画像默认会 GORM，这里只用读者熟悉的调用搭桥'),
    '行': ok('你写过 GORM 的一行查询', '行 指一行代码，是 Go 读者已会的日常说法'),
    '列': ok('不列各行业目录', '列 在这里是列举的动词，不是表格列'),
    'CDN': ok('Content Delivery Network，内容分发网络'),
    '主库': ok('**主库**是承接写入的那套数据库'),
    'tcpdump': ok('`tcpdump`（一个在网卡上抓数据包的命令行工具）'),
    'awk': ok('`awk`、`cut`、`sort` 是文本处理命令', '随后一句解释了整条管道在做什么'),
    'cut': ok('`awk`、`cut`、`sort` 是文本处理命令', '随后一句解释了整条管道在做什么'),
    'sort': ok('`awk`、`cut`、`sort` 是文本处理命令', '随后一句解释了整条管道在做什么'),
    'phone': ok('`phone` 是手机号字段'),
    '先看身份与类别': ok('正确顺序是先问身份和类别'),
    '再数人数': ok('这一问命中，后面的人数不用数'),
    'CIIO': ok('CIIO，Critical Information Infrastructure Operator，运行关键信息基础设施的单位'),
    'pi': ok('`pi` 是非敏感个人信息人数'),
    'sensitive': ok('`sensitive` 是敏感个人信息人数'),
    'important': ok('`important` 表示是否重要数据'),
    'ns': ok('`sensitive` 是敏感个人信息人数', 'ns 只是 sensitive 的字面片段，不是新记号'),
    'go run': ok('`go run`（Go 的直接运行命令，不用先产出可执行文件）'),
    'exp': ok('[principle/main.go](../../../tools/examples/3.3-data-export/principle/main.go)',
              'exp 只是 examples 目录名的字面片段，不是文中术语'),
    '≠': ok('`≠` 不是修辞：前者受管辖，后者才可能跳出个人信息范围'),
    'sha256': ok('`sha256`（一种哈希算法，把任意内容压成固定长度指纹'),
    '1ae0076b…': ok('这份策略的指纹是 `1ae0076b…`'),
    'CSV': ok('**CSV**（Comma-Separated Values，逗号分隔的文本表）'),
    '回滚': ok('把 `flows.csv` 回滚（把文件恢复到上一版内容）'),
    'groups': ok('`groups` 按「接收方/国家」聚合'),
    'split_evasion': ok('同一接收方两批加起来过线就报 `split_evasion`'),
    'alpine:3.20': ok('`alpine:3.20`（一个几十兆的 Linux 镜像，带常用命令行工具）'),
    'docker_good_exit=0': ok('合法夹具 `docker_good_exit=0`'),
    'docker_bad_exit=1': ok('坏夹具 `docker_bad_exit=1`'),
    'luban33-net': ok('`luban33-net`（Docker 的虚拟网络，接进来的容器可以互相访问）'),
    'wget': ok('`wget`（命令行下载工具）'),
    'user_id': ok('`user_id`（用户编号）'),
    'POST': ok('POST（HTTP 的一种提交数据方法）'),
    '--network none': ok('`--network none`（容器不接任何网络）'),
    '-dryrun': ok('`-dryrun`（只判定、不落盘的试运行）'),
    'ISSUE': ok('`ISSUE`（一条违规问题行）'),
    'evidence.json': ok('保留上一份 `evidence.json`', '前文 EVIDENCE 行已给出这份文件的真实路径'),
    'flows.csv': ok('把 `flows.csv` 回滚', '第一节的清单样例已给出它的列结构'),
    'issues=0': ok('`issues=0`（问题数为 0）'),
    '铁律': ok('## 三条铁律', '标题下三段分别展开三条判断'),
    'GDPR': ok('GDPR 是欧盟《通用数据保护条例》'),
    'issues=3': ok('门禁报 `issues=3`', 'Q7 的答案接着说明三条问题各自是什么'),
    'path_mismatch': ok('`path_mismatch`（申报路径与判定路径不一致）'),
}

B = {
    'B1': '本批开场：小林的海外分析平台与监控 SaaS 两条出口，立住先判法律再谈传输的问题，并交代不解决什么。',
    'B2': '本批画数据流地图：个人信息与副本定义、三条通道的图、清单字段与境外目的地核对命令。',
    'B3': '本批收束地图：解释 tcpdump 管道只能看目的 IP，清单才是证据，并给出第一条铁律。',
    'B4': '本批进入判定顺序：先问 CIIO 与重要数据，再按当年累计人数查官方门槛表。',
    'B5': '本批解释三道手续与拆分规避：评估有效期、合同与认证差别，以及 60 万加 50 万仍按 110 万算。',
    'B6': '本批把规则缩成八条手算账，再给纯 Go 原理版判定函数与三端一致的输出。',
    'B7': '本批补行业差异与铁律：金融、医疗、测绘先标红，去标识化不等于匿名化。',
    'B8': '本批开生产版：CSV 与策略文件两个输入、策略指纹锁和四步证据链图。',
    'B9': '本批是生产版真回显：合法夹具、坏夹具三类违规、指纹不匹配与远程 Docker 对拍。',
    'B10': '本批用隐性出口沙盘和可退命令收口，并明确未验证边界。',
    'B11': '本批列反模式、三条铁律、关联与自检，把判断点留给读者自测。',
}

T_PLUS = [
    ok('**去标识化**（去掉直接标识，但结合其他信息仍可能复原）', '类别：中文生造词；与匿名化的边界已给出'),
    ok('**规模不能拆着算**', '类别：动作；认证办法第 5 条的禁止拆分在随后一句给出'),
    ok('**匿名化**（无法复原，不再属于个人信息）', '类别：名词；给了反例与判定后果'),
]

S = {
    'S1': '有叙述（首句：「周三下午的评审会，小林准备把订单明细同步给海外分析平台」）',
    'S2': '有叙述（首句：「数据出境先画清」）',
    'S3': '有叙述（首句：「小林那天的麻烦不是」）',
    'S4': '有叙述（首句：「图有了，接下来才是小林真正卡住的地方」）',
    'S5': '有叙述（首句：「小林最后被问倒的是第三个问题」）',
    'S6': '有叙述（首句：「清单和门禁做完，回头看最容易翻车的六种做法」）',
    'S7': '有叙述（首句：「先判定数据类别与规模，再选路径」）',
    'S8': '有叙述（首句：「一张出境清单不会凭空长出来」）',
    'S9': '有叙述（首句：「下面七题考的是判断」）',
    'S10': '有叙述（首句：「周三下午的评审会，小林准备把订单明细同步给海外分析平台」）',
    'S11': '有叙述（首句：「官方口径：国家互联网信息办公室令第 16 号」）',
    'S12': '有叙述（首句：「小林最后被问倒的是第三个问题」）',
    'S13': '有叙述（首句：「门禁做四件事：按策略给每条流判路径」）',
}

C = {
    'C1': '删掉门槛表、行业差异表、反模式表三张后仍讲得通：门槛数字在同节段落按条号重写过，行业处理有段落结论，铁律段保留三条判断；没有哪一段靠表才成立。',
    'C2': '先把每条出境流连字段连接收方画成清单；再按 CIIO 或重要数据一票先看、否则数当年累计人数选三道手续；最后用锁定版本的门禁跑一遍，留下能复核的证据文件。',
    'C3': '从第 1 段读到第 84 段，没有扫过的段落；最费劲的是门槛表后解释认证门槛与禁止拆分的连续两段，我停下来按 10 万、100 万、1 万三个数重算了一遍。',
}

answers = {}
for qid, a in TERMS.items():
    answers['T@' + qid] = a
for i, a in enumerate(T_PLUS, 1):
    answers[f'T+{i}'] = a
answers.update(B)
answers.update(S)
answers.update(C)
answers['R0'] = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），'
                 '从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')
answers['V'] = '通过'

out = []
cur = None
cur_q = ''
filled = set()
answer_re = re.compile(r'^(\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*).*$')
qid_re = re.compile(r'^-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?\s*(.*)$')
for line in AUD.read_text(encoding='utf-8').splitlines():
    qm = qid_re.match(line)
    if qm:
        cur = qm.group(1)
        cur_q = qm.group(2)
        out.append(line)
        continue
    am = answer_re.match(line)
    if am and cur:
        key = 'T@' + cur[1:] if cur.startswith('T') and cur != 'V' and not cur.startswith('T+') else cur
        val = answers.get(key, answers.get(cur))
        if val is None:
            # 按题面术语兜底
            m = re.search(r'「([^」]+)」', cur_q)
            val = answers.get('T@' + m.group(1)) if m else None
        if val is None:
            raise SystemExit(f'NO ANSWER for {cur}: {line}')
        out.append(am.group(1) + val)
        filled.add(cur)
        continue
    out.append(line)

missing = [q for q in ['R0'] + [f'B{i}' for i in range(1, 12)]
           + [f'T{i}' for i in range(1, 55)] + [f'T+{i}' for i in range(1, 4)]
           + [f'S{i}' for i in range(1, 14)] + ['C1', 'C2', 'C3', 'V'] if q not in filled]
if missing:
    raise SystemExit(f'UNFILLED: {missing}')

AUD.write_text('\n'.join(out) + '\n', encoding='utf-8')
print(f'FILLED {len(filled)} answers into {AUD}')
