# 3.1 等级保护与网络安全法 · 示例区

对应正文：[3.1 等级保护与网络安全法](../../v2/需求/3-行业合规与外部约束/3.1-等级保护与网络安全法.md)。

两层演示：

- `principle/main.go`：原理版，纯 Go 标准库，固定输入三个系统，算「级别 → 义务 → 证据」三笔账。
- `production/main.go`：生产版证据检查器，读真实目录里日志文件的修改时间与演练记录日期，再按 `controls.csv` 核对控制项证据。

## 跑法

本机（macOS，go1.27.1）：

```bash
go run principle/main.go
```

远程 Ubuntu（go1.24.5）：

```bash
CGO_ENABLED=0 go build -o bin/principle principle/main.go
CGO_ENABLED=0 go build -o bin/auditcheck production/main.go
./bin/principle
./bin/auditcheck -root evidence -today 2026-12-16
```

远程 Docker（Docker 29.10.2 / alpine:3.20，二进制为静态链接）：

```bash
docker run --rm -v "$PWD:/work" -w /work alpine:3.20 ./bin/principle
docker run --rm -v "$PWD:/work" -w /work alpine:3.20 \
  ./bin/auditcheck -root /work/evidence -today 2026-12-16
```

证据夹具由 `remote-run.sh` 的逻辑生成：最早日志 `2025-06-01`、近期日志 `2026-12-01`、演练记录 `drill-2026-10-10.txt`，`controls.csv` 列四条控制项。失败夹具分别是 `evidence-short/`（99 天日志）、`evidence-olddrill/`（198 天前演练）、`evidence-missingctrl/`（缺一份证据）。

## 真实输出

`raw/native-principle.txt` 与 `raw/docker-principle.txt` 逐字一致（本机 `go run` 同输出）：

```
内部工具 L1 保护=自主保护 备案=无需备案 测评=无需第三方测评 日志=30天(≥180:false) 演练=400天前(≤90:false)
一般业务 L2 保护=备案 备案=二级起 30 日内 测评=建议每两年一次 日志=200天(≥180:true) 演练=80天前(≤90:true)
支付平台 L3 保护=备案 备案=二级起 30 日内 测评=每年至少一次第三方测评 日志=180天(≥180:true) 演练=95天前(≤90:false)
```

`raw/native-pass.txt` 与 `raw/docker-pass.txt` 逐字一致：

```
AUDIT_DAYS=563 MIN=180
DRILL_AGE=67 MAX=90
CONTROLS=4/4
VERDICT=PASS
exit=0
```

失败路径（原生与 Docker 输出一致）：缺目录 exit 2、日志 99 天 exit 3、演练 198 天 exit 4、缺控制项证据 exit 5。见 `raw/native-fail-*.txt` 与 `raw/docker-fail-*.txt`。

## 浮动说明

- 原理版完全固定，输出不会漂。
- 生产版的天数随 `-today` 变化；正文与回显统一用 `2026-12-16` 作基准日，复跑时请传同一天。
- 日志保留天数取目录内最早文件的修改时间，`cp` 不带 `-p` 会重置时间戳；夹具请用 `cp -p` 或重新 `touch -t`。
- `go run` 会把子程序非 0 退出码包成 1；断言退出码要 `go build` 后直接跑二进制。
- 180 天是「六个月」的可计算折算，不是法律原文；正式口径按属地解释。

## 环境与边界

验证环境：远程 Ubuntu 24.04.1 / 内核 6.8.0-48 / Go 1.24.5 / Docker 29.10.2 / alpine:3.20；本机 go1.27.1/darwin 仅作原理版交叉验证。容器全部 `--rm`。远程只新建 `/root/luban31-20261216/`，未修改系统时间、未改 NTP 或日志配置、未删除远程既有内容；该目录保留待用户确认后再处理。
