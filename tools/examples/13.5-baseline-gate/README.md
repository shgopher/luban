# 13.5 系统基线加固 · 示例区

对应正文：[13.5 系统基线加固](../../../v2/L0-运行时底座/13-基础设施安全/13.5-系统基线加固.md)。

这一组脚本只做两件事：用纯 Go 程序把「观察值 → 判定 → 门禁」算一遍；再用真实 Linux 组件（OpenSSH、sysctl、audit 规则文件、Docker）取同一组值，验证同一套判据。两层使用同一份 11 项判据与同一组 before / after 输入；`gateway` 角色下 `net.ipv4.ip_forward=1` 是带变更单的例外，出分母但不静默。

## 前置条件

- 原理版：Go 1.21+；不依赖 Linux 命令、不联网、不读系统状态。
- 生产版：Linux 主机，root 或具备读 `/etc/shadow` 的权限；`sshd`、`sysctl`、`awk`、`grep`、`paste` 可用；容器项需要 Docker 与一个可 `docker inspect` 的容器。
- 本文实测：本机 macOS 15.6 / Apple M1 / Go 1.27.1 / Docker 29.9.2；远程 Ubuntu 24.04.1 LTS / Go 1.24.5 / Docker 29.10.2。

## 原理版

```bash
STATE=before ROLE=gateway go run main.go
STATE=after  ROLE=gateway go run main.go
CI=1 STATE=before ROLE=gateway go run main.go; echo "exit=$?"
```

`STATE` 只有 `before` / `after`；`ROLE` 只有 `gateway` / `host`。`CI=1` 时门禁 FAIL 返回 2。两端完整输出 sha1 都是 `3e638fb809ae221802fb09be1fcc94ba1536b04a`。

## 生产版

在远程临时目录里生成专用主机密钥，不改 `/etc/ssh`：

```bash
ssh-keygen -q -t ed25519 -N "" -f "$(pwd)/host_key"
HOST=$(pwd)/host_key

# 放行的默认容器与加固容器
docker run -d --rm --name luban135-before alpine:3.20 sleep 600
docker run -d --rm --user 1000:1000 --read-only --name luban135-after alpine:3.20 sleep 600

# 加固前
STATE=before ROLE=gateway \
  SSHD_CONFIG="$(pwd)/fixtures/sshd_before.conf" \
  HOST_KEY="$HOST" AUDIT_RULES=/dev/null CONTAINER=luban135-before \
  bash ./check_baseline.sh; echo "exit=$?"

# 加固后
STATE=after ROLE=gateway \
  SSHD_CONFIG="$(pwd)/fixtures/sshd_after.conf" \
  HOST_KEY="$HOST" AUDIT_RULES="$(pwd)/fixtures/audit.rules" CONTAINER=luban135-after \
  bash ./check_baseline.sh; echo "exit=$?"
```

加固前 `exit=2`，加固后 `exit=0`，逐行输出与原理版一致。完整回显在 [raw.txt](raw.txt)。

## 失败与可退

- 坏配置：`fixtures/sshd_bad.conf` 里的 `PermitRootLogin maybe` 让 `sshd -T` 返回 `unsupported option`，检查器 `exit=1`，不产生门禁分数。
- 角色写错：同一份加固配置按 `ROLE=host` 跑，`ip_forward` 例外撤销，计分 10/11、阻断项 1、门禁 FAIL，`exit=2`。
- 回退：把 `current.conf` 符号链接切回 `sshd_before.conf`，再跑回到 40% / FAIL；切回 `sshd_after.conf` 回到 100% / PASS。实测见 `raw.txt`。

## 浮动项与未验证项

- `sysctl` 值、容器内 `id -u`、`docker inspect` 的输出会随宿主机角色和启动参数变；正文只写这次实测的固定环境与回显，换机器要重跑。
- `audit_rules` 这次校验的是规则文件里四类规则是否齐备。远程主机 `auditd` 未安装、`auditctl` 不存在，运行层标为**未验证**：缺少已安装并启动的 auditd、内核 `CAP_AUDIT_CONTROL`、写入 `/etc/audit/rules.d/` 并用 `auditctl -l` 读回规则。正文不把配置层通过写成运行层通过。
- 脚本只在远程 `/tmp` 新建目录、文件、符号链接和一次性容器；未修改 `/etc/ssh`、sysctl 或正在运行的 SSH 服务。
