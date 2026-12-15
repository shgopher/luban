#!/bin/bash
# 在 Ubuntu 节点上只读观察启动链；唯一写入是 /tmp 下的演练文件。
export LC_ALL=C
set +e

hr() { echo; echo "=== $1 ==="; }

hr ENV
date -u +%Y-%m-%dT%H:%M:%SZ
hostname
uname -a
head -5 /etc/os-release
command -v go && go version

hr TOOLS
for t in systemd-analyze grub-mkconfig grub2-mkconfig dracut lsinitrd efibootmgr strace; do
  p=$(command -v "$t" 2>/dev/null)
  if [ -n "$p" ]; then echo "$t -> $p"; else echo "$t -> MISSING"; fi
done

hr BOOT_FACTS
echo "cmdline: $(cat /proc/cmdline)"
echo "pid1: $(cat /proc/1/comm)"
echo "uptime: $(cat /proc/uptime)"
echo "dmesg_head: $(dmesg 2>&1 | head -1)"
echo "journal_linux_version: $(journalctl -k -b 2>&1 | grep -m1 'Linux version' || echo NOT_IN_BUFFER)"
ls -ld /sys/firmware/efi 2>&1
efibootmgr 2>&1 | head -2

hr SYSTEMD
systemd-analyze 2>&1
echo "--- blame top 5 ---"
systemd-analyze blame 2>&1 | head -5
echo "--- is-system-running ---"
systemctl is-system-running 2>&1

hr CGROUP
mount | grep cgroup | head -3
echo "controllers: $(cat /sys/fs/cgroup/cgroup.controllers 2>&1)"

hr KERNEL_STATE
echo "THP: $(cat /sys/kernel/mm/transparent_hugepage/enabled 2>&1)"
echo "panic: $(cat /proc/sys/kernel/panic 2>&1)"
echo "panic_on_oops: $(cat /proc/sys/kernel/panic_on_oops 2>&1)"
echo "kexec_crash_loaded: $(cat /sys/kernel/kexec_crash_loaded 2>&1)"
echo "consoles: $(cat /proc/consoles 2>&1)"
echo "default_grub_cmdline: $(grep -E '^GRUB_CMDLINE_LINUX=' /etc/default/grub 2>&1)"
strace -f -e trace=openat -o /tmp/luban-11.14-strace.log cat /proc/cmdline >/dev/null 2>&1
echo "strace_openat:"
head -3 /tmp/luban-11.14-strace.log 2>&1

hr GRUB_DRY_RUN
grub-mkconfig -o /tmp/luban-11.14-grub.cfg 2>&1
echo "GRUB_EXIT=$?"
wc -l /tmp/luban-11.14-grub.cfg 2>&1
sha1sum /tmp/luban-11.14-grub.cfg 2>&1
echo "generated_entries:"
grep -m 4 -E '^[[:space:]]*(linux|initrd)[[:space:]]' /tmp/luban-11.14-grub.cfg 2>&1

hr FAIL_BAD_OUTPUT_PATH
grub-mkconfig -o /proc/1/grub.cfg 2>&1
echo "BAD_EXIT=$?"

hr FAIL_MISSING_DRACUT
dracut --version 2>&1
echo "DRACUT_EXIT=$?"

hr ROLLBACK_REHEARSAL
mkdir -p /tmp/luban-11.14-rollback
cp -a /tmp/luban-11.14-grub.cfg /tmp/luban-11.14-rollback/grub.cfg.bak
cp -a /tmp/luban-11.14-grub.cfg /tmp/luban-11.14-rollback/grub.cfg.work
printf '# temporary bad line\n' >> /tmp/luban-11.14-rollback/grub.cfg.work
echo "dirty_lines=$(wc -l < /tmp/luban-11.14-rollback/grub.cfg.work)"
cp -a /tmp/luban-11.14-rollback/grub.cfg.bak /tmp/luban-11.14-rollback/grub.cfg.work
cmp -s /tmp/luban-11.14-rollback/grub.cfg.bak /tmp/luban-11.14-rollback/grub.cfg.work
echo "ROLLBACK_CMP_EXIT=$?"
sha1sum /tmp/luban-11.14-rollback/grub.cfg.bak /tmp/luban-11.14-rollback/grub.cfg.work

echo
echo "=== DONE ==="
