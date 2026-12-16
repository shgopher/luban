# 6.5 容器运行时 · 示例区

对应正文：[6.5 容器运行时（containerd / runc）](../../../v2/L0-运行时底座/6-容器技术/6.5-容器运行时.md)

本区给两层演示：原理版（读 OCI `config.json` 契约的最小 Go 程序）与生产版（远程 Ubuntu 上的真实运行时链证据）。

## 原理版：parse-config

- 源码：`principle/main.go`（纯标准库，约 60 行）；固定输入 `principle/config.sample.json`（字段取自远程真实容器）。
- 它做什么：读一份 OCI runtime-spec 的 `config.json`，打印 ociVersion、process、namespaces、cgroupsPath、seccomp。**程序不关心谁读这份契约**——runc、crun、Kata 读到的都是同一份，这就是「换运行时不换镜像」的根据。
- 跑法（无需任何容器运行时，装了 Go 就能跑）：

  ```bash
  cd principle
  go run main.go config.sample.json
  ```

- 三端跑法：本机 `go run`；远程原生 `go run`；远程 Docker 因宿主负载 50 导致容器内 `go run` 编译长时间不返回，改为**先在远程原生 `CGO_ENABLED=0 go build` 出静态二进制，再用 `docker run -v ... alpine:3.20 ./parsecfg` 在容器内执行**（仍是远程 Docker 真跑，只是不把编译放在容器里）。三处原始输出 sha1 均为 `d88f8814…`。
- 真实输出（`raw/local-go1.27.txt` / `raw/remote-go1.24-native.txt` / `raw/remote-docker-go1.24.txt` 三处逐字一致）：

  ```text
  ociVersion = 1.3.0
  process.args = [sleep 3000]  (cwd=/ uid=0 gid=0)
  namespaces(7) = mount network time uts pid ipc cgroup
  cgroupsPath = system.slice:docker:c1bf184d0610
  seccomp.defaultAction = SCMP_ACT_ERRNO
  ```

- 浮动说明：无。输入固定、纯解析，任何 Go 版本输出都一致；三端已比对同一 sha1。

## 生产版：远程 Ubuntu 真实运行时链

- 文件：`raw/remote-runtime-evidence.txt`（真实回显，含环境钉死与 cleanup）。
- 环境：Ubuntu 24.04.1 LTS / 内核 6.8.0-48-generic / Docker 29.10.2 / containerd v2.4.3 / runc 1.5.3 / go1.24.5 / cgroup v2。
- 采集到的事实（都来自真实回显，不是「预期输出」）：
  - 容器 1 号进程父链：`sleep(3121347) → containerd-shim-runc-v2(3121269) → systemd(1)`，**containerd/dockerd 不在父链上**。
  - 真实 `config.json`（containerd 生成）：7 种 namespace、`cgroupsPath=system.slice:docker:<id>`、`seccomp.defaultAction=SCMP_ACT_ERRNO`。
  - namespace inode 宿主/容器不同：`uts 4026531838 → 4026533575`；`NSpid: 3121347  1`。
  - `ctr -n moby containers ls`：容器由 containerd 在 moby namespace 下管理。
  - 失败路径 1：直接 `runc run` 无 rootfs → `invalid rootfs ... no such file or directory`，exit 1。
  - 失败路径 2：seccomp 只放行极少数 syscall → `operation not permitted`，exit 125；对照不加约束能列目录（exit 0）。
- 验证边界：`crictl` / `kubectl` 未安装、无 K8s 集群，故 **kubelet / CRI / SyncLoop / RuntimeClass 层未实机验证**，正文已标「缺什么条件」，不编造回显。

## 复跑前提

- 原理版：任意 Go 1.20+。
- 生产版：一台有 Docker + containerd + runc 的 Linux 主机；`jq` 用于读 config.json。自建容器一律 `--rm`，实验后删自建目录，不动既有内容。
