#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_tracing.h>
#include "execve.h"

/* 单共享环形缓冲：5.8+ 首选，大小必须是页大小的整数倍。 */
struct {
    __uint(type, BPF_MAP_TYPE_RINGBUF);
    __uint(max_entries, 1 << 20); /* 1 MiB */
} events SEC(".maps");

char LICENSE[] SEC("license") = "Dual BSD/GPL";

SEC("tracepoint/syscalls/sys_enter_execve")
int handle_execve(struct trace_event_raw_sys_enter *ctx)
{
    struct event *e = bpf_ringbuf_reserve(&events, sizeof(*e), 0);
    if (!e)
        return 0; /* 环满即丢：eBPF 里不能阻塞 */

    e->pid = bpf_get_current_pid_tgid() >> 32; /* 高 32 位是 TGID */
    e->uid = bpf_get_current_uid_gid();
    bpf_get_current_comm(&e->comm, sizeof(e->comm));
    /* ctx->args[0] 是用户态指针，必须走 helper，且先定上界 */
    bpf_probe_read_user_str(e->fname, sizeof(e->fname), (void *)ctx->args[0]);

    bpf_ringbuf_submit(e, 0);
    return 0;
}
