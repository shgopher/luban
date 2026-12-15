# 13.1 WAF：示例区

对应节：[13.1 WAF](../../v2/L0-运行时底座/13-基础设施安全/13.1-WAF.md)

本目录给两层可复跑证据：

- 原理版：`main.go`，Go 标准库实现的三档规则（朴素匹配 → 先解码 → 再看上下文），8 条请求算出 TP/FP/FN/TN。
- 生产版：`prod/`，ModSecurity 3.0.17 + OWASP CRS 4.25.2 + Nginx 1.30.9（镜像内）+ 后端 Nginx 1.27.5，观察 / 阻断 / 治理后三态真实回显。

## 前置与版本

- 原理版：Go 1.21+；实测本机 Go 1.27.1/darwin arm64、远程 Ubuntu 24.04.1/Go 1.24.5/linux amd64。
- 生产版：Docker 29.9.2（本机）与 29.10.2（远程）。
- 镜像固定 `owasp/modsecurity-crs:4.25.2-nginx-202612130112-lts`，digest `sha256:787cbad2afa24bc72c24cc33e4ced9299b0425978d4b62a175ed6a42b0e48aef`。
- 远程工作目录 `/root/luban-13.1-verify-20261214/`，网络 `luban131-net`，容器 `luban131-backend`、`luban131-detect`、`luban131-block`、`luban131-tuned` 均保留供复查。远程只用公钥登录，用户给的口令未使用、未落盘。

## 原理版跑法

```bash
cd tools/examples/13.1-waf
GO111MODULE=on go run .
GO111MODULE=on go vet ./...
```

真实回显保存在 `raw/local-principle.txt` 与 `raw/remote-principle.txt`：8 条逐条判定 + 三行总账：

```text
naive   TP=2 FP=1 FN=2 TN=3
decode  TP=4 FP=1 FN=0 TN=3
context TP=4 FP=0 FN=0 TN=4
```

两端逐字一致，sha1 `a4a2f952ee1a7bae5bc9c5d2fb9587dadc56f262`。

## 生产版跑法

本机（把远程目录换成本目录即可）：

```bash
docker network create luban131-net-local
docker run -d --name luban131-local-backend --network luban131-net-local nginx:1.27.5-alpine
docker run -d --name luban131-local-detect --network luban131-net-local -p 18081:8080 \
  -e BACKEND=http://luban131-local-backend -e MODSEC_RULE_ENGINE=DetectionOnly \
  -v "$PWD/prod/naive.conf:/etc/modsecurity.d/owasp-crs/rules/ZZZ-900-naive.conf:ro" \
  owasp/modsecurity-crs:4.25.2-nginx-202612130112-lts
# 同法把 18082 跑成 On + naive.conf，18083 跑成 On + tuned.conf
cd prod && ./probe.sh luban131-local-detect 18081 detect
```

远程（目录 `/root/luban-13.1-verify-20261214/prod/`）：

```bash
./probe.sh luban131-detect 18081 detect
./probe.sh luban131-block 18082 block
./probe.sh luban131-tuned 18083 tuned
```

`probe.sh` 发 8 个固定请求，再从 ModSecurity 审计日志里按 `X-Req-Id` 抽出命中规则号；`Host: waf.luban.test` 避开「Host 是数字 IP」的协议告警。

## 真实回显

| 模式 | 本机 | 远程 | 关键结论 | sha1 |
|---|---|---|---|---|
| 观察 DetectionOnly + naive.conf | `raw/local-detect.txt` | `raw/remote-detect.txt` | 8 条全 200；B1 命中 990001（误报），A4 没命中大小写敏感的 990002 | `0230330759cd5331bd8ab7d9696bcd4d03971399` |
| 阻断 On + naive.conf | `raw/local-block.txt` | `raw/remote-block.txt` | B1 被 990001 拦成 403（误杀）；四条攻击均 403 | `30654297377d452da563023693f05cabd2141753` |
| 治理后 On + tuned.conf | `raw/local-tuned.txt` | `raw/remote-tuned.txt` | B1 恢复 200；四条攻击仍 403 | `5517058f167a5afc505ffe75ff31d53b2b470b99` |

三份两端逐字一致。阻断态告警里看不到 990001/990002/990003，是因为 CRS 的 `REQUEST-949-BLOCKING-EVALUATION.conf` 在自定义 `ZZZ-*.conf` 之前先中断了请求；观察态不中断，所以能看到全部命中。

失败路径与可退：

1. 误杀：阻断态 B1 `O'Reilly` → 403，日志 `rules=990001`。
2. 绕过：观察态 A4 `<ScRiPt>` 没命中自定义 `990002`，但 CRS `941100/941110/941160/941390` 命中；只靠那条大小写敏感规则就会漏。
3. 回退：`docker stop luban131-tuned` 后把流量指回观察容器 18081，B1 与 A1 都回到 200；真实回显在 `raw/remote-rollback.txt`。容器只停不删，现场保留。

## 浮动说明

- 审计日志里的 `time_stamp`、`unique_id`、客户端端口会随请求变化；`probe.sh` 只抽规则号，不把这些写进正文。
- 规则 ID 与状态码是这次镜像的固定行为；换 CRS 版本要重跑，不能照抄。
- 本机与远程都保留容器与镜像作为现场；远程未删除任何容器、镜像、文件或目录。
