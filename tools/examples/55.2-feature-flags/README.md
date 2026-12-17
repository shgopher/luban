# 55.2 特性开关 · 可运行示例

对应节：[55.2 特性开关](../../v2/L5-工程效能/55-发布与回滚/55.2-特性开关.md)

正文里的求值链代码是摘录；这里给完整程序与远程真实回显。

## 跑法

```bash
# 本机（Go 1.24+）
GO111MODULE=off go run main.go

# 远程 Ubuntu 24.04 + Docker 29.10.2（用户要求优先远程 + 远程 Docker）
docker run --rm -v "$PWD:/src" -w /src golang:1.24-alpine \
  sh -c 'go build -o flag main.go && ./flag'
```

## 复现什么

原理版求值链，纯标准库，不依赖任何开关服务。五个场景一次跑出：

- ① 正常求值：`checkout.v2` rollout=20%，6 个用户桶号 14/95/76/57/38/19，命中 2/6；200 个用户命中 41/200 = 20.5%（小样本看不出比例）。
- ② kill switch：总闸关，全部 false，来源 `kill-switch`。
- ③ 服务不可用：回落默认值 false，来源 `default(provider-down)`。
- ④ 白名单覆盖：`u-1` 强制 true，来源 `override`。
- ⑤ 开关债：4 个开关按 expires 排序，过期 2/4（检查基准日写死 `2026-10-29` 便于复现，线上应换当天日期）。

远程 Docker 的 `golang:1.24-alpine` 实测输出见 `raw/01-remote-docker-go.txt`，与正文逐字一致。

## 生产版回显

Unleash 6.x（`unleashorg/unleash-server:6`，实测 server 6.10.1）+ `postgres:16-alpine` 在远程 Ubuntu 24.04 上真跑通的回显见 `raw/02-remote-docker-unleash.txt`：建开关 201、`/toggle` 404、`/on` 200、不存在的环境 404、客户端按 production 环境求值 ON=true/OFF=false（revision 19）。正文「生产版」一节的可抄命令即出自这次实测。远程只建了 `luban552-db` / `luban552-unleash` 容器与 `luban552-net` 网络，验证后已删除，未触碰服务器上其他任务的内容。

## 浮动说明

- 桶号由 FNV-1a 哈希决定，与 Go 版本、机器无关，同一组用户输出固定。
- Unleash 的 revision 号、token secret 每次新建实例都不同，正文回显中 secret 已打码；HTTP 状态码与 ON/OFF 语义稳定。
