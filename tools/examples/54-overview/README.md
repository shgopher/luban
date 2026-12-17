# 54 章概论 · 五件事的可复跑算例

对应节：[第 54 章 制品与部署 · 概论](../../../v2/L5-工程效能/54-制品与部署/0-概论.md)。

## 跑法

前置：Go 1.20+（验证用 1.24.5），无需联网、无需任何外部组件。

```bash
cd tools/examples/54-overview
go run main.go
```

Docker（远程 Ubuntu 24.04 + Docker 29.10.2 已验证）：

```bash
docker run --rm -v "$PWD":/src -w /src golang:1.24-alpine go run main.go
```

## 五件判断

| 编号 | 概念 | 判断 | 对应主场 |
|---|---|---|---|
| [1] | 制品 | tag 可重指向；身份看 digest（内容哈希），不看名字 | 54.1 不可变制品 |
| [2] | 仓库 | 按 tag 拉拿到覆盖后的字节，按 digest 拉锁死原字节 | 54.2 镜像与仓库 |
| [3] | 编排 | 期望与实际的差叫漂移；控制器收敛到期望，失败沿历史版本退 | 54.3 部署编排 |
| [4] | 一致性 | 白名单内差异放行（WARN），白名单外阻断（FATAL，默认 exit1） | 54.4 环境一致性 |
| [5] | 注入 | 构建期焊死要重建，启动期要重启，运行期可热读 | 54.5 配置注入 |

## 真实输出（三端逐字一致）

```text
[1] 制品：tag=1.2.0 先是 f29d7f70 后被覆盖成 1020dfab；同名=false，同字节=false
[2] 仓库：按 tag 拉→1020dfab（会变）；按 digest f29d7f70 拉→f29d7f70（锁死）
[3] 编排：期望3 实际1 → 收敛后3，已一致=true，收敛前漂移=true；失败沿历史版本退
[4] 一致性：FATAL=2 WARN=2；有 FATAL → 默认 exit1，报告模式 exit0
[5] 注入 build：改值→重建制品=true，重启进程=true
[5] 注入 start：改值→重建制品=false，重启进程=true
[5] 注入 run  ：改值→重建制品=false，重启进程=false
```

## 浮动说明

`f29d7f70` / `1020dfab` 是 `build-A` / `build-B` 两串字节的 sha256 前 8 位，纯内容哈希，与 Go 版本、操作系统、CPU 无关，任何环境重跑都不变。输入全部写死，没有随机数、没有系统时间，所以五件判断的输出在三端（远程 Docker / 远程原生 / 本地）逐字一致。

## 原始回显

- `raw/overview-remote-docker.txt`：远程 Ubuntu + Docker `golang:1.24-alpine`（用户优先）
- `raw/overview-remote-native.txt`：远程 Ubuntu 原生 Go 1.24.5
- `raw/overview-local.txt`：本地 macOS Go

远程只写 `/tmp/luban540/`，容器全部 `--rm`；远程机器上其他任务的容器与文件均未触碰、未删除。
