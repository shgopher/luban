# 47.0 Nginx 上手 · 可复现实验包

对应正文：[47.0 Nginx 上手](../../../v2/L4-组件与技术/47-网关与入口/47.0-Nginx上手.md)。

全部回显来自一台 Ubuntu 24.04.1 LTS / x86_64 / Docker 29.10.2 的远程 Linux 机器。版本钉死：镜像 `nginx:1.28-alpine`（`nginx -v` 自报 **1.28.3**）、上游容器 `alpine:3.20`、回显服务用 Go **1.27.1** 交叉编译（远程机器没装 Go 也能跑）。原始输出见 [raw.txt](raw.txt)，共 13 段，含装、原理版、静态站点、单上游、upstream 轮询、四条失败路径、reload 进程对照、静态文件热改与清理验证。

## 文件

| 文件 | 作用 |
|---|---|
| `principle/main.go` | 原理版：30 行 Go「最小 nginx」，静态回文件 + `/api/` 转发 |
| `backend/main.go` | 上游回显服务，响应里自报名字、路径和收到的 Host 头 |
| `conf/nginx.conf.v1` | 阶段一：纯静态站点 |
| `conf/nginx.conf.v2` | 阶段二：`proxy_pass` 直连单台上游 |
| `conf/nginx.conf.v3` | 阶段三：`upstream` 两块上游轮询（最终配置） |
| `conf/nginx.conf.dead` | 失败路径 C：名单里塞一个没人监听的 `127.0.0.1:9999` |
| `www/index.html` | 静态页面，207 字节；脚本运行后会把它改成「它换内容了」 |
| `run.sh` | 一键脚本：从零起环境、跑完全部实验、再清理 |
| `*.linux-amd64` | 交叉编译好的二进制，远程机器没有 Go 时直接用 |

## 一键复跑

前提：Linux 机器、Docker 可用、80 端口空闲；`BASE=/root/n470`。把本目录拷到服务器的 `/root/n470/`，然后：

```bash
ssh root@<你的服务器>
bash /root/n470/run.sh          # 装 → 起 → 连 → 验 → 退，完整回显
bash /root/n470/run.sh down     # 只清理：容器、网络全部删除并验证
```

脚本自己会创建 `n470net` 网络、两台上游容器、`n470` nginx 容器，按 v1→v2→v3→失败路径的顺序改配置并 reload，最后 `nginx -s quit` 优雅退出、删容器和网络。`raw.txt` 是这一整套命令的原样回显。

想手动重跑单个阶段，用 `conf/` 下的四份配置覆盖 `/root/n470/conf/nginx.conf` 后执行：

```bash
docker exec n470 nginx -t
docker exec n470 nginx -s reload
```

日志走容器标准输出，用 `docker logs n470` 看，不要 `docker exec cat /var/log/nginx/*.log`——官方镜像里那两个文件是指向 `/dev/stdout`、`/dev/stderr` 的符号链接，`cat` 会挂住。

## 与正文对应

| 正文实验 | 复现方式 | 关键观察（raw.txt 段落） |
|---|---|---|
| 静态 200 / 404 与两本日志 | v1 + `curl -i /`、`/missing.html` | `Content-Length: 207`；access log 记现象，error log 记 `open() failed`（第 3–4 段） |
| 单上游 proxy_pass | v2 + `curl /api/echo` | 上游看到的 Host 被改成 `n470-backend-a:9001`（第 5 段） |
| upstream 轮询 | v3，连打四次 | a/b/a/b；Host 变成组名 `backend`（第 6 段） |
| 挂一台自动切换 | `docker stop n470-backend-a` | 用户仍 200；error log `113 Host is unreachable`（第 7 段） |
| 两台全停 | 再停 b | `502 Bad Gateway`；access log 记 502（第 8 段） |
| 端口上没人监听 | v3-dead + reload | error log `111 Connection refused`，用户仍 200（第 9 段） |
| reload = worker 换血 | reload 前后 `docker top n470` | master 880941 不变，worker 881588→881632（第 10 段） |
| 坏配置被拒 | 删掉 `proxy_pass` 行末分号 | `-t` 报 `unexpected "}" in nginx.conf:22`；reload 被拒，老配置继续 200（第 11 段） |
| 改静态文件不 reload | `sed -i` 改标题后 curl | 立即看到「它换内容了」（第 12 段） |
| 原理版三类请求 | 最小 nginx 监听 8080 | 静态、代理、停上游后 502；与生产版只有一台上游时的表现一致（第 2 段） |

## 浮动说明

- 日志时间戳、Docker 网段 IP（`172.18.x.x`）、进程号、连接编号每次都会变；正文保留的是本次实跑记录。
- upstream 失败的错误号取决于停容器的方式：容器被 stop 后 IP 回收 → `113 Host is unreachable`；IP 还在而进程不在 → `111 Connection refused`（第 9 段的 9999 就是这个）。两种都是真实回显。
- `nginx -t` 报错的行号随配置写法变化，复跑时以实际配置为准；本次是第 22 行。
- 原理版 Go 的 `ReverseProxy` 保留客户端 Host（`127.0.0.1:8080`），nginx 的 `proxy_pass` 默认改写 Host——正文用这个差异讲「代理会动请求头」。

## 已知坑

- 只挂单个 `nginx.conf` 文件进容器可能读到半截内容，务必挂整个 `/etc/nginx` 目录。
- 官方 nginx 镜像里 `/var/log/nginx/*.log` 指向标准输出，取日志用 `docker logs n470`。
- `pkill -f principle-linux-amd64` 会匹配到 ssh 远程命令自身而杀掉 shell，脚本里直接用记录的 PID `kill`。
- 复跑前确认 80 端口没被别的实验占用；脚本开头的 `reset` 只清 `n470` 系列容器和网络。
