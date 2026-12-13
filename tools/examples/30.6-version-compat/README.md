# 30.6 服务版本与兼容 · 可复跑示例

对应正文：[30.6 服务版本与兼容](../../../v2/L2-架构风格/30-微服务/30.6-服务版本与兼容.md)

## 目录

- `principle/main.go`：20–40 行 Go 程序，算 5 个服务灰度时的组合覆盖率、流量覆盖率与补测优先级。只依赖标准库。
- `production/svc.go`：两个真实 HTTP 服务（v1 旧 / v2 新），v2 只加字段不改旧字段。
- `production/client.go`：新客户端的 tolerant / nodefault 模式，旧客户端的 oldstrict 模式。
- `production/nginx.conf`、`production/backend*.map`：nginx 1.27.5-alpine 按 `X-Api-Version` 路由；含错误配置与全回退配置。
- `production/verify.sh`：远程 Linux 一键验证脚本（启动自己的容器，不删除任何既有内容）。
- `raw.txt`：本机与远程两次完整真实回显。

## 跑法

原理版（本机即可）：

```bash
cd principle
go run main.go
```

生产版（需要一台 Linux + Docker 29.10.2 + Go 1.24.5，且 18080/18081/18082 端口空闲；已拉好 `nginx:1.27.5-alpine`）：

```bash
scp production/* root@<your-linux-host>:/root/luban306-306/
ssh root@<your-linux-host> 'cd /root/luban306-306 && bash verify.sh'
```

脚本可重复运行：容器已存在就启动，不重建、不删除；路由配置每次先恢复成正常版。

## 真实回显摘要

- 原理版：`组合总数 32；已测 6（组合覆盖率 18.8%）；流量覆盖率 73.0%`，两端逐字一致。
- 生产版：无版本头 → v1；`X-Api-Version: 2` → v2；旧严格解析器读 v2 报 `json: unknown field "amount_cents"`；新客户端无默认值读 v1 静默算出 `payable_cents=0`。
- 失败路径：v2 停止 → `HTTP 502`；网关 map 写错头名 → 带版本头也走 v1；回滚配置 → 全部回 v1；恢复配置 → v2 可达。

## 浮动说明

- 覆盖率与权重是固定输入算出的确定值，不随机器变化；Go 版本只影响编译，不影响输出。
- nginx reload 后的 `[notice] ... signal process started` 中 PID 与时间每次不同，正文只引用其后的响应体。
- 端口被占用时脚本会启动失败；先确认 18080/18081/18082 空闲，不要杀掉别人的进程。
