# 11.16 权限、隔离与安全边界：示例与原始回显

对应正文：[11.16 权限、隔离与安全边界](../../../v2/L0-运行时底座/11-操作系统与内核基础/11.16-权限隔离与安全边界.md)

环境：Docker 镜像 `ubuntu:24.04`（内核 `7.0.14-linuxkit`、架构 `aarch64`）与 `golang:1.27.1-bookworm`（Go 1.27.1）。所有容器都加 `--rm`，不修改宿主机用户、文件或 sysctl。

## 复现命令

```bash
# 1. root 容器的身份、能力、seccomp、umask、setuid 位、namespace 与 LSM 可见性
docker run --rm ubuntu:24.04 sh -c 'id; grep -E "^(Uid|Gid|CapEff|Seccomp|NoNewPrivs)" /proc/self/status; umask 022; touch a; stat -c "%a %A" a; umask 077; touch b; stat -c "%a %A" b; cp /bin/true /tmp/suid && chmod 4755 /tmp/suid && stat -c "%a %A" /tmp/suid; for n in cgroup ipc mnt net pid user uts time; do printf "%s " "$n:$(readlink /proc/self/ns/$n)"; done; echo; cat /sys/kernel/security/lsm; cat /proc/self/attr/current'

# 2. 非 root 读 /etc/shadow
docker run --rm --user 65534:65534 ubuntu:24.04 sh -c 'id; grep -E "^(Uid|Gid|CapEff)" /proc/self/status; head -c 1 /etc/shadow'

# 3. 只保留 NET_BIND_SERVICE 一个能力
docker run --rm --cap-drop=ALL --cap-add=NET_BIND_SERVICE ubuntu:24.04 sh -c 'grep ^CapEff /proc/self/status'

# 4. Go 程序主动降权
docker run --rm -v "$PWD/drop:/work" -w /work golang:1.27.1-bookworm sh -c 'GO111MODULE=off go run main.go'

# 5. seccomp 拦截 keyctl：默认 vs unconfined
docker run --rm -v "$PWD/seccomp:/work" -w /work golang:1.27.1-bookworm sh -c 'GO111MODULE=off go run main.go'
docker run --rm --security-opt seccomp=unconfined -v "$PWD/seccomp:/work" -w /work golang:1.27.1-bookworm sh -c 'GO111MODULE=off go run main.go'

# 6. setuid 在本地文件系统生效、在带 nosuid 的共享卷上失效
docker run --rm --security-opt seccomp=unconfined -v "$PWD/suid:/work" -w /work golang:1.27.1-bookworm sh -c 'GO111MODULE=off go build -o /tmp/suid main.go && chmod 4755 /tmp/suid && echo "== local /tmp ==" && setpriv --reuid=65534 --regid=65534 --clear-groups /tmp/suid; echo "== nosuid bind /work =="; cp /tmp/suid /work/suid-bin && chmod 4755 /work/suid-bin && setpriv --reuid=65534 --regid=65534 --clear-groups /work/suid-bin; rm -f /work/suid-bin; grep " /work " /proc/mounts'
```

## 原始回显

- `raw/status-root.txt`：`CapEff=00000000a80425fb`、`Seccomp=2`、`NoNewPrivs=0`，umask 644/600，setuid 位 `4755 -rwsr-xr-x`，8 个 namespace inode；本容器里 `/sys/kernel/security/lsm`、`/sys/module/apparmor/parameters/enabled` 不存在，`/proc/self/attr/current` 返回 `Invalid argument`（容器没暴露 LSM 视图，不是这些机制不存在）。
- `raw/nobody-shadow.txt`：`--user 65534:65534` 后 `CapEff=0000000000000000`，读 `/etc/shadow` 报 `Permission denied`。
- `raw/cap-drop-all.txt`、`raw/cap-net-bind.txt`：全删能力为 `0000000000000000`，加回 `CAP_NET_BIND_SERVICE` 为 `0000000000000400`。
- `raw/drop-privilege.txt`：`before: uid=0 euid=0` → `after: uid=65534 euid=65534`，`open_shadow_err=open /etc/shadow: permission denied`，`CapEff=0000000000000000`。
- `raw/seccomp-default.txt` / `raw/seccomp-unconfined.txt`：`keyctl_err=operation not permitted` vs `keyctl_err=invalid argument`。
- `raw/suid-nosuid.txt`：本地 `/tmp` 下 `real=65534 effective=0`；共享卷 `/work` 下 `real=65534 effective=65534`，挂载选项里带 `nosuid`。

## 边界

- 未验证：AppArmor/SELinux 实际策略、`NoNewPrivs=1` 下 setuid 行为、`--privileged` 与默认 capability 集合的完整逐位差异。本容器没有 securityfs 与 LSM 模块，缺一台启用 AppArmor/SELinux 的 Linux 主机。
- `setgroups`/`setgid`/`setuid` 顺序不能反：先把 UID 改成非 0，再调 `setgid` 可能就没有权限了。
