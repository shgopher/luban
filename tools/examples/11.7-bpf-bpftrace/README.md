# 11.7 eBPF 实测示例

## 环境

Ubuntu 24.04.1 LTS / Linux 6.8.0-48-generic / x86_64 / 1 vCPU / 1.9 GB（阿里云 ECS）。
登录用户是 **root**；以下所有命令都直接以 root 执行，不需要 `sudo`。

版本钉死：`bpftrace v0.20.2`、`bpftool v7.4.0 (using libbpf v1.4)`、
`Ubuntu clang 18.1.3`、`go1.22.2 linux/amd64`、`github.com/cilium/ebpf v0.16.0`。

## 文件

| 文件 | 用途 |
|---|---|
| `execve.bt` | bpftrace 一行探针（最短闭环） |
| `trigger.sh` | 制造三次可控的 execve 事件 |
| `execve.h` | 内核态和用户态共用的 `struct event` |
| `execve.bpf.c` | tracepoint 程序，写 ringbuf |
| `execve.c` | libbpf 用户态：open_and_load → attach → poll |
| `main.go` | Go 侧 `cilium/ebpf`：加载同一份 `.o`，读 ringbuf |
| `bad.bpf.c` | 故意写错的无限循环，用来取 verifier 的真实拒绝日志 |
| `run.sh` | 一条命令复跑全部步骤 |
| `raw.txt` | 上述全部命令的真实回显 |
| `principle/main.go`、`principle/go.mod` | 原理版：四条判定 + ringbuf 上限的 38 行 Go，标准库可跑 |
| `raw-principle.txt` | 原理版本机 Go 1.27.1 与远程 Go 1.24.5 双端回显（逐字一致） |

## 复跑

```bash
bash run.sh
```

前提：Linux 内核 ≥ 5.2 且有 `/sys/kernel/btf/vmlinux`，debugfs/tracefs 已挂载，root 身份。
macOS 没有 Linux 内核，跑不了；Docker Desktop 的 LinuxKit 内核通常也没有 BTF。

## 读法

原理版单独在 `principle/`：`cd principle && go run .`，不需要 root、不需要 BTF；四行输出说明「验证 / 挂载 / ringbuf 上限」这三件事的先后顺序，与生产版是另一组数据。

`raw.txt` 按「装 → 起 → 连 → 验 → 退 → 三条失败路径」排列：

- **起**：`bpftrace -l` 看探针是否存在；`bpftrace execve.bt` 挂上后跑 `trigger.sh`，抓到 4 条 execve。
- **起（可分发）**：`bpftool btf dump` → `clang -target bpf` → `bpftool gen skeleton` → `gcc -lbpf`，最终只分发一个静态二进制，目标机不需要 LLVM 和内核头文件。
- **连**：`main.go` 只写用户态，内核态仍是 C；Go 侧加载同一份 `execve.bpf.o`。
- **验**：`bpftool feature probe` 列程序类型；`bpftool prog list` 在程序运行时能看到 `handle_execve`（id、tag、xlated/jited 字节数）。
- **退**：程序进程退出即卸载（0 → 1 → 0）；只有 `BPF_OBJ_PIN` 钉在 `/sys/fs/bpf` 的对象要 `rm`。
- **失败路径**：权限（非 root 建 map 报 `Operation not permitted`）、资源满（map `max_entries=1` 写第二个 key 报 `Argument list too long`）、配置错（无限循环被 verifier 拒：`infinite loop detected at insn 2`）。

`bpftrace` 用 `timeout 8` 限时，退出码 124 是预期结果，说明探针被自动卸掉了。
