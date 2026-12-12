# 38.11 安全应急响应示例区

对应正文：[38.11 安全应急响应](../../../v2/L3-质量属性/38-安全/38.11-安全应急响应.md)。

## 原理版：时间账

```bash
cd tools/examples/38.11-security-incident
GO111MODULE=off go run principle/main.go
```

真实回显在 `raw/time-account.txt`。程序只做算术，不依赖任何外部组件；六个时间点与 2000 条/小时都是示例值，不是实测外传速率。改动时间点后，`raw/time-account.txt` 需要重新生成。

手算对齐：

- 入侵 `2026-03-02 14:00` → 告警 `03-03 09:00`：19.0h；
- 告警 → 认领 `09:40`：0.7h（40 分钟按 0.7h 显示）；
- 认领 → 遏制 `03-04 02:00`：16.3h；
- 入侵 → 遏制：36.0h，暴露量 `36.0 × 2000 = 72000` 条；
- 检测压到 1h：窗口变成 `36.0 − 19.0 + 1 = 18.0h`，暴露量 36000 条，降 50%。

## 生产版：只读取证脚本

```bash
bash -n production/sec-forensics.sh
MODE=plan ./production/sec-forensics.sh /tmp/sec-plan
```

`MODE=plan` 是默认值，只打印计划、不执行命令；`MODE=collect` 才会在 Linux 主机上逐条采集，结果写到传入的输出目录，不删除或修改被取证主机上的文件。脚本需要目标主机有相应命令与权限；`avml` / `winpmem` 只检查是否存在，不代替真正的内存镜像工具。

`MODE=plan` 的真实回显在 `raw/plan.txt`。`raw/forensics-excerpt.txt` 摘录自 2026-11-22 在 Ubuntu 24.04.1 / Linux 6.8.0-48-generic / 1 vCPU 主机上逐条实跑的 30 条取证命令；完整 283 行回显保留在 `审计报告/验证日志/2026-11-22/out/38.11-forensics-commands.log`。那次实测中 26 条 rc=0，4 条非 0：`avml`、`winpmem` 未安装，`crontab -l` 没有 crontab，`atq` 命令不存在；`ss -antp` 输出 125 行、`ps auxf` 146 行、`journalctl` 63725 行、journal 占用 78.4 MB、`journalctl -u k3s --since '1 hour ago'` 输出 1004 行。`dd` 只取了 `/dev/vda` 的前 1 MiB，未覆盖源盘；内存镜像工具当时没有可用镜像目标，未执行抓取。

## 未验证项

- `MODE=collect` 只在语法层检查过（本机 `bash -n` 通过），没有在真实受害主机上执行整脚本；逐条命令的真实输出来自上面那份 2026-11-22 日志。
- 网络隔离与回滚需要云平台安全组权限，本机没有对应凭证与实例，正文只给命令模板，标为未实测。
- Equifax 案例数字按课程材料转述，本节没有重新核验一手监管文件；引用时保留原口径，不混用。
