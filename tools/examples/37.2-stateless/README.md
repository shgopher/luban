# 37.2-stateless：无状态化的三笔账 + 一份真的会话外置演示

[37.2 无状态化](../../../v2/L3-质量属性/37-扩展性/37.2-无状态化.md) 的配套程序，两部分：

- 根目录 `main.go`：算三笔账（滚动/随机重启踢掉多少人、扩容搬多少会话、JWT 吊销窗口）。`go run .` 即可，不需要任何外部服务。
- `production/main.go`：真的把会话写进 Redis，起两个实例，杀掉其中一个，验证用户无感。

## 一、算账程序（原理版）

```bash
cd tools/examples/37.2-stateless
go run .        # 打印五组数字，约 0.3 秒
go vet ./...    # 静态检查
```

环境：go1.27.1 darwin/arm64，Apple M1，macOS 15.6。输出见 `raw.txt`，逐行对应正文「把三笔账算清」一节。数字会漂的部分：一致性哈希的 15.6% 取决于虚拟节点数（这里每节点 200 个），换哈希函数或虚拟节点数会变；取模的 83.3% 是 10→12 的固定结果，不漂。

## 二、生产版：会话放进 Redis

前置：本机装 Docker。镜像钉死 `redis:7-alpine`（digest `sha256:7f7d30b7…`，2026-12 拉取）。依赖钉死 `github.com/redis/go-redis/v9 v9.7.3`（见 `go.mod`）。

```bash
# 1 起 Redis（只创建容器，命令里不含任何删除动作）
docker run -d --name luban372-redis -p 6379:6379 redis:7-alpine redis-server --appendonly no
docker exec luban372-redis redis-cli ping     # → PONG

# 2 起两个实例（两个终端，或 & 后台）
cd tools/examples/37.2-stateless/production
go run . -addr :8081 -instance A
go run . -addr :8082 -instance B

# 3 在 A 登录，拿 cookie；用同一个 cookie 打到 B
curl -c /tmp/cj -X POST localhost:8081/login -d 'user=alice'
curl -b /tmp/cj localhost:8082/whoami          # → alice，尽管登录发生在 A

# 4 杀掉 A，再打到 B
kill <A 的 PID>
curl -b /tmp/cj localhost:8082/whoami          # → 还是 alice，用户无感
```

真实回显见 `production/raw.txt`。两条失败路径也在那里：

- 无效 cookie → `HTTP 401`（会话查不到）。
- `docker stop luban372-redis` 让存储不可达 → `HTTP 503`（应用直接返回存储故障，不伪装成登录失效）。

可退：会话格式/代码有问题时，`docker start luban372-redis` 恢复存储即可；应用本身无本地状态，重启任意实例不丢会话。回滚到「会话在内存」只需把 `main.go` 的 `rdb.Set` / `rdb.Get` 换回进程内 map，但那就退回有状态，滚动发布会重新踢人。

> 说明：演示容器 `luban372-redis` 被保留（未删除）；演示结束后两个 Go 进程已停止。脚本/命令中没有删除远程或本地对象。
