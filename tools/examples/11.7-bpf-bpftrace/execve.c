#define _GNU_SOURCE
#include <errno.h>
#include <linux/types.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <bpf/libbpf.h>
#include "execve.h"
#include "execve.skel.h"

static int print_event(void *ctx, void *data, size_t len)
{
    struct event *e = data;
    printf("PID=%-6d UID=%-5d COMM=%-12s FILE=%s\n",
           e->pid, e->uid, e->comm, e->fname);
    return 0;
}

static int prog_attach(void)
{
    struct execve_bpf *skel;
    struct ring_buffer *rb;
    int err, i;

    skel = execve_bpf__open_and_load();
    if (!skel) {
        fprintf(stderr, "open_and_load 失败：内核可能没有 BTF，或权限不足\n");
        return 1;
    }
    err = execve_bpf__attach(skel);
    if (err) {
        fprintf(stderr, "attach 失败：%s\n", strerror(-err));
        execve_bpf__destroy(skel);
        return 1;
    }
    rb = ring_buffer__new(bpf_map__fd(skel->maps.events), print_event, NULL, NULL);
    if (!rb) {
        fprintf(stderr, "ring_buffer__new 失败：%s\n", strerror(errno));
        execve_bpf__destroy(skel);
        return 1;
    }

    printf("探针已挂载，5 秒内在本机执行几次 ls / 即可看到事件\n");
    for (i = 0; i < 50; i++)
        ring_buffer__poll(rb, 100); /* 每次最多等 100 ms，合计 5 s */

    ring_buffer__free(rb);
    execve_bpf__destroy(skel); /* close(fd) = 卸载，不需要 unload 命令 */
    return 0;
}

int main(void)
{
    return prog_attach();
}
