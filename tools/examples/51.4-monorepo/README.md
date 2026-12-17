# 51.4 单体仓库 vs 多仓库 · 示例区

对应章节：[51.4 单体仓库 vs 多仓库](../../../v2/L5-工程效能/51-版本与协作/51.4-单体仓库vs多仓库.md)。

两层演示：原理版用固定种子把「一次提交改 1–3 个包 → 沿反向依赖求闭包 → p50/p90/p99」走完，手算能对；生产版用真实 Go 工作区与真实 git 稀疏检出，给出命令、退出码、可退路径。

## 跑法

```bash
# 原理版：纯标准库，固定种子，三端输出逐字一致
cd principle && GO111MODULE=off go run main.go

# 生产版：参数是一个全新的目录（脚本自建全部夹具）
sh production/run.sh /tmp/luban514-prod-local
```

前置：Go 1.21+（实测本机 go1.27.1/darwin、远程 Ubuntu 24.04.1 go1.24.5）。生产版还需要 git（实测本机 2.56.0、远程 2.43.0）；远程 Docker 里 `golang:1.24-alpine` 没有 git，改用 `golang:1.24-bookworm`。

远程一键复跑（文件已放在 `/root/luban514-20261216/`）：

```bash
ssh root@<host> 'cd /root/luban514-20261216 && go run principle/main.go'
ssh root@<host> 'cd /root/luban514-20261216 && docker run --rm -v $PWD:/w -w /w golang:1.24-alpine go run principle/main.go'
ssh root@<host> 'cd /root/luban514-20261216 && docker run --rm -v $PWD:/w -w /w golang:1.24-bookworm sh production/run.sh /w/prod-docker'
```

## 真实输出

原理版（本机 / 远程原生 / 远程 Docker 三端逐字一致，sha1 `bffd65d2e50ab7c7138fb8f5b4cc3970dc87b84c`）：

```
仓库: 120 包（10 平台包 + 110 服务）· 提交: 400 次
直接改动: p50=2 p90=3 max=3
受影响闭包: p50=2 p90=83 p99=120 max=120 均值=16.23
全量: 2460 秒 (41.0 分钟)
只测受影响(中位): 100 秒 (1.7 分钟) → 省 96%
只测受影响(p90):  1720 秒 (28.7 分钟) → 省 30%
平台包 svc000 闭包=120 包 · 服务包 svc119 闭包=1 包
```

生产版关键回显（远程原生与远程 Docker `golang:1.24-bookworm` 除 ENV 行外逐字一致；本机只差 `cat` 报错末尾的空行）：

```
MODULES=example.com/mono/a,example.com/mono/b | example.com/mono/a,example.com/mono/b
BUILD_EXIT=0
b.go:3:8: missing go.sum entry for module providing package example.com/mono/a (imported by example.com/mono/b); to add:
	go get example.com/mono/b
EXIT=1
SPARSE_LIST=services/a
CHECKED_OUT=./services/a/a.go ./services/a/go.mod
cat: services/b/b.go: No such file or directory
EXIT=1
ADD_BACK_EXIT=0
AFTER_DISABLE=./.github/CODEOWNERS ./docs/readme.md ./services/a/a.go ./services/a/go.mod ./services/b/b.go ./services/b/b_test.go ./services/b/go.mod
```

完整回显：`raw/local-principle.txt`、`raw/local-prod.txt`、`raw/remote-native.txt`、`raw/remote-docker.txt`、`raw/remote-docker-prod.txt`。

## 假设与浮动说明

- 原理版的 120 包 / 400 次提交 / 每包 20 秒 + 固定 60 秒都是**示例约定**，不是某家公司的实测 CI 数；随机种子固定为 42，所以三端数字可复现。
- `p90=83`（69% 的包）来自「10 个平台包串成链、110 个服务依赖平台包」这个形状；换个依赖形状，分位数会变，这正是「闭包由依赖形状决定」的证据。
- 平台包 `svc000` 的闭包是 120，服务包 `svc119` 的闭包是 1——前者改动要全量回归，后者只测自己。
- 生产版的两个失败路径是故意造的：`GOWORK=off` 关掉工作区、`sparse-checkout` 不检出 B 目录；`-` 号路径与可退步骤都由脚本自建夹具，可反复重跑。
- `golang:1.24-alpine` 不带 git，生产版换用 `golang:1.24-bookworm`；这是环境差异，不是结论差异。
- 远程只创建 `/root/luban514-20261216/` 及其中自建目录，容器全部 `--rm`；未删除远程任何既有内容，口令未使用、未落盘（公钥 BatchMode）。
