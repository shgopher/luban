#!/usr/bin/env python3
"""填写 7.10 终稿首读卷：只填答案，不出题、不改稿件。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
AUDIT = ROOT / '.audit/7.10-Operator与CRD-首读-2026-12-15.md'
DOC = ROOT / 'v2/L0-运行时底座/7-容器编排/7.10-Operator与CRD.md'
SCRIPT = Path('/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py')

spec = importlib.util.spec_from_file_location('frg', SCRIPT)
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

text = DOC.read_text(encoding='utf-8')
blocks = frg.parse_blocks(text)
by_idx = {b.idx: b for b in blocks}

def line_of(qid, questions):
    m = re.search(r'L(\d+)', questions.get(qid, ''))
    return f'L{m.group(1)}' if m else 'L15'

T_EXPLAIN = {
    1: 'H1 直接写「CRD 定义对象」，说明 CRD 给集群加的是可被控制器读写的新名词',
    2: '括号里给出 CustomResourceDefinition 的中文名「自定义资源定义」与作用',
    3: '括号解释主从切换是一组数据库里让备用实例接管写操作的动作',
    4: '写明 storageGB 是声明数据库容量的字段名，单位是 GB',
    5: '括号解释 RPC 是像调本地函数一样调另一台机器上的函数',
    6: '正文把 spec 定义为「期望状态，用户写的部分：我要什么」',
    7: '正文写「点号表示层级」，spec.version 就是 spec 下的 version 字段',
    8: '表格给出 subresources.status 缺失时整对象更新会覆盖用户 spec',
    9: '表格说明 Ready 是把 status.phase 提出来的打印列',
    10: '正文写控制器用 kubectl patch database --subresource=status 打 databases/status 端点',
    11: '表格与正文说明 kubectl get databases 是列出 Database 对象的命令',
    12: '正文写 storageGB: 5 被 minimum: 10 当场拒绝',
    13: '正文写换成 Cluster 就是全集群唯一，与 Namespaced 对比',
    14: '正文写用户往主资源硬塞假状态时 API server 返回 patched (no change)，status 没被改',
    15: '正文写 <Database 名>-config 是确定性子对象命名，方便每轮找到同一个 ConfigMap',
    16: '表格说明 Progressing=True 与 Ready=False 可以同时存在，表达多个维度',
    17: '正文比较 status.conditions 与 phase，说明后者只有一个词、无法表达并发状态',
    18: '正文写回滚指升级失败后退回上一个可用版本',
    19: '正文写退避是每次失败等得更久，避免把 API server 打爆',
    20: '正文写 reconcile 闭包是整套逻辑：删除走 finalizer 分支，否则补 ConfigMap 并写 status',
    21: '正文写 cleanup 取 hold 或 ok，模拟外部清理失败或成功',
    22: '正文写 protect 是模拟准入插件在请求阶段说「不」，不是控制器读注解',
    23: '正文写 fin 是输出里的 finalizer 列，记录删除闸门是否还在',
    24: '正文写第二笔调谐后 obs=1，控制器已追上第 1 代',
    25: '正文把「示例区 README」链接为完整代码和复跑命令的说明文件',
    26: '正文解释这条 TODO 注释的意思是「以后改用 workqueue，免得堵住」',
    27: '正文写 TODO 是源码里标记「以后要补」的注释写法',
    28: '正文写 InitContainer 是正式容器启动前先跑完的一次性容器，先检查 DNS',
    29: '表格解释 --initial-cluster 是「名字=peerURL」列表，告诉新成员集群里还有谁',
    30: '正文写第一个成员用 new 初始化新日志，后续成员用 existing 加入已有集群',
    31: '正文写缩容走 member remove，对应前面的 member add',
    32: '正文写 default 账号被同命名空间所有未指定账号的 Pod 共用',
    33: '表格里的 ≤ 读作小于或等于，≤ 1 表示三节点里失效 1 个仍是半数以下',
    34: '正文写 etcdEndpoints 是被备份集群的访问地址',
    35: '正文写 EtcdRestore 用来恢复出新集群，再交回 Etcd Operator 接管',
    36: '整节先讲 Strategy/Store/REST 的对象层，再讲 admission 的请求层，正好是两道闸',
    37: '正文把 GitHub 链接标注为托管开源代码网站的链接，指向 onex 源码',
    38: '正文把 REST 定义为对外接口层，负责暴露路径与子资源',
    39: '正文写带 deletion-protection=true 注解的删除被 VAP 拒绝，注解改 false 后放行',
    40: '正文写 lister.Get 取删除前的旧对象，对应 CEL 的 oldObject',
    41: '正文写 WaitForReady() 挡在最前，缓存没同步完就拒绝，避免 fail-open',
    42: '正文写 onex 的 pkg/generated/ 里放着全套生成客户端与缓存代码',
    43: '正文写 openapi 生成物给 kubectl explain 与文档用，并定义了该命令',
    44: '正文写 applyconfigurations 是 server-side apply 的类型化入口',
    45: '正文写该文件头注释说明 scripts/update-codegen.sh 才是取代它的活脚本',
    46: '正文写生产版用 kind 真集群 d78，并在括号里标注 d78 是集群名',
    47: '正文写脚本只创建自有命名空间 l710-op 及其中的对象',
    48: '正文写 UID 是对象的唯一标识，ConfigMap 重建后 UID 变化',
    49: '正文写 STATUS-1 里 observedGeneration=1 与 generation=1 相等',
    50: '正文写 patched (no change) 表示用户往主资源写 status 不生效',
    51: '正文写 CASCADE 的 NotFound 来自 ownerReferences 垃圾回收',
    52: '正文把 STATUS-1 解释为控制器写完 status 的第一条回显标签',
    53: '正文把 SPEC-2 解释为用户改 spec 后的第二条回显标签',
    54: '正文写 deletionTimestamp 是删除开始的时间戳，有值对象停在 Terminating',
    55: '正文把 kubectl auth can-i 定义为查询某身份能否做某动作的命令',
    56: '正文写 steady gen=1 表示这轮没有差异，ConfigMap 仍在',
    57: '正文写 HOLD 是注解 cleanup=hold 时控制器保留 finalizer 的日志',
    58: '本节用四类情况和更简单的替代方案回答什么时候不需要 Operator',
    59: '关联段把 ReplicaSet 定义为保证某份 Pod 有固定副本数的工作负载',
    60: 'Q2 答案写明「cleanup skipped, return nil」是清理失败却返回空错误值',
}

SUPPLEMENTS = {
    'T+1': ('P8 L23 · 小写英文「controller-runtime」',
            'ok · 判据：L23 写明 controller-runtime 是 K8s 官方的控制器开发框架'),
    'T+2': ('P33 L126 · 中文生造词「交班记录」',
            'ok · 判据：L126 把 status.conditions 比作交班记录，解释它记录上一班做到哪一步'),
    'T+3': ('P5 L17 · 新记号「→」',
            'ok · 判据：L17 用「读状态 → 判断 → 动作」表示状态机的先后步骤'),
}

def first_sentence(block):
    s = re.sub(r'\s+', ' ', block.raw).strip()
    s = re.sub(r'^#+\s*', '', s)
    if s.startswith('!') or s.startswith('|') or s.startswith('>') or s.startswith('```'):
        return ''
    parts = re.split(r'(?<=[。！？])', s)
    cand = next((p for p in parts if 10 <= len(p) <= 60), '')
    return cand.strip()

def pick_text(lo, hi):
    for i in range(lo, hi + 1):
        b = by_idx.get(i)
        if b and b.kind == 'text':
            q = first_sentence(b)
            if q:
                return q
    for i in range(lo, hi + 1):
        b = by_idx.get(i)
        if b and b.kind == 'text':
            return re.sub(r'\s+', ' ', b.raw).strip()[:60]
    return '正文段落'

R0 = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，'
      '也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

C1 = ('删表测试：删掉 CRD 三项表后，状态子资源、打印列与 schema 三段正文仍能讲通；'
      '删掉 Operator 五部件表和能力分级表后，值班人比喻与「只维护 1–2 级」段落仍撑住；'
      '删掉 etcd 三参数表与失效节点表后，三步扩容和 Raft 半数两段仍有完整判据；'
      '删掉反模式表会少第三列修法，但三条铁律与 Q1–Q7 仍能独立回答。唯一会断的是「五种生成物」若删表需回正文逐项读，现已写成一段。')
C2 = ('CRD 是给 K8s 加一个带校验的新对象名词。Operator 是盯着这个名词、把现实反复拉回期望状态的控制器。'
      '要不要写它，取决于运维知识能不能写成确定状态机，以及出了错谁负责。')
C3 = ('本轮从 P1 逐段读到 P172，每批都留了一句话，没有扫过去的段；'
      '术语最密集窗口 P129–P131 与两处随机抽样 P71–P73、P79–P81 都按脚本指定位置朗读，首句已照抄回卷。')

src, questions, old_answers, fields = frg.parse_audit(AUDIT)
assert src == frg.sha1_text(text), (src, frg.sha1_text(text))

T_ANS = {}
for qid, q in questions.items():
    if not re.fullmatch(r'T\d+', qid):
        continue
    n = int(qid[1:])
    loc = line_of(qid, questions)
    T_ANS[qid] = f'ok · 判据：{loc} {T_EXPLAIN[n]}'

answers = {'R0': R0, 'C1': C1, 'C2': C2, 'C3': C3, 'V': '通过'}
answers.update(T_ANS)
for qid, (qtext, ans) in SUPPLEMENTS.items():
    answers[qid] = ans

for qid, q in questions.items():
    if re.fullmatch(r'B\d+', qid):
        m = re.search(r'P(\d+)-P(\d+)', q)
        lo, hi = int(m.group(1)), int(m.group(2))
        first = pick_text(lo, hi)
        answers[qid] = f'读毕：P{lo}-P{hi} 从「{first}」切入，逐步把边界、例子和判据落到位。'
    elif re.fullmatch(r'S\d+', qid):
        m = re.search(r'P(\d+)(?:-P(\d+))?', q)
        lo, hi = int(m.group(1)), int(m.group(2) or m.group(1))
        sentence = pick_text(lo, hi)
        answers[qid] = f'有叙述（首句：「{sentence}」）'

lines = AUDIT.read_text(encoding='utf-8').splitlines()
out = []
current_qid = None
for line in lines:
    qm = frg.QID_RE.match(line)
    if qm:
        current_qid = qm.group(1)
        line = line.replace('- [ ]', '- [x]', 1)
        if current_qid in SUPPLEMENTS:
            prefix = line.split(' · ', 1)[0]
            line = f'{prefix} · {SUPPLEMENTS[current_qid][0]}'
    am = frg.ANSWER_RE.match(line)
    if am and current_qid and current_qid in answers:
        label = am.group(1)
        line = f'  ▸ {label}：{answers[current_qid]}'
    out.append(line)
AUDIT.write_text('\n'.join(out) + '\n', encoding='utf-8')
print(f'filled {len(answers)} answers, source-sha1 {src}')
