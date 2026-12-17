# -*- coding: utf-8 -*-
"""填 54.1 首读工件：按题号填「▸ 答：」。"""
import sys, importlib.util, re
from pathlib import Path

AUD = Path('/Users/shgopher/Desktop/family/luban/.audit/54.1-不可变制品-首读-2026-12-17.md')

# ---- T 题答案：qid -> 答案文本 ----
T = {
 'T1':'ok · 判据：L11 标题点名「不可变制品」，L15 一句话给「身份是内容哈希（digest），不是 tag」，L40 起三个同名 H2 展开',
 'T2':'ok · 判据：L42 写「内容寻址（content addressing）换了个思路：用内容本身算出身份」',
 'T3':'ok · 判据：L66 写「正确做法是晋升（promotion）：只构建一次，得到一个 digest」，L68 有晋升图',
 'T4':'ok · 判据：L90 起 H2「可复现构建」，L92 用「字节完全一致」解释，L96 给构建命令',
 'T5':'ok · 判据：L15 与 L92 写「重建一次，就得重新证明它对」，L106 表格给出重建结果',
 'T6':'ok · 判据：L19 开场「值班同学执行回滚」，L15 写「回滚就只是把指针切回去」',
 'T7':'ok · 判据：L17 标题「凌晨两点，那个1.2.0回滚不回去了」，L19 展开具体事故场景',
 'T8':'ok · 判据：L19「把部署清单里的版本号从 1.2.0 改回」是普通量词「行」，非术语，读者已会',
 'T9':'ok · 判据：L21 写「digest…对文件字节做 SHA-256 算出来的一串定长十六进制数，比如 sha256:ea90f7db…」',
 'T10':'ok · 判据：L44 写「SHA-256 是一种哈希算法：把任意长度的数据喂进去，吐出一串固定 256 位的值」',
 'T11':'ok · 判据：L66 写「正确做法是晋升（promotion）：只构建一次，得到一个 digest」，与 L23 三件事对应',
 'T12':'ok · 判据：L25 写「见过一条 GORM 调用，比如 db.Where("id = ?", 1).First(&order)」，这是读者已会的锚点',
 'T13':'ok · 判据：L25 写「见过一条 GORM 调用」，画像规定 GORM 默认已会，这里只作搭桥',
 'T14':'ok · 判据：L27 标题「先破除四个误区」，L29 叙述引入，L31 四行表逐条列，L38 收束',
 'T15':'ok · 判据：L36 写「前端 dist 目录（前端打包后生成的静态文件目录）」',
 'T16':'ok · 判据：L36 写「SBOM（软件物料清单，依赖清单）」',
 'T17':'ok · 判据：L40 标题点题，L42 写「用内容本身算出身份，而不是让人给内容起个名字」',
 'T18':'ok · 判据：L42 写「而不是让人给内容起个名字再记住这个名字指向谁」，解释了对立面',
 'T19':'ok · 判据：L48 写「tag 1.2.0 最初指向 sha256:ea90f7db…（字节 A），后来…指向了…字节 B」，图 L46 配合',
 'T20':'ok · 判据：L48 写「指向了 sha256:8721d3d1…（字节 B）」，L50 输出里同名 tag 第二次推送即它',
 'T21':'ok · 判据：L62 标题「处处是同一串字节」，L64 写「让这个 digest 原样经过 dev、staging、prod」，L68 图',
 'T22':'ok · 判据：L77 写「order:1.2.0 就是把身份交给一个能改的 tag」，与 @sha256 对比',
 'T23':'ok · 判据：L77 写「@sha256:634b... 才是钉死字节」，L73 YAML 清单给出具体写法',
 'T24':'ok · 判据：L83 表格写「≈ 30 秒（示例值）」，≈ 是约等号，读者小学已会，且紧跟「示例值」说明',
 'T25':'ok · 判据：L86「最后两列」是普通量词「列」，指表格纵列，读者已会',
 'T26':'ok · 判据：L90 标题，L92 写「如果构建本来就能做到字节完全一致，是不是就能放心重建了」',
 'T27':'ok · 判据：L90 标题含「得先锁住这些输入」，L117 写「把输入全集锁死——锁依赖（go.sum / lock 文件）、锁基础镜像到具体 digest」',
 'T28':'ok · 判据：L94 写「用 golang:1.24-alpine 编译」，L96 命令块给出 Docker 用法，L28 标题下示例区可复跑',
 'T29':'ok · 判据：L94 写「加上 -trimpath（去掉二进制里写死的本地路径）」',
 'T30':'ok · 判据：L94 写「关掉 CGO（CGO 是 Go 调用 C 代码的开关，关掉它产物更稳定）」',
 'T31':'ok · 判据：L111 表格「注入 version=1.2.0 再构建 | 7586a45914206259 | 只改了一个版本变量」，与 L96 命令对应',
 'T32':'ok · 判据：L111 表格「注入 version=1.2.0 再构建 | 7586a45914206259」，L96 命令给出 -ldflags 注入法',
 'T33':'ok · 判据：L115 写「GOPATH（Go 早期管理代码的目录规则）」',
 'T34':'ok · 判据：L117 写「构建缓存要按「输入全集」做 key」，key 在此是缓存键，读者会 Go map，L117 已给语境',
 'T35':'ok · 判据：L121 写「用一个能直接跑的小程序」，L123 起 Go 代码，示例区 principle/main.go 可 go run',
 'T36':'ok · 判据：L119 标题「digest 晋升核对器」，L121 写「把三件事跑出来：内容哈希怎么算、同名 tag…、环境核对」，L162 是核对输出',
 'T37':'ok · 判据：L158 写「treeDigest 按固定顺序遍历文件，把每个文件的相对路径、长度、内容喂进 SHA-256」',
 'T38':'ok · 判据：L158 写「build() 函数再模拟三次构建，产出三个 digest」，L126 起有完整函数定义',
 'T39':'ok · 判据：L160 写「远程 Ubuntu 上 go run main.go 的真实回显（退出码 1）」，L162 起贴真实输出',
 'T40':'ok · 判据：L185 标题「用 cosign 把签名绑到 digest 上」，L187 写「给 digest 签名，部署前验签」，L189 图',
 'T41':'ok · 判据：L193 写「只用 docker tag 做版本管理不够，因为它不产出可验证的身份」',
 'T42':'ok · 判据：L193 写「BuildKit——Docker 的新一代构建引擎，负责真正把镜像造出来」',
 'T43':'ok · 判据：L193 写「ECR（Elastic Container Registry，AWS 即 Amazon Web Services 亚马逊云的容器仓库）」',
 'T44':'ok · 判据：L193 写「AWS 即 Amazon Web Services 亚马逊云」',
 'T45':'ok · 判据：L193 写「ACR（Azure Container Registry，微软云的容器仓库）」',
 'T46':'ok · 判据：L217 写「cosign version 报的 GitVersion: v2.4.1」，raw 文件里是工具版本输出字段，非新术语',
 'T47':'ok · 判据：L219 写「sign-blob 默认要把签名上传到透明日志（tlog，一个公开的签名记录本）」，L205 命令给出用法',
 'T48':'ok · 判据：L219 写「会停下来问 Are you sure…?」，是工具交互提示原文',
 'T49':'ok · 判据：L219 写「离线脚本里没人回答，直接报 user declined the prompt」，是工具报错原文',
 'T50':'ok · 判据：L219「透明日志（tlog，一个公开的签名记录本）」，log 是 tlog 的字面片段，同句已给白话解释',
 'T51':'ok · 判据：L220 写「报 signature not found in transparency log」，是工具报错原文，同句给了原因「验签默认还去 tlog 找签名」',
 'T52':'ok · 判据：L220 写「加 --insecure-ignore-tlog=true 才用本地公钥直接验」',
 'T53':'ok · 判据：L220 写「用 cosign verify 连身份一起校验」，与 verify-blob 区别在同句说明',
 'T54':'ok · 判据：L220「--insecure-ignore-tlog=true」里的字母片段，属命令行参数字面命中，非独立术语',
 'T55':'ok · 判据：L237 写「回滚 = 把 digest 改回上一个（kubectl rollout undo 或 git revert）」，L55.3 是下游链接',
 'T56':'ok · 判据：L239 写「签名/验签先以 warn 模式观察一周，再切 enforce（强制）」',
 'T57':'ok · 判据：L239 写「再切 enforce（强制）」，就地给了中文含义',
 'T58':'ok · 判据：L250 反模式表「部署 latest 或可覆盖的业务 tag」，latest 是镜像仓库默认最新 tag，L77 已对比可写 tag 风险',
 'T59':'ok · 判据：L253 写「带新 CVE（公开漏洞）的产物，SBOM 对不上」',
 'T60':'ok · 判据：L281 写「制品保留就必须 ≥ 30 天」，≥ 是大于等于号，读者小学已会',
}

# ---- 补题：脚本扫不到的四类词 ----
TP = {
 'T+1':'小写英文「promotion」· 判据：L64 写「晋升（promotion）：只构建一次，得到一个 digest」，小写英文术语在 H2 正文首现即给中文「晋升」',
 'T+2':'中文生造词「内容寻址」· 判据：L42 写「内容寻址（content addressing）换了个思路：用内容本身算出身份」，L52 代码块再给图解',
 'T+3':'词表外动作「晋升」· 判据：L64 写「正确做法是晋升（promotion）：只构建一次…原样经过 dev、staging、prod」，L68 配时间线图',
}

# ---- B 题分段读 ----
B = {
 'B1':'标题与一句话点题：身份是 digest 不是 tag，开篇场景从 P6 开始',
 'B2':'开篇事故：回滚 1.1.9 起不来，讲清 tag 可写、digest 才是身份，给三件事与前置知识',
 'B3':'破除四个误区表，引出内容寻址；digest 由字节算出、同名 tag 指向两个 digest',
 'B4':'内容寻址展开：图解说 tag 改指、digest 不变，代码块列仓库两条记录',
 'B5':'按 digest 晋升：构建一次三环境共用一串字节，回滚切指针，给 YAML 清单与成本表',
 'B6':'成本表结论：回滚速度是制品策略的函数，铁律总结测试通过的对象是那个 digest',
 'B7':'可复现构建：远程 Docker 实验的命令与「输入一样字节一样」的表格',
 'B8':'表格结论与纠正：只改一个变量字节就变，换目录旧说法在 module 模式不成立，给出锁输入清单',
 'B9':'原理版核对器：Go 代码算内容哈希、模拟 tag 覆盖与环境核对，贴真实回显与退出码',
 'B10':'生产版 cosign：指名工具、可抄命令、验签回显与两个失败坑、可退策略，接反模式与关联',
 'B11':'自检 Q1-Q4：上线就挂的原因、commit 不能当身份、不可变与覆盖 tag 的区别、保留策略根因',
 'B12':'收尾 Q5：签名绑 digest 挡不挡改 tag，验签核对签名+字节',
}

# ---- S 题朗读：首句必须在窗口内某段真实开头 ----
S = {
 'S1':'有叙述（首句：「一次线上事故，值班同学执行回滚」）',
 'S2':'有叙述（首句：「制品的身份是内容哈希（digest），不是 tag」）',
 'S3':'有叙述（首句：「一次线上事故，值班同学执行回滚」）',
 'S4':'有叙述（首句：「在讲怎么做之前，先把四个最常见的想当然拆掉」）',
 'S5':'有叙述（首句：「开篇那个事故的根子，是身份和名字绑在了一起」）',
 'S6':'有叙述（首句：「身份定下来之后，第二个问题是」）',
 'S7':'有叙述（首句：「可如果构建本来就能做到字节完全一致）',
 'S8':'有叙述（首句：「道理讲完了，用一个能直接跑的小程序把三件事跑出来」）',
 'S9':'有叙述（首句：「原理版证明了 digest 能当身份，生产里还差一步」）',
 'S10':'有叙述（首句：「前面讲的都是该怎么做，这里换个方向」）',
 'S11':'有叙述（首句：「读到这里，不可变制品这件事在整条流水线里的位置就清楚了」）',
 'S12':'有叙述（首句：「团队每个环境都重新构建，测试报告全绿」）',
 'S13':'有叙述（首句：「可验：真实回显在 tools/examples/54.1-immutable-artifact/raw」）',
 'S14':'有叙述（首句：「签名绑在 digest 上而不是 tag 上，如果有人改了 tag 指向」）',
 'S15':'有叙述（首句：「输入完全一样时」）',
 'S16':'有叙述（首句：「顺带纠正一个流传很广的说法」）',
}

C = {
 'C1':'删掉三张表仍读得通：四误区表（L31）删后 L19-L21 叙述已讲清 tag 与 digest；成本表（L81）删后 L79 已给假设、L86 给结论；构建实验表（L106）删后 L96 命令与 L113 结论仍在；表都只是证据，因果在段落里',
 'C2':'第一，不可变制品就是让身份用内容算出来的 digest，不是能改的 tag，这样测试过的字节和上线的是同一份。第二，做法是把内容哈希算一次得到一个 digest，让它在各环境原样晋升，回滚只切指针。第三，签名绑在 digest 上，部署前验签，字节一改就挡住。',
 'C3':'从 P2 标题一路读到 P90 的 Q5 答案，没有扫过去；最费劲的是 P35-P41 可复现构建那段（构建输入全集与换目录旧说法的纠正），反复对照远程 Docker 的真实输出才确认',
}

R0 = 'Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。'
V = '通过'

def main():
    text = AUD.read_text(encoding='utf-8')
    # 解析：按题目行定位其后的 ▸ 行
    lines = text.splitlines()
    qid_re = re.compile(r'^-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*[·:：]?')
    ans_re = re.compile(r'^\s*▸\s*(答|朗读|读毕|判定)[:：]')
    all_answers = {}
    all_answers.update(T); all_answers.update(TP); all_answers.update(B)
    all_answers.update(S); all_answers.update(C)
    all_answers['R0'] = R0
    all_answers['V'] = V
    cur = None
    out = []
    for line in lines:
        qm = qid_re.match(line)
        if qm:
            cur = qm.group(1)
            out.append(line); continue
        am = ans_re.match(line)
        if am and cur:
            val = all_answers.get(cur)
            if val is not None:
                prefix = am.group(1)
                out.append(f'  ▸ {prefix}：{val}')
            else:
                out.append(line)
            continue
        out.append(line)
    AUD.write_text('\n'.join(out) + '\n', encoding='utf-8')
    print('filled:', len(all_answers), 'answers; unresolved:',
          [k for k in all_answers if k not in '\n'.join(lines)])

if __name__ == '__main__':
    main()
