#ifndef __EXECVE_H__
#define __EXECVE_H__

/* 内核态与用户态共用；字段顺序和大小两边必须一致。 */
struct event {
    __u32 pid;
    __u32 uid;
    char comm[16];
    char fname[64];
};

#endif /* __EXECVE_H__ */
