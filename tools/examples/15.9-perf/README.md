# 15.9-perf：Ubuntu 上用 perf 把 Go 程序跑成火焰图（实测记录）

对应正文：[15.9 性能剖析工具链：火焰图、perf、eBPF](../../../v2/L0-运行时底座/15-语言运行时/15.9-性能剖析工具链.md)。

本目录保存 2026-11-22 在 Ubuntu 24.04 / kernel 6.8.0-48-generic / perf 6.8.12 / x86_64（1 vCPU KVM）上从 `perf record` 到 `flamegraph.pl` 的原始记录。被测进程是 Go 程序 `cpu-burn`（编译时保留符号，没有加 `-ldflags="-s -w"`）；`stackcollapse-perf.pl` 与 `flamegraph.pl` 来自 Brendan Gregg 的 FlameGraph 仓库 commit `41fee1f`。

## 原始记录

- `raw/perf-env-summary.log`：内核 / CPU / 虚拟化环境、`perf.data` 大小与 CPU 计数头
- `raw/perf-availability.log`：`perf_event_paranoid` 4 → 1 的真实记录（`rc=0`）、`perf stat` / `perf record` 冒烟
- `raw/perf-flamegraph-run.log`：编译、启动 `cpu-burn`、`perf record -F 99 -g -p <pid> -- sleep 10`、`perf script`、折叠、渲染的完整回显
- `raw/perf-details.log`：`perf report -g none` 自耗时 Top、`perf script` 原始栈前 25 行、folded 前若干条
- `raw/perf-stat.log`：`perf stat -p <pid> sleep 5` 的整体指标

## 跑法（可抄）

```bash
# 0) 版本与权限
perf --version
cat /proc/sys/kernel/perf_event_paranoid     # 本机初始 4
sudo sysctl -w kernel.perf_event_paranoid=1  # 本机 rc=0

# 1) 编译并启动被测 Go 进程
go build -o cpu-burn ./cpu-burn
./cpu-burn & BURN=$!

# 2) 只采这个 PID，10 秒
perf record -F 99 -g -p "$BURN" -- sleep 10

# 3) 导出、折叠、渲染
perf script > out.perf
FlameGraph/stackcollapse-perf.pl out.perf > out.folded
FlameGraph/flamegraph.pl out.folded > flamegraph.svg
perf report --stdio | head -20
```

## 真实结果（摘自 raw/）

```text
perf version 6.8.12
6.8.0-48-generic
perf_event_paranoid=1
[ perf record: Captured and wrote 0.098 MB /root/perf-verify/perf.data (656 samples) ]
perf_script_lines=6939
folded_unique_stacks=18
svg rc=0
svg_bytes=23018
svg_rect_frames=51
```

`perf report --stdio` 摘要：`Total Lost Samples: 0`；自耗时 `work_math` 67.59%、`work_sort` 22.13%、`hash_bytes` 5.96%。

## 会漂的数与不会漂的数

- **会漂**：样本数（本次 656）、栈深度、`perf.data` 大小（824,725 B）、`perf script` 行数（6,939）、唯一栈数（18）、SVG 大小（23,018 B）与矩形数（51）、自耗时排名。
- **不会漂**：权限不足时要先查 `perf_event_paranoid`；`perf record -p` 的采样结束方式；`[unknown]` 占比超 10% 先修符号。

## 清理

`perf record` 的产物（`perf.data`、`out.perf`、`out.folded`、`flamegraph.svg`）都在本机当前目录，验证结束即可删除；`cpu-burn` 进程用 `kill $BURN` 或让脚本收尾。权限改过的机器用 `sudo sysctl -w kernel.perf_event_paranoid=4` 恢复。

## 未验证项

BCC / bpftrace 未安装未运行；`runtime/trace` 因 Go 安装缺 trace 工具未运行。正文已如实标注。
