/* 故意写错：验证器必须静态证明程序会终止，这个循环没有出口。 */
#include "vmlinux.h"
#include <bpf/bpf_helpers.h>
#include <bpf/bpf_tracing.h>

char LICENSE[] SEC("license") = "GPL";

SEC("tracepoint/syscalls/sys_enter_execve")
int bad(struct trace_event_raw_sys_enter *ctx)
{
    volatile int i = 0;
    while (1) {
        i++;
    }
    return i;
}
