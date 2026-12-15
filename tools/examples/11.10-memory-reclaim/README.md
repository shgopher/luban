# 11.10 内存回收：可复跑实验与归档回显

本目录对应 [11.10 内存回收](../../../v2/L0-运行时底座/11-操作系统与内核基础/11.10-内存回收-水位-page-cache-swap与OOM.md)。

- `main.go`：原理版，纯 Go 整数账，不依赖 Linux 组件，`go run` 即可跑。
- `local-principle.txt`：本机 Go 1.27.1（darwin/arm64）真实回显。
- `raw.txt`：原稿中已归档的真实 Linux 回显（原案例机器 2 CPU / 8GB；Docker Desktop LinuxKit 容器 Alpine 3.20、内核 7.0.14-linuxkit、8 vCPU / 4GB / 1GB swap）。逐字抄录，没有重新生成。
- `remote-status.txt`：本次远程实测为什么没跑成的原始记录。

## 环境

| 端 | 系统 | Go | 状态 |
|---|---|---|---|
| 本机 | macOS（darwin/arm64） | go1.27.1 | 原理版已跑 |
| 远程 | 用户提供的 Ubuntu 24.04.1 服务器 | 未知 | SSH 被安全审批拦截，未验证 |

## 原理版

```sh
cd tools/examples/11.10-memory-reclaim
go run main.go | tee local-principle.txt
```

程序把归档 `/proc/zoneinfo` 的 `min=6336` 当输入，按内核固定算式算出 `low=7920`、`high=9504`，再判定四个剩余页数分别走哪条分配路径，最后算一笔回收账（扫 1200 页、收回 900 页、回收率 75%、回收后 7236 页仍低于 low）。

本机真实回显（sha1 `ed62afb896809a5407e86440e0ff6a7260e3816c`）：

```text
min=6336 low=7920 high=9504
充足 free=12000 -> fast
偏高 free= 8000 -> fast
偏低 free= 7000 -> kswapd
危险 free= 5000 -> direct reclaim
scan=1200 steal=900 ratio=75%
free_after=7236 (<low=7920 -> kswapd continues)
```

没有 `remote-principle.txt`：远程连接没有建立，不能伪造双端一致。需要补时照上面的命令在远程跑一次，输出应逐字相同（程序只用整数运算，与系统无关）。

## 生产版

生产版的命令、环境前提与真实回显都写在正文的「生产版」H2 里；原始回显集中在 `raw.txt`。包含两条真实失败路径：

1. cgroup v2 OOM：`dd` 被杀、`memory.events` 的 `oom_kill=1`、dmesg 带 `constraint=CONSTRAINT_MEMCG`。
2. `O_DIRECT` 让 `cachetop` 少算约 40 倍：观测工具的失败路径，靠 `strace` 的 `openat(..., O_DIRECT)` 定性，去掉 `O_DIRECT` 后命中数从 1024 变成 40960。

## 浮动说明与边界

- `min/low/high` 是每 zone 的页数，不同机器、不同 `min_free_kbytes` 下必然不同；正文里的 6336/7920/9504 只对应归档的那台容器。
- `nr_dirty_threshold` 归档里正文曾写 178434、回显块写 178168，两者不一致；本次统一采用回显块的 178168（约 697MB），差异在正文审查报告里记录。
- `sar -r -S` 归档回显的尾列 `%com` 被源材料截断，不拿它做判断。
- `drop_caches`、`sysctl -w`、`swapoff` 都会改系统状态；原案例里的 `drop_caches` 只在实验机上做过，生产机不要照抄。
- 远程 SSH 与本机 `docker run` 都被环境安全审批拦截，生产版没有本次新跑的回显；需要复验时先解决审批问题。

## 可退

- 脏页参数回滚：把改动前 `sysctl -a | grep vm.dirty` 的留档值逐个写回；不要只改一半。
- swap 清理：`swapoff -a && swapon -a` 前先确认 `SwapUsed` 小于剩余内存，否则 `swapoff` 本身会触发 OOM。
- 实验用的 cgroup 限制：停掉实验进程后把 `memory.max` 写回 `max`；不删除已有 cgroup 或其它实验产物。
