# 7.0 原理版：直连 apiserver 看 Pod 的 watch 事件

正文 `7.0-kubectl上手.md` 的原理版。它把 `kubectl get pods -w` 背后的那件事摊开：一条带 `watch=1` 的 HTTP GET 长连接，服务端有变化就推一行 JSON，客户端逐行解码。

## 跑法

先在 `../7.0-kubectl-basics/` 跑一遍 `run.sh`，让 `d70` 集群和 `demo` namespace 存在；然后：

```sh
cd /Users/shgopher/Desktop/family/luban/tools/examples/7.0-kubectl-watch

# 从 kubeconfig 提取三样认证材料（CA 验服务端，client.crt/key 证明客户端身份）
KUBECONFIG=/tmp/k7   # 换成你自己的 kubeconfig 路径
kubectl config view --raw -o jsonpath='{.clusters[0].cluster.certificate-authority-data}' | base64 -d > ca.crt
kubectl config view --raw -o jsonpath='{.users[0].user.client-certificate-data}'         | base64 -d > client.crt
kubectl config view --raw -o jsonpath='{.users[0].user.client-key-data}'                 | base64 -d > client.key

SERVER=$(kubectl config view --minify -o jsonpath='{.clusters[0].cluster.server}')
go build -o watch .

# 后台挂着，再去删一个 Pod
./watch -server "$SERVER" -seconds 20 > watch.out 2>&1 &
kubectl -n demo delete pod -l app=demo --wait=false
sleep 8
cat watch.out
```

`raw.txt` 是正文引用的那次运行：连上后先收到两条 ADDED（已有 Pod 的当前状态），删 Pod 后依次收到 MODIFIED → 新 Pod ADDED（Pending）→ 旧 Pod Failed → DELETED。时间戳是事件**到达客户端**的时刻，不是服务端发生的时刻。

## 为什么这样写

- 只用标准库：`crypto/tls` + `x509` 处理 kubeconfig 里的证书，`net/http` 发请求，`encoding/json.Decoder` 逐行读流。没有 client-go，是为了让「kubectl = HTTP 客户端」这件事不被库遮住。
- `watch=1` 让请求不返回；`resourceVersion=0` 表示从服务端当前最新版本开始推（先给一遍现有对象，再推增量）。
- `context.WithTimeout` 是必需的：watch 请求本身会永远挂着，不给超时程序不会自己退出。
- 正文里 Deployment 的自愈不是「它盯着的到某个信号」——它和这里一样，是在 watch 流里看到 Pod 消失，再把实际数量与 `replicas` 对比，然后补齐。
