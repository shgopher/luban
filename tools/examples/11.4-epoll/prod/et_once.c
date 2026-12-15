// 反例：ET 模式收到事件后只 read 一次（不循环到 EAGAIN）。
// 编译：gcc -O2 -std=gnu11 -Wall -o et_once et_once.c
// 用法：./et_once <port>   客户端发一个 >4096 B 的包，服务器只读前 4096 B 就返回事件循环；
// 剩下的字节留在缓冲区，状态没变化，ET 不再通知——客户端读不到完整回显，超时挂死。
// 这是正文「ET 漏读后果」的真实可跑证据，与 epoll_echo.c 的正确写法形成对照。
#define _GNU_SOURCE
#include <arpa/inet.h>
#include <errno.h>
#include <fcntl.h>
#include <netinet/in.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/epoll.h>
#include <sys/socket.h>
#include <unistd.h>

#define BUF_SIZE 4096

static void set_nonblock(int fd) {
    int f = fcntl(fd, F_GETFL, 0);
    fcntl(fd, F_SETFL, f | O_NONBLOCK);
}

int main(int argc, char **argv) {
    if (argc != 2) { fprintf(stderr, "usage: %s <port>\n", argv[0]); return 2; }
    int port = atoi(argv[1]);
    int lfd = socket(AF_INET, SOCK_STREAM, 0);
    int one = 1;
    setsockopt(lfd, SOL_SOCKET, SO_REUSEADDR, &one, sizeof(one));
    struct sockaddr_in a = {0};
    a.sin_family = AF_INET;
    a.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
    a.sin_port = htons(port);
    if (bind(lfd, (struct sockaddr *)&a, sizeof(a)) < 0) { perror("bind"); return 1; }
    listen(lfd, 64);
    set_nonblock(lfd);

    int epfd = epoll_create1(EPOLL_CLOEXEC);
    struct epoll_event ev = {0};
    ev.events = EPOLLIN | EPOLLET;
    ev.data.fd = lfd;
    epoll_ctl(epfd, EPOLL_CTL_ADD, lfd, &ev);
    struct epoll_event evs[32];
    char buf[BUF_SIZE];
    printf("et_once listening on 127.0.0.1:%d （ET 只读一次的反例）\n", port);
    fflush(stdout);

    for (;;) {
        int n = epoll_wait(epfd, evs, 32, -1);
        for (int i = 0; i < n; i++) {
            int fd = evs[i].data.fd;
            if (fd == lfd) {
                for (;;) {
                    int cfd = accept(lfd, NULL, NULL);
                    if (cfd < 0) break;
                    set_nonblock(cfd);
                    struct epoll_event cev = {0};
                    cev.events = EPOLLIN | EPOLLET;
                    cev.data.fd = cfd;
                    epoll_ctl(epfd, EPOLL_CTL_ADD, cfd, &cev);
                }
                continue;
            }
            // 反例核心：只 read 一次，不循环到 EAGAIN。
            ssize_t r = read(fd, buf, sizeof(buf));
            if (r > 0) { ssize_t w = write(fd, buf, r); (void)w; /* 只回这一次 */ }
            else if (r == 0) { close(fd); }
        }
    }
}
