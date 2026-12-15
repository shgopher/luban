# 12.2 单体调度：可复跑实验

本目录是 12.2 节的全部实测来源。`main.go` 是原理版，`swarm-demo.sh` 是生产版；`raw.txt` 保存本机与远程的原始回显。

## 环境

| 端 | 系统 | Go | Docker |
|---|---|---|---|
| 本机 | macOS（darwin/arm64） | go1.27.1 | 29.9.2 |
| 远程 | Ubuntu 24.04.1 LTS（linux/amd64） | go1.24.5 | 29.10.2 |

远程通过 ssh 执行同样命令；远程回显经 `tr -d '\r'` 去掉 PTY 的回车符，除此之外不改一个字。

## 原理版

```sh
go run main.go
```

三台机器 n1(8,16)/n2(8,16)/n3(4,8)，六个任务按「可行性过滤 → 打分（放完后剩余最少者胜出）→ 绑定」依次落位；第二段把调度器在第 4 个任务后停掉，看后两个任务挂起。
两端逐字一致，sha1 `56d6d652cde720efb343e1488de41bfbb2bc77a6`（`local-principle.txt` / `remote-principle.txt`）。

## 生产版

```sh
sh swarm-demo.sh
```

用真实 Docker Swarm 的 manager 调度器放置 3 个带 CPU 预留/上限的 busybox 任务，再跑两条失败路径：约束无解、唯一节点被排空；最后恢复节点并删除本次创建的 `luban122-*` 服务，若 swarm 是本脚本创建的则退出 swarm。
`docker service create` 必须带 `-d`，否则在任务无法落位时 CLI 会一直等待收敛。

除 Docker 版本行外，两端逐字一致，sha1 `c271f75cfc3d2e3b0b5fff36070b7ca7d8ec0134`（`local-production.txt` / `remote-production.txt` 去掉 `Docker …` 行后）。

## 可退

脚本只创建/删除名字以 `luban122-` 开头的服务；若启动前 swarm 已激活则只删服务、不动 swarm，若由脚本初始化则最后 `docker swarm leave --force`。远程执行前后 `docker info --format '{{.Swarm.LocalNodeState}}'` 均为 `inactive`。
