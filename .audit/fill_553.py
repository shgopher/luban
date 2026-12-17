# -*- coding: utf-8 -*-
"""填 55.3 首读工件：按 qid 填答案，不改题目。"""
import re
from pathlib import Path

AUD = Path('/Users/shgopher/Desktop/family/luban/.audit/55.3-回滚设计-首读-2026-12-17.md')

R0 = 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。'

B = {
 'B1':'开场用周五 20:10 小陈 undo 后仍 500，点出换镜像只动代码层、状态没退，并给出四层判断与不讲的边界。',
 'B2':'声明读者只需 Go/GORM 基础，先对齐术语表，再按流量层展开四层可逆性的第一层。',
 'B3':'讲功能、制品、数据三层，文字图与表给出顺序、耗时和可逆性，收在「上面层能止住就别动下面」。',
 'B4':'用窗口解释制品保留、配置保留、contract 三条线，给时间轴和资源保留表。',
 'B5':'提出发布前就绪检查，先手算 A/B/C，再定 WARN 不阻断、FAIL 拦人的规则。',
 'B6':'补输入来源与 WARN 签字，给 Go 核心代码、远程 Docker 环境与 A/B/C 真实回显。',
 'B7':'从回显读出 A/B/C 的判据，说明退出码 1 是预期；转生产版，用 k3s 建 2 副本 Deployment。',
 'B8':'观察 rollout status 等待、update 5 秒与 undo 12 秒，用镜像回显证明真回退，再给两条失败路径。',
 'B9':'解释失败路径与清理边界、标三项未验证；反模式节开头说明每条给改法。',
 'B10':'反模式三列表、关联导航叙述与自检 Q1，链接前都先解释关系。',
 'B11':'自检 Q2 到 Q6 考判断，答案带判据，覆盖开关、digest、失败路径、演练时间与 down 脚本。',
 'B12':'最后一条答案收口：数据库 down 不是回滚，先停写再补偿或恢复备份才是数据层退路。',
}

T = {
 'T1':'ok · 判据：L11 标题点名「回滚设计」，L15 给「按四层逐层退到已知可用状态」，L58/L89/L120/L212 四个同名 H2 展开',
 'T2':'ok · 判据：L58 同名 H2「四层可逆性」，L80 表列各层可逆性，L85 铁律说明上面层优先',
 'T3':'ok · 判据：L89 同名 H2，L91 定义窗口是「几条线里最早到的那一条」，L98 时间轴给 contract 线',
 'T4':'ok · 判据：L212 同名 H2 含「演练与清理」，L214 声明集群与命名空间边界，L295-L298 给清理和未验证项',
 'T5':'ok · 判据：L15 写「回滚不是把部署反向执行一遍，而是按流量→功能→制品→数据逐层退到已知可用状态」，给出动作和结果',
 'T6':'ok · 判据：L15「反向执行一遍」里的「执行」是普通动词；L35 词表把 rollback 定义为切回已知可用状态，非表格行术语',
 'T7':'ok · 判据：L17 标题，L19 展开小陈执行 undo 后看板仍红、旧代码读 schema 42 报 500，场景落地',
 'T8':'ok · 判据：L19 写「三分钟后看板还是一片红」「旧代码一读就报 500」，即标题「订单还在」的具体故障',
 'T9':'ok · 判据：L19 给 kubectl rollout undo 完整命令，L39 定义 kubectl，L42/L43 定义 ReplicaSet 与 revision，L56 再提醒 undo 只回上一 revision',
 'T10':'ok · 判据：L27 写「见过一条 GORM 调用，比如 db.Where(...).First(&order)」，与读者画像一致，作为已会锚点',
 'T11':'ok · 判据：L39 写「kubectl｜跟 Kubernetes 说话的命令行工具｜kubectl get pods 看当前实例」',
 'T12':'ok · 判据：L41 写 Deployment 是描述「我要几个 Pod、用哪个镜像」的对象，并给 create deployment 例子',
 'T13':'ok · 判据：L44 写 digest 是镜像内容算出的哈希指纹，最小例子是 sha256:bbb',
 'T14':'ok · 判据：L27 声明读者会一点 GORM，GORM 是画像已会的搭桥锚点，无需在正文展开全称',
 'T15':'ok · 判据：L29 同名 H2，L30 说先花一张表对齐，L33 起逐词定义与最小例子',
 'T16':'ok · 判据：L38 写「写一次 replicas: 2，挂了一个 Pod 它再补一个」，数字与后果都在',
 'T17':'ok · 判据：L39 定义 kubectl 并给 kubectl get pods 看当前实例的最小例子',
 'T18':'ok · 判据：L42 写 ReplicaSet 是 Deployment 每次换镜像时新建的一组 Pod 副本，旧的那组会留下',
 'T19':'ok · 判据：L43 在 revision 定义里给 rollout history 例子，说明它列模板变更记录',
 'T20':'ok · 判据：L44 用 sha256:bbb 作为 digest 最小例子，说明同一 tag 可指向不同内容',
 'T21':'ok · 判据：L45 用 email 与 email_norm 展示 schema 42 / 41 的字段差异，读者知道 email 是字段名',
 'T22':'ok · 判据：L47 写「先同时保留 email 和 email_norm，回填后再删 email」，L68 写「等回填完成、旧写入停掉，再删旧列」，三步能对上',
 'T23':'ok · 判据：L48 给 disable-recommendation=false 立即停掉推荐位的例子，并定义 kill switch',
 'T24':'ok · 判据：L49 写「RPO / RTO｜恢复点目标 / 恢复时间目标：最多丢多少数据、最多停多久｜RPO 5 分钟、RTO 30 分钟」',
 'T25':'ok · 判据：L51 写「MTTR（Mean Time To Repair）｜平均修复时间：从故障发生到服务恢复的耗时」，给全称与白话',
 'T26':'ok · 判据：L53 写「TTL（Time To Live）｜缓存条目的存活时间，到点自动过期｜TTL=600s 表示十分钟」',
 'T27':'ok · 判据：L53 同句给英文全称 Time To Live 与中文白话，TTL 记号有例子，非新概念',
 'T28':'ok · 判据：L56 明确 rollout undo 只回到上一 revision，不是业务正确状态；L35 先定义 rollback 是切回已知可用状态',
 'T29':'ok · 判据：L58 同名 H2，L60-L68 按流量 / 功能 / 制品 / 数据推进，标题问题在正文落地',
 'T30':'ok · 判据：L68 写数据层动作「先停写、再补偿或恢复备份」，L92 又给「旧写入停掉，再删旧列」的过程，三步够用',
 'T31':'ok · 判据：L78 写「表只是索引」，这里的「表」指对照表，是日常用法，非新术语',
 'T32':'ok · 判据：L85 表格把 expand 与 migrate 并列，L47 定义 Expand-Contract 三阶段，L98 时间轴标 expand / migrate / contract',
 'T33':'ok · 判据：L89 标题点名这条线，L91 写「哪条先到，哪条就是这次的回滚窗口」，L98 把 contract 画成 NO-GO 线',
 'T34':'ok · 判据：L112 表写「≥ 回滚窗口」并说明 tag 会变、digest 不会，L124 用 45 ≥ 30 与 5 < 30 给具体数值',
 'T35':'ok · 判据：L120 同名 H2，L122 写「发布前真的去查」「输出 GO / NO-GO」，标题承诺落地',
 'T36':'ok · 判据：L122 把 PASS 列为检查器三态之一，L124 给「任一 FAIL 即 NO-GO，WARN 不阻断」，L132 说明 PASS 表示制品 / schema 通过',
 'T37':'ok · 判据：L122 定义 WARN 为警告态，L124 给 WARN 不阻断规则，L132 说它是人工签字入口',
 'T38':'ok · 判据：L122 定义 FAIL 为检查失败态，L124 给「任一 FAIL 即 NO-GO」规则，L183 回显 schema FAIL',
 'T39':'ok · 判据：L178 写「golang:1.24-alpine 里先 go build 再执行」，钉死版本并说明为何避用 go run',
 'T40':'ok · 判据：L177 给完整程序路径，L178 写「本机 go1.27.1 也跑过」，L27 也说明 Go 基础是读者已会',
 'T41':'ok · 判据：L178 说明本机 go run 会多一行 exit status 1，与远程回显明确区分',
 'T42':'ok · 判据：L212 同名 H2 含演练与清理，L214 声明版本与命名边界，L296-L298 写清理与未验证项',
 'T43':'ok · 判据：L214 写只操作自建 luban553 命名空间，L217 命令与 L295 清理都指同一名字',
 'T44':'ok · 判据：L233 写「created 不是关键，rollout status 两行等待说明命令返回与实例就绪隔着时间」',
 'T45':'ok · 判据：L233 解释 rollout status 要等 Pod 真换完；L217/L221 给命令与等待输出',
 'T46':'ok · 判据：L235 指 nginx:1.26-alpine 是新版本镜像，L241 回显 image_after_update=nginx:1.26-alpine',
 'T47':'ok · 判据：L235 写「Pod 处于 pending termination 时命令尚未返回成功」，说明旧副本待终止的状态',
 'T48':'ok · 判据：L235 给 SLA 的英文全称 Service Level Agreement 与中文「服务级别协议」，并说演练数字不能当生产承诺',
 'T49':'ok · 判据：L235 写「不能拿去当你的生产 SLA」，同句已给全称与白话，记号无需预知缩写',
 'T50':'ok · 判据：L255 写 image_after_update 与 image_after_undo 两行对照才叫证明回滚，前者新版本、后者旧版本',
 'T51':'ok · 判据：L259 写 get pods 能看到新 Pod 卡住、旧 Pod 仍在服务；L268 回显具体状态',
 'T52':'ok · 判据：L259 给 ImagePullBackOff 中文解释「Kubernetes 在镜像拉不下来时反复重试的状态」，L272 回显同名状态',
 'T53':'ok · 判据：L259 解释 ImagePullBackOff 是拉不下来时反复重试，因果是 tag 不存在→拉取失败→反复重试',
 'T54':'ok · 判据：L296 写「带业务逻辑的 MySQL / PostgreSQL 实例」，两者是数据库产品名，非缩写',
 'T55':'ok · 判据：L296 同上并列为数据库产品名，缺实例才未验证，不需展开缩写',
 'T56':'ok · 判据：L298 写「不能拿 undo 的耗时代替」四段演练记录；undo 指 L243 的 rollout undo',
 'T57':'ok · 判据：L308 反模式表写 down 常删列删数据，解决之道是先停写、再补偿或按 RPO 恢复备份',
 'T58':'ok · 判据：L309 写「消息重放」并给清理清单含「消息重放」，指回滚后消息再次被消费',
 'T59':'ok · 判据：L338 题干给 kubectl set image，L339 答案指向真实回显 final_image=nginx:1.27-alpine；命令在 L240 也出现',
 'T60':'ok · 判据：L338 题干给 rollout status --timeout=25s，L264-L266 真实回显「error: timed out waiting for the condition」EXIT=1',
}

TP = {
 'T+1':'ok · 判据：小写英文术语 rollout，L35 写「kubectl rollout undo 后旧 revision 重新接流量」，L60 又用「路由权重改回 0」解释其动作',
 'T+2':'ok · 判据：中文生造词「摘流」，L62 写「把新实例从服务列表里摘掉」，L73 时间线缩成「摘流」，读者能对上',
 'T+3':'ok · 判据：词表外动作「停写」，L68 写数据层「先停写、再补偿或恢复备份」，L92 写「旧写入停掉，再删旧列」，三步够用',
}

S = {
 'S1':'有叙述（首句：「典型场景是这样的：周五晚上 20:10，订单服务刚把 v1.3.0 放全量，错误率从 0.2% 跳到 12%。」）',
 'S2':'有叙述（首句：「回滚不是把部署反向执行一遍，而是按「流量 → 功能 → 制品 → 数据」逐层退到已知可用状态」）',
 'S3':'有叙述（首句：「典型场景是这样的：周五晚上 20:10，订单服务刚把 v1.3.0 放全量，错误率从 0.2% 跳到 12%。」）',
 'S4':'有叙述（首句：「上面那段里有几个词，后面每一层都会用到。」）',
 'S5':'有叙述（首句：「小陈那晚如果先停掉新功能，问题可能几秒就止住了；他直接退镜像，反而踩进了 schema 的坑。」）',
 'S6':'有叙述（首句：「窗口这个词容易听得抽象，换成小陈的问题就具体了。」）',
 'S7':'有叙述（首句：「知道了窗口，还得有人在发布前真的去查。」）',
 'S8':'有叙述（首句：「程序能判，还得证明命令真能把线上切回去。」）',
 'S9':'有叙述（首句：「前面几段都在讲怎么把回滚设计成可验证的动作，这里把最常见的错法列出来。」）',
 'S10':'有叙述（首句：「回滚这件事落在几条相邻的线上：怎么把新版本放出去、怎么把功能藏起来」）',
 'S11':'有叙述（首句：「Q1 旧实例还在、旧 digest 也在，但 schema 已经 contract。」）',
 'S12':'有叙述（首句：「两个提醒。第一，换镜像只改变「跑哪份代码」，不改变上面那些状态。」）',
 'S13':'有叙述（首句：「Q6 有人提议把数据库 down 脚本接到回滚按钮上，理由是这样一键全退。」）',
 'S14':'有叙述（首句：「知道了窗口，还得有人在发布前真的去查。」）',
 'S15':'有叙述（首句：「我见过一种反例：检查器把所有异常都报成 FAIL，结果每次发布都有人手动改配置绕过。」）',
}

C = {
 'C1':'删表测试：删 L33-L53 术语表、L80-L85 四层表、L110-L115 资源表、L126-L131 手算表、L304-L312 反模式表后，正文仍能用 L60-L68 四层叙述、L91-L98 窗口叙述、L122-L132 手算规则、L259-L283 生产回显解释讲通；表只做索引。',
 'C2':'第一，回滚是按流量、功能、制品、数据四层逐级退，越往下越慢越不可逆。第二，回滚窗口由制品保留、配置保留和 contract 三条线里最早到的那条决定，过了 contract 就别盲退。第三，发布前跑就绪检查把 FAIL 判成 NO-GO，出事时先摘流或关功能，再用 rollout undo 真回滚并验证四段时间。',
 'C3':'这一轮从 P2 标题读到 P90 最后一条自检答案，没有跳读。最费劲的是 P63-P66 生产版失败路径：坏 tag 时 set image 成功但 rollout status 超时、ImagePullBackOff 与旧 Pod 仍在服务要一起看，我回读 L259-L283 两遍才把「发布失败不等于回滚失败」对齐。',
}

V = '通过'

def fill(qid, ans, field='答'):
    global text
    pat = re.compile(r'(^- \[ \] ' + re.escape(qid) + r' ·[^\n]*\n)(\s*▸ ' + field + r'[:：])[^\n]*', re.M)
    def rep(m):
        return m.group(1) + m.group(2) + ' ' + ans
    text2, n = pat.subn(rep, text)
    if n != 1:
        raise SystemExit(f'fill {qid}: matched {n}')
    text = text2

text = AUD.read_text(encoding='utf-8')
fill('R0', R0)
for q, a in B.items(): fill(q, a, '读毕')
for q, a in T.items(): fill(q, a)
for q, a in TP.items(): fill(q, a)
for q, a in S.items(): fill(q, a, '朗读')
for q, a in C.items(): fill(q, a)
fill('V', V, '判定')
AUD.write_text(text, encoding='utf-8')
print('filled', 1 + len(B) + len(T) + len(TP) + len(S) + len(C) + 1, 'answers')
