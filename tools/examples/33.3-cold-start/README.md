# 33.3 Serverless / FaaS：冷启动概率与部署边界

两层演示，输入同为「每秒 0.001 次请求、空闲 600 秒回收」：

- 原理版 `main.go`：只算概率，不碰云平台。`go run .` 打印不同 λ 的冷启动概率与平均延迟，`raw.txt` 是 macOS arm64 / Go 1.27.1 的真实回显（与正文逐字一致）。
- 生产版 `production/main.go`：用真实 `net/http` 服务在本地复现「冷/热实例、预热鉴权、并发上限」三条平台行为。`go run ./production` + `curl` 的回显在 `production/raw-production.txt`；`go vet ./...` 通过。
- `production/template.yaml`：AWS SAM 模板（预置并发 1 个 + 每 5 分钟定时预热 + 并发上限 5）。**本机没有 AWS 账号，也没有 `aws` / `sam` 命令行工具，未在云上实跑**；`sam validate --lint` 与 `sam deploy --guided` 属于「未验证 + 缺账号与 CLI」，抄之前先 `aws --version` / `sam --version` 核对版本。

## 跑法

```bash
# 原理版
go run .                     # 对照 raw.txt

# 生产版（本地 HTTP 层）
cd production
COLD_MS=300 WARM_MS=5 MAX_CONCURRENT=1 WARM_TOKEN=secret go run .
# 另开终端：
curl -sS --noproxy '*' -H 'X-Tenant: tenant-A' http://127.0.0.1:18080/invoke
curl -sS --noproxy '*' -X POST -H 'X-Warm-Token: wrong' http://127.0.0.1:18080/warm
kill $(lsof -ti tcp:18080 | head -1)   # 可退
```

`COLD_MS` / `WARM_MS` 只是把 800ms / 12ms 按验证需要缩短，默认仍是 800 / 12。并发上限失败路径的复现方法见 `production/raw-production.txt` 里的 20 连发命令。
