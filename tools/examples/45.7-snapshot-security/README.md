# 45.7-snapshot-security：快照恢复与权限实测

对应正文：[45.7 快照、恢复与权限](../../../v2/L4-组件与技术/45-检索与搜索引擎/45.7-快照恢复与权限.md)。

## 跑法

前置：Docker，Elasticsearch 8.15.3 单节点，开启安全（自动生成 TLS 自签证书），挂 `/tmp/es457-backup` 作为 `path.repo=/backup`。

```bash
cd tools/examples/45.7-snapshot-security
bash setup.sh          # 起 es457，监听 127.0.0.1:9201（HTTPS）
bash run.sh > raw.txt 2>&1
bash teardown.sh       # 删容器、数据卷、备份目录
```

## 文件

| 文件 | 内容 |
|---|---|
| `setup.sh` | 起 `es457`（带 `ELASTIC_PASSWORD`、`path.repo=/backup`），清理旧快照目录 |
| `run.sh` | 无凭据 401 / 明文 HTTP 失败；建 `orders`；注册 `fs` 仓库并 `_verify`；建 `snap-1`；删索引 404；恢复计数 3；建角色 `orders_reader`/用户 `reader`；读 `orders` 允许、读 `secret` 与删 `orders` 拒绝；发 API Key 验证边界 |
| `raw.txt` | 原始回显（本机 2026-12-18） |

## 边界

- 仅验证 `fs` 仓库；S3/GCS 仓库需要对应插件与云端权限，未在本机跑。
- SLM 定时快照未跑（单节点实验不必）；生产要另配并做恢复演练。
- `curl -k` 仅用于本机自签证书实验；生产应信任 CA 并校验主机名。
- 口令与 key 都是一次性实验值，跑完即删容器。
