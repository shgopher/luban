# 6.1 容器与虚拟机的本质差异 —— 示例区

对应节：[6.1 容器与虚拟机的本质差异](../../../v2/L0-运行时底座/6-容器技术/6.1-容器与虚拟机的本质差异.md)

## 跑法

### 原理版：UTS namespace（Linux，需 CAP_SYS_ADMIN）

```bash
docker run --rm --cap-add SYS_ADMIN \
  -v "$PWD/principle:/src" -w /src/uts \
  golang:1.24-alpine go run main.go
```

### 原理版：fork+exec 基准（Linux / macOS 均可）

```bash
cd principle/execbench && go run main.go
```

### 生产版：远程 Ubuntu + Docker

```bash
ssh root@<host> 'bash -s' < production/probe.sh
```

脚本只创建 `luban61-*` 临时容器，全部 `--rm`；不删除、不修改任何既有容器 / 镜像 / 文件。

## 真实输出

- `raw/remote-principle-uts.txt`：远程 Ubuntu 24.04.1 / Docker 29.10.2 / golang:1.24-alpine（go1.24.13），UTS namespace 内外 hostname 对照，外层 shell 前后两次读宿主 hostname 不变。
- `raw/remote-execbench.txt`：同一基准程序，远程单核 2G 上 200 次 fork+exec 平均 12.869656 ms/次。
- `raw/local-execbench.txt`：本机 macOS 14 / go1.27.1 / darwin/arm64，200 次平均 1.769849 ms/次。
- `raw/remote-docker-probe.txt`：生产版完整回显——共享内核（`uname -r` 两端逐字相同）、同一进程两个 PID（宿主侧 `NSpid: 3077253 1` / 容器内 `NSpid: 1`）、父链 `sleep → containerd-shim → systemd`（无 dockerd）、默认 capabilities 解码、`sethostname` 与 `sysctl` 两条失败路径、`--pid=host` 视图对照。

## 浮动说明

- 容器 ID（hostname 前 12 位）、宿主 PID、容器启动耗时、fork+exec 平均耗时每次都不同；正文只引用可复跑的命令与本次真实回显，不把浮动值当常数。
- /proc/sys 是否只读取决于运行参数，默认 Docker 下为只读；要用 `--privileged` 才可能写入，但那会改变宿主行为，示例区不这么做。
- 数字差异来自机器负载：远程 1 核 2G 的平均耗时约为 macOS 本的 7 倍，这是量级差，不是实现差。
