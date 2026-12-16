# 7.4 配置与密钥 · 示例区

两层演示，输入同为「配置从 info 改成 debug」：

| 层 | 目录 | 回答什么 | 依赖 |
|---|---|---|---|
| 原理版 | `principle/main.go` | 四种注入方式在「配置改了」之后的更新差别，用 Go 标准库模拟 | 仅 Go，不装 K8s |
| 生产版 | `production/run.sh` + `manifests/*.yaml` | 真集群里文件/环境/subPath 的实际表现、失败回什么错、怎么退 | kind v0.26.0 + kindest/node:v1.31.0 + kubectl v1.31.0 |

## 原理版

```bash
cd principle && go vet main.go && go run main.go
```

固定输入、无随机数，本机 Go 1.27.1 / darwin 与远程 Ubuntu 24.04.1 / Go 1.24.5 / linux 输出逐字一致：

```text
账1 env 注入：启动值=info，改成 debug 后进程看到=info
账2 卷挂载：文件=debug，进程缓存=info → 文件更新≠进程重读
账3 subPath：文件仍是=info，改成 debug 后不更新
账4 Secret：原文=db-password-123 → base64=ZGItcGFzc3dvcmQtMTIz → 解码=db-password-123（可逆=不是加密）
账5 指纹：v1=06271baf v2=0b8e9e99 相同=false
```

原始回显：`raw/principle-local.txt`、`raw/principle-remote.txt`（两文件 sha1 同为 `b4b43124…`）。

## 生产版

在远程 Ubuntu 24.04.1 上用 kind 起单节点集群，只操作自建命名空间 `d74-demo`：

```bash
export PATH=/root/luban74-verify-20261215/bin:$PATH
kind create cluster --name d74 --image kindest/node:v1.31.0 --wait 420s
kind get kubeconfig --name d74 > /root/luban74-verify-20261215/kubeconfig-d74
export KUBECONFIG=/root/luban74-verify-20261215/kubeconfig-d74
bash /root/luban74-verify-20261215/production/run.sh
```

清单与 `production/` 平级放在 `manifests/`，因为 `run.sh` 里 `M="$HERE/../manifests"`；不要塞进 `production/manifests/`。

十笔账：ConfigMap/Secret/immutable 三种对象、四种注入一起挂（env/卷/subPath/Secret/Downward API/SA token）、改配置后只有文件变、env 引用不存在 key 失败、immutable 原地改被拒、checksum 注解触发滚动、回滚。可退：脚本末尾只删自己创建的命名空间。

原始回显：`raw/production-remote.txt`。远程只建 `/root/luban74-verify-20261215/` 与自建 kind 集群 `d74`，公钥 BatchMode 登录，口令未使用、未落盘，未删除远程既有对象。
