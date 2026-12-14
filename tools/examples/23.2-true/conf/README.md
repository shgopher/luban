# chrony 配置说明

四份文件都是本次实跑用的原样文件，未做美化：

- `Dockerfile`：Ubuntu 24.04 + chrony 4.5 + iproute2。`CMD` 只是默认启动命令，实跑时用 `chronyd -d -x -f <conf>` 覆盖，`-x` 让它只测量、不改写宿主时钟。
- `server.conf`：时间源。`local stratum 10 orphan` 把本机时钟当第 10 层权威源，`allow 0.0.0.0/0` 允许客户端连入。
- `client.conf`：对时客户端。`server 172.20.0.2` 是本次 `luban232-ntpserver` 在 bridge 网络 `luban232-net` 里分到的 IP；换环境后要用 `docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' luban232-ntpserver` 查到实际 IP 再改这一行。`iburst minpoll 4 maxpoll 4` 是 16 秒固定轮询。
- `client-bad.conf`：指向不可达地址 `10.255.255.1`，用来采集 `Leap status: Not synchronised` 那份回显（失败路径 1）。

启动命令见上层 `README.md`。所有容器都是本次新建，清理命令也在上层 README，不碰系统原有时间配置。
