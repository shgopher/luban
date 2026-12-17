# 52.2 静态检查：漏斗、ratchet 与 diff 门禁

对应书稿：[52.2 静态检查](../../v2/L5-工程效能/52-持续集成/52.2-静态检查.md)。

## 实测环境

优先在远程 Ubuntu 服务器的 Docker 里跑（本机 macOS 只复现符号链接那一条）。实测：远程 Ubuntu 24.04，Docker 29.10.2，镜像 `golang:1.27.1-bookworm`（容器内 Go 1.27.1 linux/amd64）。

工具版本钉死：`staticcheck 2026.2.2 (0.8.2)`、`golangci-lint v2.15.0`（built with go1.27.0）、旧版对照 `golangci-lint v1.52.2`。预编译包来自各自 GitHub Release。

```bash
# 远程服务器一次性准备
mkdir -p /root/luban-verify/522
curl -sSL -o /root/luban-verify/522/staticcheck.tgz \
  https://github.com/dominikh/go-tools/releases/download/2026.2.2/staticcheck_linux_amd64.tar.gz
curl -sSL -o /root/luban-verify/522/golangci.tgz \
  https://github.com/golangci/golangci-lint/releases/download/v2.15.0/golangci-lint-2.15.0-linux-amd64.tar.gz
cd /root/luban-verify/522 && tar xzf staticcheck.tgz && tar xzf golangci.tgz
docker pull golang:1.27.1-bookworm
```

## 原理版：40 行看懂 ratchet

`principle/gate-min.go` 只依赖标准库。key 取「文件 + 规则码 + 消息」，不含行号——插入几行代码不该让整份基线失效。

```bash
docker run --rm -v "$PWD/principle":/work -w /work golang:1.27.1-bookworm sh -c '
printf "pkg/a.go:12:5: assignment to nil map (SA5000)\n" > baseline.txt
printf "pkg/a.go:20:5: assignment to nil map (SA5000)\n" > report.txt
go run gate-min.go; echo "EXIT=$?"
printf "pkg/a.go:20:5: assignment to nil map (SA5000)\npkg/c.go:3:1: should omit comparison to bool constant (S1002)\n" > report.txt
go run gate-min.go; echo "EXIT=$?"
'
```

真实回显见 `raw/gate-min.txt`：行号从 12 漂到 20 仍是「新增 0 条」；加入 `pkg/c.go` 的 S1002 后返回 1。

## 生产版：vet / staticcheck / golangci-lint 三层对比

`production/coupon.go` 是同一个 10 行样例：一个写错位置的量词（SA1000）和一个 nil map 写入（SA5000）。

```bash
docker run --rm -v "$PWD/production":/work -w /work golang:1.27.1-bookworm sh -c '
export PATH=/root/luban-verify/522/staticcheck:/root/luban-verify/522/golangci-lint-2.15.0-linux-amd64:$PATH
printf "module example.com/checkout\n\ngo 1.27\n" > go.mod
echo "$ go vet ./..."; go vet ./...; echo "EXIT=$?"
echo "$ staticcheck -f stylish ./..."; staticcheck -f stylish ./...; echo "EXIT=$?"
echo "$ golangci-lint config verify"; golangci-lint config verify; echo "EXIT=$?"
echo "$ golangci-lint run ./..."; golangci-lint run ./...; echo "EXIT=$?"
'
```

`production/.golangci.yml` 是标准集（config verify 返回 0）；`.golangci-all.yml` 把 staticcheck checks 设成 `["all"]`，多出一条 ST1000。完整真实回显见 `raw/core.txt` 与 `raw/allchecks.txt`。

`production/lintgate.go` 是带 `-update`、路径归一化、只显示前 10 条的生产版基线闸门；回显见 `raw/gate.txt`。

## diff 门禁的符号链接坑

在容器里把同一个 git 仓库挂到两个路径，一处真实路径、一处符号链接：

```bash
docker run --rm \
  -v /root/luban-verify/522/diffreal/sc-git:/repo \
  -v /root/luban-verify/522/golangci-lint-2.15.0-linux-amd64:/tools \
  golang:1.27.1-bookworm sh -c '
ln -sfn /repo /repo-link
cd /repo && /tools/golangci-lint run --new-from-rev=HEAD ./...
cd /repo-link && /tools/golangci-lint run --new-from-rev=HEAD ./...
'
```

真实回显见 `raw/diff-gate.txt`：真实路径返回 1 issues，符号链接路径返回 `0 issues.`——静默漏报，不是报错。

## 浮动说明

- `staticcheck -f stylish` 在本环境打印绝对路径 `/work/checkout/coupon.go`；正文用相对文件名是为易读，规则码与消息逐字一致。
- `golangci-lint run` 会额外打印命中的源码行和 `^` 指示符；正文只保留关键几行，完整回显在 `raw/`。
- 热缓存耗时（本机容器实测，1 文件样例）：`gofmt` 约 4–5 ms、`go vet` 约 270–290 ms、`staticcheck` 约 0.37 s、`golangci-lint` 约 0.7 s；冷缓存首轮 `go vet` 可到 32 s。大仓按包数增长，正文给的区间是量级判断，不是这台机器的基准测试。
- 旧版 `golangci-lint v1.52.2` 在 Go 1.27.1 下另报 `panic: unsupported version: 4`；macOS Homebrew 路径下还会见到 `package unsafe is not in std`，两者都是「linter 与编译器版本耦合」的表现。
- 所有验证用 `--rm` 容器，跑完即删；远程工作目录 `/root/luban-verify/522` 只写入、不删除原有内容。
