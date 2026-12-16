# 3.5 审计与取证：可运行示例

对应节：[3.5 审计与取证](../../v2/需求/3-行业合规与外部约束/3.5-审计与取证.md)

## 原理版：哈希链怎么动

```bash
cd tools/examples/3.5-audit-forensics
GO111MODULE=off go run principle/main.go
```

`principle/main.go` 用标准库构造 4 条固定时间的审计事件，逐条把上一条哈希串进 `Prev`，再演示两件事：把第 2 条的结果从 `success` 改成 `denied` 却不重算哈希 → `verify(tampered seq=2): BROKEN: seq 2 hash mismatch`；删掉第 3 条 → `verify(dropped seq=3): BROKEN: seq 4 prev=1b05f2f4 want=23663b47`。

8 位前缀 `beb075f9 → 23663b47 → 1b05f2f4 → a1b6fc20` 是正文手算表的数据源；时间是构造值，不是任何真实系统的记录。

## 生产版：会拦人的门禁 + 证据封存

```bash
cd tools/examples/3.5-audit-forensics
GO111MODULE=off go build -o /tmp/audit355-prod production/main.go
cd /tmp && mkdir -p audit355-demo && cd audit355-demo
/tmp/audit355-prod -mode=seed     -log=audit.ndjson
/tmp/audit355-prod -mode=verify   -log=audit.ndjson                 # rc=0
/tmp/audit355-prod -mode=seal     -log=audit.ndjson -dry-run        # 只打印清单，rc=0
/tmp/audit355-prod -mode=tamper   -log=audit.ndjson                 # 改第 2 条，故意不重算哈希
/tmp/audit355-prod -mode=verify   -log=audit.ndjson                 # rc=2 hash mismatch
/tmp/audit355-prod -mode=seed     -log=audit.ndjson                 # 可退：恢复干净链
/tmp/audit355-prod -mode=drop     -log=audit.ndjson                 # 删第 3 条
/tmp/audit355-prod -mode=verify   -log=audit.ndjson                 # rc=2 prev mismatch
/tmp/audit355-prod -mode=seed     -log=audit.ndjson
/tmp/audit355-prod -mode=blank    -log=audit.ndjson                 # 抹掉第 1 条的 Who
/tmp/audit355-prod -mode=verify   -log=audit.ndjson                 # rc=3 五要素不全
/tmp/audit355-prod -mode=seed     -log=audit.ndjson
/tmp/audit355-prod -mode=verify   -log=nope.ndjson                  # rc=4 文件不存在
/tmp/audit355-prod -mode=seal     -log=audit.ndjson                 # 落盘 audit.ndjson.sha256，rc=0
```

退出码契约：`0` 全通过、`2` 链断（篡改 / 删条）、`3` 五要素缺失、`4` 文件读不到、`5` 命令用错。`-dry-run` 与重新 `-mode=seed` 分别提供「不落盘」和「恢复干净链」两条可退路径。

## 三端真实回显

| 环境 | 回显 |
|---|---|
| 本机 Go 1.27.1 / darwin arm64 | `raw/local-principle.txt`、`raw/local-production.txt` |
| 远程 Ubuntu 24.04 / Linux 6.8.0-48 / Go 1.24.5 原生 | `raw/remote-native.txt` |
| 远程 Docker 29.10.2 / `golang:1.24-alpine` 跑原理版 + `alpine:3.20` 挂静态二进制跑生产版，容器全部 `--rm` | `raw/remote-docker.txt` |

三端原理版输出 sha1 `3a1233c25755bfe9259ae0035b47924e64a632c7` 逐字一致；生产版清单哈希三端一致：`sha256=9c43b360f5fae4d93799f4966bc35998ecc22e6d31156653220021750e45b604`。远程 Docker 里另用 `sha256sum audit.ndjson` 独立交叉核对同一哈希。

## 假设与边界

- 事件时间是构造值，只用于让手算、正文、输出三处对齐；真实系统时间来自统一时间源（NTP / PTP）。
- 原理版与生产版用同一组 4 条事件；生产版多写了一个 `seq` 字段用于定位断链位置，哈希输入字段顺序与原理版一致。
- 门禁能保证「改了能被发现」，不能保证「一开始就不记」；漏记要靠关键操作必须产生审计事件的完整性监控来补。
- 真正的「连管理员也删不掉」依赖对象存储的 WORM / 对象锁，本示例不假装实现它；正文明确区分「存储层不能删」与「校验层能发现」。
- 远程只在自建目录 `/root/luban35-20261216/` 写文件，容器全部 `--rm`，未删远程任何既有内容；口令未落盘，公钥登录。
