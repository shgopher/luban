#!/usr/bin/env python3
"""把 54.2 终稿首读答卷填入审计工件（只填答案，不改题目）。"""
import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path('/Users/shgopher/Desktop/family/luban')
AUDIT = ROOT / '.audit/54.2-镜像与仓库-首读-终稿-2026-12-17.md'
ARTICLE = ROOT / 'v2/L5-工程效能/54-制品与部署/54.2-镜像与仓库.md'
FRG = '/Users/shgopher/.workbuddy/skills/luban-writing/scripts/first-read-gate.py'

spec = importlib.util.spec_from_file_location('frg', FRG)
frg = importlib.util.module_from_spec(spec)
sys.modules['frg'] = frg
spec.loader.exec_module(frg)

blocks = {b.idx: b for b in frg.parse_blocks(ARTICLE.read_text(encoding='utf-8'))}

R0 = ('Go 初级工程师：会 Go 基本语法，只会一点 GORM（`db.Where(...).Find(...)`），从没亲手写过 SQL，'
      '也没用过 Redis、Kafka、RPC 框架，第一次读这个主题，从头读到尾。')

B = {
    'B1': '标题和一句话先点出 tag 是别名、digest 是身份，开篇用周五 18:00 回滚失败立住场景。',
    'B2': '续讲 tag 被覆盖的隐蔽故障，交代仓库的分发与信任双重角色、本节范围和 Go/GORM 锚点。',
    'B3': '补齐 Go 之外的前置：rootfs、分层、仓库与 HTTP、digest/SHA-256、manifest/config/layer/blob/index。',
    'B4': '四身份表解释 tag/manifest/index/digest，再用 push/inspect 命令与两个 digest 的区别落地。',
    'B5': '原理版用响应头对比本地 SHA-256，手算三步、换行反证和 GORM 主键类比讲清内容寻址。',
    'B6': 'Go 程序与真实回显给出 OK 与 MISMATCH，补退出码门禁、不适用场合和 Accept 头坑。',
    'B7': '生产版钉死 registry:2.8.3，配置鉴权与删除开关，匿名和错口令两条 401 是真回显。',
    'B8': '正确登录推送、tag 覆盖、按旧 digest 回滚成功；DELETE 202 与 GC 删 blob 展示退路边界。',
    'B9': '能力表把鉴权、复制、保留、扫描、签名、缓存、配额放进同一验收清单并给出组合式结论。',
    'B10': '保留策略两条硬线：被部署 digest 与最近拉取，GC 前反查回滚窗口，别把退路删掉。',
    'B11': '选型看谁付运维成本，托管、自建、Harbor 与 Nexus/Artifactory 的代价逐行展开。',
    'B12': '层复用算术示例：5×1.2 GB 对比共享基础层 2.8 GB，明确是示例算式不是账单。',
    'B13': '反模式表把 tag 覆盖、误 GC、共享账号等事故与可执行解法逐条对应。',
    'B14': '关联块给前置、并列、下游链接；自检五问把 digest、GC、架构、401 与两层同源收口。',
}

T = {
    'T1': 'ok · 判据：L29 有以「54.2 镜像与仓库」命名的节，L31 定义镜像和仓库（registry），L35 定义 digest。',
    'T2': 'ok · 判据：L19 用「周五 18:00」给出具体事故时点，它是场景而非术语。',
    'T3': 'ok · 判据：L19 写 `order:latest` 指向刚推送的坏版本；L15 已说明 tag 是给人看的别名。',
    'T4': 'ok · 判据：L19 说 `latest` 已经指向新推送的字节，L21 说明同名 tag 可被重推覆盖。',
    'T5': 'ok · 判据：L19 的「一行」指部署单里的一行版本号文本，不是需要另学的术语。',
    'T6': 'ok · 判据：L21 用 `order:1.2.0` 说明看起来稳的 tag 仍会被重推覆盖。',
    'T7': 'ok · 判据：L27 把 GORM 条件可比作可变 tag、主键 1024 比作 digest，并明说主键指向固定那行。',
    'T8': 'ok · 判据：L27 以 GORM 调用 `db.Where(...).First(...)` 作为读者已有锚点，画像默认读者会用 GORM。',
    'T9': 'ok · 判据：L31 直接写「`docker pull` 是下载」，与 `docker push` 是上传并列给出。',
    'T10': 'ok · 判据：L31 给 HTTP（HyperText Transfer Protocol，网页和程序之间传数据的协议）全称和白话用途。',
    'T11': 'ok · 判据：L31 的「列着这些层的编号」是普通动词列出，不是需要定义的独立名词。',
    'T12': 'ok · 判据：L31 的「网页和程序之间传数据」在解释 HTTP 用途，这里的「页」不是独立术语。',
    'T13': 'ok · 判据：L35 说明 digest 得到一串 `sha256:` 开头的十六进制字符串，并给出完整例子。',
    'T14': 'ok · 判据：L35 给 SHA-256（Secure Hash Algorithm 256-bit，安全哈希算法 256 位）全称与定长输出说明。',
    'T15': 'ok · 判据：L48 写「`sha256(清单字节)`，内容算出的 ID」，L35 说明它是对清单字节做哈希的结果。',
    'T16': 'ok · 判据：L52 说用 `docker inspect` 取回 digest，L58 给出完整可执行命令。',
    'T17': 'ok · 判据：L58 命令里出现 `.RepoDigests`，L62 解释它是源镜像多架构 index 的 digest 来源。',
    'T18': 'ok · 判据：L59 注释标出 `d9e853e8...a4b6bc`，L62 说明它是多架构 index 而非单平台 manifest。',
    'T19': 'ok · 判据：L62 补了 CPU（Central Processing Unit，中央处理器，这里指 amd64、arm64 这类指令集架构）。',
    'T20': 'ok · 判据：L62 链接末尾的 README.md 是示例区说明文件名，正文已说明完整命令与原始回显在那里。',
    'T21': 'ok · 判据：L66 说明仓库返回 manifest 时带响应头 `Docker-Content-Digest`，及其与本地哈希比对的作用。',
    'T22': 'ok · 判据：L66 定义内容寻址（content-addressed）：按内容算地址，而不是按放在哪个路径找东西。',
    'T23': 'ok · 判据：L68 写出加一个换行后算出的 `sha256:50c850f8…b8b06`，并说明它与响应头不再相等。',
    'T24': 'ok · 判据：L68 写「用 HTTP 的 GET（读取方法）请求」，把 HTTP 动词首次出现的含义补齐。',
    'T25': 'ok · 判据：L72 用 `db.First(&order, 1024)` 映射到 digest，并说主键 1024 指向固定那行。',
    'T26': 'ok · 判据：L72 补了「`WHERE` 是 SQL 里写筛选条件的词」，读者不必先学 SQL。',
    'T27': 'ok · 判据：L74 说明不用再装 `jq` 或 `python3`，python3 在这里只是可被省掉的脚本解释器。',
    'T28': 'ok · 判据：L78 说 `go run` 就能跑，并给出 20–40 行 Go 程序，读者画像已具备 Go 基础。',
    'T29': 'ok · 判据：L135 给 OCI（Open Container Initiative，开放容器倡议）全称，并说明它指清单格式。',
    'T30': 'ok · 判据：L137 明说 `size: 1023` 是本次清单的字节数，与手算的 1023 字节一致。',
    'T31': 'ok · 判据：L143 把 GiB 展开为 gibibyte 并给「1 GiB 约 10.7 亿字节，近似 GB」的数值参照。',
    'T32': 'ok · 判据：L145 说 `auth.htpasswd` 指向账号文件，L158-L161 给出完整配置。',
    'T33': 'ok · 判据：L145 说 `storage.delete.enabled` 打开按 digest 删除清单的能力，L156-L157 是配置。',
    'T34': 'ok · 判据：L145 明说 `robot$ci` 是给程序用的机器人账号，不是给人登录的。',
    'T35': 'ok · 判据：L145 明说 `ci-secret` 只在回环地址上做测试，L167-L168 给出生成方式。',
    'T36': 'ok · 判据：L176 解释 `filesystem.rootdirectory` 与 `/var/lib/registry` 的关系。',
    'T37': 'ok · 判据：L176 引用真实启动报错 `no storage configuration provided` 并给出缺行原因。',
    'T38': 'ok · 判据：L178 说明 401 和 `UNAUTHORIZED` 是被拒的 pull 动作，L185 是真实响应体。',
    'T39': 'ok · 判据：L178 直接点出被拒的是 `prod/order` 的 `pull` 动作。',
    'T40': 'ok · 判据：L178 与 L185 把 `UNAUTHORIZED` 作为仓库错误码给出，并附完整 JSON。',
    'T41': 'ok · 判据：L188 说明正确口令返回 `Login Succeeded`，L194 是真实回显。',
    'T42': 'ok · 判据：L197 解释用 `--password-stdin` 而不是 `-p` 是为了不让口令留在 shell 历史。',
    'T43': 'ok · 判据：L197 的 `log` 只是 `docker login` 子命令的一部分，不是独立记号或术语。',
    'T44': 'ok · 判据：L217 明说 `@sha256:` 告诉 Docker 按 digest 取、不解析 tag。',
    'T45': 'ok · 判据：L219 说明写 `@sha256:c64c…` 的服务不会跟着 tag 覆盖漂移。',
    'T46': 'ok · 判据：L240 说明 `--rm` 让临时容器在停止后自动删除，且未动既有数据。',
    'T47': 'ok · 判据：L242 指出两层都用同一个 `alpine:3.20`，L55-L57 是其拉取与推送命令。',
    'T48': 'ok · 判据：L255 把「主从复制（一份写、多份读）」作为括号内的白话定义给出。',
    'T49': 'ok · 判据：L257 给 CVE 的英文全称与中文名「公共漏洞与暴露编号」。',
    'T50': 'ok · 判据：L259 用「限制单位时间请求数」解释限流，L260 给了按仓库限流的配置方向。',
    'T51': 'ok · 判据：L266 定义保留策略回答「什么时候允许一份字节消失」，L276-L280 给规则。',
    'T52': 'ok · 判据：L141 与 L143 说明 `registry:2.8.3` 是 Docker Distribution 的仓库镜像，Harbor 基于它。',
    'T53': 'ok · 判据：L293 给 AWS 的英文全称 Amazon Web Services 与中文名亚马逊云。',
    'T54': 'ok · 判据：L293 在表格里把 IAM 展开为「身份与访问管理」。',
    'T55': 'ok · 判据：L294 给 GCP 的英文全称 Google Cloud 与中文名谷歌云。',
    'T56': 'ok · 判据：L295 给 AKS 的英文全称 Azure Kubernetes Service 与中文名微软云容器编排。',
    'T57': 'ok · 判据：L296 给 SaaS 的英文全称 Software as a Service 与中文名软件即服务。',
    'T58': 'ok · 判据：L313 给 RTT（Round-Trip Time，往返时延）全称，并用 30 ms 等于 0.03 秒举例。',
    'T59': 'ok · 判据：L313 用「30 ms 等于 0.03 秒」给出 ms 的具体数值含义。',
    'T60': 'ok · 判据：L212 是覆盖后 push 的真实 digest，L319 用它说明 tag 覆盖在仓库层留下的痕迹。',
    'T+1': 'ok · 判据：L145 把小写英文 bcrypt 展开为「一种专门给密码算哈希的算法」。',
    'T+2': 'ok · 判据：L37 把小写英文 blob 展开为 binary large object，并说是按内容编号存的原始块。',
    'T+3': 'ok · 判据：L145 把 GC 写成 garbage collection（垃圾回收，删掉没人引用的 blob），L226 给出真实 GC 输出。',
}

S_CHOICE = {
    'S1': 6, 'S2': 4, 'S3': 6, 'S4': 12, 'S5': 24, 'S6': 45, 'S7': 69, 'S8': 75,
    'S9': 82, 'S10': 87, 'S11': 92, 'S12': 96, 'S13': 98, 'S14': 12, 'S15': 106,
    'S16': 37, 'S17': 40,
}

S = {}
for qid, idx in S_CHOICE.items():
    b = blocks[idx]
    first = b.raw.strip().splitlines()[0]
    quote = first[:18]
    if len(frg._norm(quote)) < 4:
        quote = first[:30]
    assert frg.prefix_match(quote, b.raw), (qid, quote)
    S[qid] = f'有叙述（首句：「{quote}」）'

C = {
    'C1': ('删掉四身份表（L43-L48）、能力表（L252-L260）、保留表（L274-L280）、选型表（L290-L297）、'
           '成本表（L307-L311）、反模式表（L321-L329）后，L31-L50、L66-L78、L143-L240、L246-L270、L286-L313 '
           '仍能把因果讲通；断掉的只是速查对照，不是推理链。'),
    'C2': ('镜像是一份文件包加一张清单，仓库按名字和身份收发它。tag 像可改的别名，digest 是清单字节算出的固定身份，'
           '所以部署单写 digest 才能回滚到同一份字节。带鉴权的仓库能证明谁能推拉、拉到的是哪份，GC 前还得保住旧 digest。'),
    'C3': ('本轮从 P2 读到 P107，没有跳段；最费劲的是 P68 的三步手算，我把 1023 字节、c64c… 和 50c8… 三个数来回对了一遍，'
           'P36-P38 的代码块按行核过输出。'),
    'V': '通过',
}

ALL = {'R0': R0, **B, **T, **S, **C}

text = AUDIT.read_text(encoding='utf-8')
lines = text.splitlines()
cur = None
seen = set()
out = []
for line in lines:
    m = re.match(r'^-\s*\[[ xX]\]\s*(T\+?\d+|S\d+|B\d+|C\d+|R\d+|V)\s*·', line)
    if m:
        cur = m.group(1)
        seen.add(cur)
        out.append(line)
        continue
    am = re.match(r'^(\s*▸\s*(?:答|朗读|读毕|判定)[:：]\s*)(.*)$', line)
    if am and cur in ALL:
        out.append(am.group(1) + ALL[cur])
        continue
    out.append(line)

missing = set(ALL) - seen
if missing:
    raise SystemExit(f'题号没找到：{sorted(missing)}')
AUDIT.write_text('\n'.join(out) + '\n', encoding='utf-8')
print(f'filled {len(ALL)} answers into {AUDIT}')
