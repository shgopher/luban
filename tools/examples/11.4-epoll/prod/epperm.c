// 普通文件加入 epoll 的失败路径验证。
// 编译：gcc -O2 -std=gnu11 -Wall -o epperm epperm.c
// 用法：./epperm <普通文件路径>
// 期望：epoll_ctl 返回 -1，errno=EPERM("Operation not permitted")。
// 原因：普通文件没有「就绪」概念——总是可读可写，加入 epoll 没有意义。
#define _GNU_SOURCE
#include <errno.h>
#include <fcntl.h>
#include <stdio.h>
#include <string.h>
#include <sys/epoll.h>
#include <unistd.h>

int main(int argc, char **argv) {
    if (argc != 2) { fprintf(stderr, "usage: %s <regular-file>\n", argv[0]); return 2; }
    int fd = open(argv[1], O_RDONLY);
    if (fd < 0) { perror("open"); return 1; }
    int epfd = epoll_create1(EPOLL_CLOEXEC);
    struct epoll_event ev = {0};
    ev.events = EPOLLIN;
    ev.data.fd = fd;
    int rc = epoll_ctl(epfd, EPOLL_CTL_ADD, fd, &ev);
    printf("epoll_ctl(ADD, 普通文件) rc=%d errno=%d(%s)\n", rc, errno, strerror(errno));
    close(fd);
    close(epfd);
    return 0;
}
