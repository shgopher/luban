# 11.14 内核启动链：从固件到 1 号进程

对应正文：[11.14 内核启动链：从固件到 1 号进程](../../../v2/L0-运行时底座/11-操作系统与内核基础/11.14-内核启动链-从固件到1号进程.md)。

本目录两层演示都可独立跑：

## 原理版：三个边界判据

```bash
cd principle
go run main.go
```

源码 39 行，只用 `fmt`。五组输入覆盖「引导器 / 固件或解压 / initramfs / 1 号进程 / 内核初始化」，手算表在正文同节。

- 本机：Go 1.27.1 darwin/arm64
- 远程：Ubuntu 24.04.1 / Go 1.24.5 linux/amd64
- 两端输出逐字一致，sha1 `2bd036dd6a5584c2c0426f9251bd64e63f12824f`

## 生产版：Ubuntu 节点现场

```bash
ssh root@<节点> 'bash -s' < production/probe.sh
```

`probe.sh` 只写入 `/tmp` 下的演练文件，不改 `/boot`、不改 NVRAM、不动正在运行的 systemd。包含：

- 启动事实：`/proc/cmdline`、PID 1、`/sys/firmware/efi`、`efibootmgr`、`/proc/version`
- 计时：`systemd-analyze`、`blame` 前 5 行、`systemctl is-system-running`，以及 `snapd.service` 的 `ActiveEnterTimestampMonotonic`（用来解释 `3w 1d` 是墙上时间跨度，不是 CPU 时间）
- 参数落点：`/etc/default/grub`、cgroup 控制器、THP、`panic`、`kexec_crash_loaded`、控制台
- 一次真实系统调用：`strace -e trace=openat cat /proc/cmdline`
- 成功路径：`grub-mkconfig -o /tmp/luban-11.14-grub.cfg`，退出码 0
- 两条失败路径：输出路径不存在（退出码 2）、`dracut` 未安装（退出码 127）
- 可退演练：改 `/tmp` 副本 → 从备份还原 → `cmp` 退出码 0

## 容器对照

```bash
docker run --rm alpine:3.20 sh -c 'echo PID1=$(cat /proc/1/comm); ls /boot 2>&1; command -v systemd-analyze || echo "systemd-analyze: not found"'
```

## 原始回显

[raw.txt](raw.txt) 收录本机、远程与容器三次真实回显。浮动项：远程 `uptime`、`blame` 耗时、容器 cmdline 的 VMID、`grub-mkconfig` 生成文件的 sha 会随环境与时间变化；正文只引用运行时抓取的那一组数值，并标出抓取时间。
