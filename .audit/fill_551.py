# -*- coding: utf-8 -*-
"""填 55.1 首读工件：T 题按候选词匹配，其余按题号填。"""
import re
from pathlib import Path

AUD = Path('/Users/shgopher/Desktop/family/luban/.audit/55.1-发布策略-首读-2026-12-17.md')

T = {
 '发布策略': 'ok · 判据：L11 标题点名，L15 一句话给权衡，L17 起同名 H2，L25 写「新版本替换旧版本的路径选择」',
 '滚动': 'ok · 判据：L11 标题点名，L70 起同名 H2，L72 定义「逐台替换」，L78–L85 给配置',
 '蓝绿': 'ok · 判据：L11 标题点名，L99 起同名 H2，L101 定义「两套完整环境」并给切换命令',
 '金丝雀': 'ok · 判据：L11 标题点名，L123 起同名 H2，L125 用矿工金丝雀解释「先接一小部分流量」',
 '回滚': 'ok · 判据：L15 用它作权衡，L23 定义「把线上版本切回上一个已知可用的状态」，L110、L317、L386 给具体回滚动作',
 '页': 'ok · 判据：L19「同一张订单页」指浏览器页面，读者已会；不是术语，无需另解',
 'ns': 'ok · 判据：L21「instance」里的字母片段，同句给出中文「实例，一份正在运行的服务进程；在 Kubernetes 里叫 Pod」，不是独立记号',
 '行': 'ok · 判据：L21「正在运行」中的普通字，同句已定义「实例」，不是术语或量词',
 'GORM': 'ok · 判据：L27 写「见过一条 GORM 调用，比如 db.Where(...).First(&order)」，按读者画像 GORM 是已会锚点，且给了具体调用',
 '先拆掉四个想当然': 'ok · 判据：L41 标题点名，L43 叙述引入，L45–L50 四行表逐条拆，L52 给结论',
 '策略地图': 'ok · 判据：L54 标题，L56 四个问题，L58 决策图，L60–L66 text 图逐条分支',
 '一台台换': 'ok · 判据：L70 标题，L72 写「逐台替换：先更新一个实例…再更新下一个」，与标题同义',
 'replicas: 8': 'ok · 判据：L74 写「声明 replicas: 8」，同句解释「副本就是同一份服务的多个实例」',
 '副本': 'ok · 判据：L74 给「同一份服务的多个实例，像同一道菜做了八份」的定义与类比',
 'maxSurge': 'ok · 判据：L76 写「maxSurge 是 rolling 期间最多允许多起几个新 Pod」，L78–L85 配置给出值 1',
 'amount': 'ok · 判据：L93 举「接口字段从 amount 改成 totalAmount」，说明旧实例按 amount 读会报错，是具体例子不是新术语',
 'totalAmount': 'ok · 判据：L93 与 amount 并列出现，说明新版本字段改名导致旧代码读不到，语义由同句给出',
 '列': 'ok · 判据：L39 已定义 schema 是「有哪些表、每张表有哪些列」；L93 的「先加新列、再迁移数据、最后删旧列」是具体步骤',
 '两套环境': 'ok · 判据：L99 标题点名，L101 写「备两套完整环境：蓝色跑旧版本、绿色跑新版本」',
 '切流量': 'ok · 判据：L99 标题点名，L101 定义「流量切换就是改入口的转发目标」，并给 proxy_pass 例子',
 'proxy_pass http://blue_pool': 'ok · 判据：L101 写「把反向代理的配置从 proxy_pass http://blue_pool 改成 …green_pool」，L101 同句定义反向代理',
 'proxy_pass http://green_pool': 'ok · 判据：L101 与 blue_pool 并列给出切换后的目标，L317–L323 有切换前后真实回显',
 '金丝雀发布': 'ok · 判据：L123 同名 H2，L125 给定义「让新版本先接一小部分流量，盯着指标看」并解释名字来源',
 '先给一小撮人': 'ok · 判据：L123 标题点名，L125 写「先接一小部分流量」，L131 给 90/10 的具体流量图',
 '看指标再放量': 'ok · 判据：L123 标题点名，L125 定义放量是「逐步提高新版本拿到的流量比例」，L129 给错误率与 P99 的具体判据',
 'ms': 'ok · 判据：L129 写「P99 = 800 ms，意思是 100 个请求里最慢的那 1 个大约用了 800 ms」，给具体数值例子',
 'P99': 'ok · 判据：L129 定义为「把请求耗时从小到大排，第 99% 位置那次请求花的时间」，并用 800 ms 手算举例',
 '版本同时在线': 'ok · 判据：L141 标题点名，L143 写「两个版本都能跑…用户更喜欢哪个」，L147–L151 表给三策略的共存方式',
 '用数据判胜负': 'ok · 判据：L141 标题点名，L143 写「用埋点收集行为数据，到了样本量再判胜负」，L157–L161 给分组链路，L163 解释统计显著性',
 'hash/fnv': 'ok · 判据：L171 写「用 hash/fnv 把 userID 映射成 0 到 99 的固定数字」，并定义 FNV-1a 是哈希算法',
 'maxSurge=1': 'ok · 判据：L171 写「按 maxSurge=1、maxUnavailable=0 逐批替换」，L76 已定义该参数，L246–L270 给逐批输出',
 'maxUnavailable=0': 'ok · 判据：L171 同句给出，L76 定义「最多允许几个 Pod 暂时不可用」，L246–L270 输出显示总数不降到 8 以下',
 'go build -o checker main.go && ./checker': 'ok · 判据：L244 给完整命令与环境，L246–L270 贴真实回显，示例区 README 可重跑',
 '真跑起来': 'ok · 判据：L274 标题点名，L276 给真实产品版本与环境，L308–L390 给命令、回显、失败路径与回退',
 'nginx:1.27-alpine': 'ok · 判据：L276 写「镜像钉在 nginx:1.27-alpine」，同句给容器实际版本 1.27.5 与 digest',
 'nginx -v': 'ok · 判据：L276 写「容器里 nginx -v 报 nginx version: nginx/1.27.5」，L310 回显可核对',
 'sha256:65645c7b…': 'ok · 判据：L276 明确是拉取到的 image digest，L276 同句给完整前缀，属证据值不是术语',
 'blue_pool': 'ok · 判据：L278 定义 upstream 是「一组后端地址」的名字，并写「比如 blue_pool 指向蓝色容器」',
 'split_clients': 'ok · 判据：L278 定义为「Nginx 按字符串算哈希、把结果按比例分到不同 upstream 的指令」，L280–L287 给配置',
 'MD5': 'ok · 判据：L278 写「MD5（Message-Digest Algorithm 5，消息摘要算法第 5 版）」，给中文名、英文全称与用途',
 'lg': 'ok · 判据：L278「Message-Digest Algorithm 5」英文全称里的字母片段，不是独立记号；同句已定义 MD5',
 '/root/luban551-20261217/prod/': 'ok · 判据：L308 给远程工作目录，同句写「完整脚本见示例区 README」，属复现路径',
 'blue.conf': 'ok · 判据：L308 写「把 blue.conf 复制成 nginx.conf 挂载给路由容器」，L310–L315 给启动后回显',
 'nginx -t': 'ok · 判据：L308 用它做启动前校验，L310 给语法 ok 的真实回显，L366–L371 给写错时的失败回显',
 'raw/02-remote-nginx-setup-20261217.txt': 'ok · 判据：L308 括号里给原始回显文件指针，L310–L315 是其中关键行',
 'README': 'ok · 判据：L308「示例区 README」指 tools/examples/55.1-release-strategies/README.md，读者惯用；不是新术语',
 'raw/03-remote-strategies-20261217.txt': 'ok · 判据：L317 给文件指针，L319–L323 是蓝绿切换 before/after/rollback 的真实回显',
 '/canary': 'ok · 判据：L327 写「用 X-User 头请求 /canary」，L280–L287 配置里 location /canary 指向 split_clients 结果',
 'user1': 'ok · 判据：L327 写「user1 到 user60 扫了一遍」，L329–L346 给命中名单与 user1 三次重复结果，属示例 ID',
 'user60': 'ok · 判据：L327 给扫描范围 user1…user60，L331–L336 给 6 个命中用户，60 个里 6 个正好对应 10%',
 'green v2': 'ok · 判据：L348 写「user1 连问三次都是 green v2」并用它解释稳定分组，L329–L346 有原始回显',
 '/ab': 'ok · 判据：L350 写「同一个 X-User 走 /ab，50% 分组」，L280–L287 配置里 location /ab 指向 50% split_clients',
 'curl': 'ok · 判据：L384 写「curl（命令行发 HTTP 请求的工具）的退出码是 0」，首现即给中文用途',
 'rolling.yaml': 'ok · 判据：L392 写「滚动策略的生产清单在示例区 rolling.yaml」，并给 8 副本与两个参数，文件真实存在',
 'maxSurge: 1': 'ok · 判据：L392 同句给滚动清单参数，L76 已定义含义，L246–L270 给逐步输出',
 'maxUnavailable: 0': 'ok · 判据：L392 同句给参数，L76 定义，L392 还说明 kubectl 未验证的原因与条件',
 'kubectl': 'ok · 判据：L392 括号写「kubectl 是 Kubernetes 的命令行工具」，首现给用途',
 'raw/05-remote-kubectl-no-cluster.txt': 'ok · 判据：L392 给文件指针，说明无集群时 connection refused、rc=1，示例区有原始回显',
 'kubectl apply': 'ok · 判据：L392 写「kubectl apply 这一层标未验证 + 缺一个可连接的 Kubernetes 集群」，给明确边界与条件',
 '≥': 'ok · 判据：L392「建议 ≥2C4G」读作大于等于，读者小学已会；同句给具体资源建议 2C4G',
}

TP = {
 'T+1': '小写英文「instance」· 判据：L21 写「实例（instance，一份正在运行的服务进程；在 Kubernetes 里叫 Pod）」，小写英文首现即给中文与最小例子',
 'T+2': '中文生造词「稳定分桶」· 判据：L171 写「FNV-1a…把 userID 映射成 0 到 99 的固定数字，这个动作叫稳定分桶」，并有 L238–L242 手算表与 L246–L252 输出对齐',
 'T+3': '词表外动作「收敛」· 判据：L74 写「控制器…会让现实向它收敛，也就是一步步变成目标样子」，给了一句人话且 L91 手算 8→9→8 可跟',
}

B = {
 'B1': '标题与一句话定下权衡；周五事故开场，把共存窗口、部署与发布、回滚讲清，并声明前置与不解决什么',
 'B2': '先破除四条想当然；给策略地图四问和树形图，进入滚动发布的定义与副本、期望状态、收敛',
 'B3': '滚动配置与手算：maxSurge/maxUnavailable 的取值代价，8→9→8 的共存窗口，最后给兼容前提和别用场景',
 'B4': '蓝绿两环境一次切流量：反向代理与切换命令、回滚为何快、数据库兼容两张做法表与边界',
 'B5': '金丝雀：稳定分组胜过按请求随机，错误率与 P99 的判据，90/10 与 1–5% 按样本量解释，给出别用条件',
 'B6': 'AB 测试：对照组/实验组与埋点，和金丝雀的差别表、分组图、统计显著性与未验证边界',
 'B7': '原理版开场与 Go 代码：稳定分桶、放量判定、滚动循环三段，输出分三段对齐手算',
 'B8': '接上原理版：完整代码指针、手算表、远程真实回显，2/8、5/8、8/8 与 8→9→8 三处一致',
 'B9': '生产版开场与 Nginx 配置：钉死版本、upstream、split_clients、X-User 与两种哈希不同的声明',
 'B10': '生产环境启动、蓝绿切换与回滚：nginx -t、首页 blue→green→blue 的真实回显和秒级回滚含义',
 'B11': '金丝雀与 AB 的真实分组：60 个用户扫出 6 个命中，user1 三次稳定；AB 8 人 4/4 分组，统计结论未验证',
 'B12': '两条失败路径与可退：坏配置 nginx -t rc=1、上游空端口 502 但 curl rc=0，回退后 final:blue v1；滚动 kubectl 无集群未验证',
 'B13': '两层数据不同因哈希不同而声明；回滚能力铁律；反模式六条与前置/并列/下游关联',
 'B14': '自检 Q1–Q4：共存窗口根因、蓝绿数据库根因、稳定分组判据、AB 不能只看技术指标',
 'B15': '自检 Q5–Q6：502 要看 HTTP 状态码而非 curl 退出码；无法共存且有窗口时用停机发布',
}

S = {
 'S1': '有叙述（首句：「周五 21:10，订单服务从 `1.8.0` 升到 `1.9.0`」）',
 'S2': '有叙述（首句：「停机最省事，滚动最省资源」）',
 'S3': '有叙述（首句：「周五 21:10，订单服务从 `1.8.0` 升到 `1.9.0`」）',
 'S4': '有叙述（首句：「在讲怎么选之前，我得先把四个最常见的想当然拆掉」）',
 'S5': '有叙述（首句：「面对一次上线，我会按顺序问四个问题」）',
 'S6': '有叙述（首句：「滚动发布（rolling update）就是逐台替换」）',
 'S7': '有叙述（首句：「蓝绿发布（blue-green deployment）备两套完整环境」）',
 'S8': '有叙述（首句：「金丝雀发布（canary release）的名字来自矿工带金丝雀下井」）',
 'S9': '有叙述（首句：「把用户分成 A、B 两组做对照的实验」）',
 'S10': '有叙述（首句：「道理讲完了，用一个能独立跑的小程序把机制跑出来」）',
 'S11': '有叙述（首句：「生产里还要回答：入口怎么切、切错了怎么挡住」）',
 'S12': '有叙述（首句：「发布策略选错的代价，往往不是发布当晚就结清」）',
 'S13': '有叙述（首句：「读到这里，发布策略在整条链路里的位置就清楚了」）',
 'S14': '有叙述（首句：「滚动发布时错误率」）',
 'S15': '有叙述（首句：「先解释配置里两个词」）',
 'S16': '有叙述（首句：「什么情况下应该放弃不停机」）',
 'S17': '有叙述（首句：「回滚因此变得很短：把入口再切回蓝色池」）',
 'S18': '有叙述（首句：「这张表不是让你挑」）',
}

C = {
 'C1': '删掉五张表仍读得通：四误区表（L45）删后 L43/L52 已讲代价；数据库表（L114）删后 L110/L119 已讲兼容前提；三策略对比表（L147）删后 L143/L145/L153 已讲三种担心；手算表（L238）删后 L171 规则与 L246 回显仍对得上；反模式表（L402）删后 L400 已交代六条坑有改法。表是证据，因果在段落里',
 'C2': '第一，发布策略就是决定新版本怎么替换旧版本，选之前先问回滚要几秒。第二，滚动一定会新旧共存，蓝绿用两套环境换秒级切回，金丝雀用小流量先看质量，AB 用两版并存看用户偏好。第三，先把错误率和状态码看准，再按观察窗口放量；一旦指标变坏，按事先演练过的路径切回去。',
 'C3': '从 P2 标题一路读到 P118 的 Q6 答案，没有扫过去；最费劲的是 P95–P97（curl 退出码 0 与 HTTP 502 的区别、kubectl 无集群为何连 dry-run 都失败），反复对照远程原始回显才确认判据与「未验证」边界',
}

R0 = 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。'
V = '通过'


def main():
    lines = AUD.read_text(encoding='utf-8').splitlines()
    qid_re = re.compile(r'^-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?')
    ans_re = re.compile(r'^\s*▸\s*(答|朗读|读毕|判定)[:：]')
    cur, question_line, missing = None, '', []
    out = []
    for line in lines:
        qm = qid_re.match(line)
        if qm:
            cur = qm.group(1)
            question_line = line
            out.append(line)
            continue
        am = ans_re.match(line)
        if am and cur:
            val = None
            if cur.startswith('T+'):
                val = TP.get(cur)
            elif cur.startswith('T'):
                m = re.search(r'「(.+?)」', question_line)
                term = m.group(1) if m else ''
                val = T.get(term)
                if val is None:
                    missing.append((cur, term))
            elif cur.startswith('S'):
                val = S.get(cur)
            elif cur.startswith('B'):
                val = B.get(cur)
            elif cur.startswith('C'):
                val = C.get(cur)
            elif cur == 'R0':
                val = R0
            elif cur == 'V':
                val = V
            if val is None:
                missing.append((cur, 'NO_ANSWER'))
                out.append(line)
            else:
                out.append(f'  ▸ {am.group(1)}：{val}')
            continue
        out.append(line)
    AUD.write_text('\n'.join(out) + '\n', encoding='utf-8')
    print('missing:', missing)


if __name__ == '__main__':
    main()
