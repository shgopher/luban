# 14.0 环境与基础设施即代码 · 概论：示例区

对应节：[第 14 章概论](../../v2/L0-运行时底座/14-环境与基础设施即代码/0-概论.md)

本目录给两层可复跑证据：

| 层 | 文件 | 回答什么 | 实测环境 |
|---|---|---|---|
| 原理版 | `main.go` / `go.mod` | 五笔整数账怎么算出来 | macOS 15.6 / Apple M1 / Go 1.27.1；Ubuntu 24.04.1 / Go 1.24.5 |
| 生产版 | `desired.tf` / `prod-run.sh` | 真实 Terraform 怎么把「代码 → 现实 → 漂移 → 收敛」跑通 | Ubuntu 24.04.1 / Terraform 1.9.8 / `hashicorp/local` 2.5.2 |

## 前置

- 原理版：Go 1.24+，无需联网、无需数据库或云服务。
- 生产版：Linux 主机、Terraform 1.9.8、可安装 `hashicorp/local` 2.5.2（本次用同机已缓存插件，离线 `init`）。远程实测目录为 `/root/luban-14.0-prod-b`；`prod-run.sh` 用 `PROD_DIR` 指定目录，默认 `/root/luban-14.0-prod`。

## 原理版跑法

```bash
cd tools/examples/14.0-overview
go run .                       # 五笔整数账
```

真实回显保存在 `raw/local.txt`（本机）与 `raw/remote.txt`（远程），两端逐字一致，sha1 同为
`12b56523548e5e93b831dec413abd1da103f6d7a`。核心行：

```text
[1] 五维隔离：合规 13/15 格，越界 2 格
[2] 爆炸半径（网络可达 ∪ 凭证可达）： 共享账号+共享VPC=3 独立账号(同VPC)=3 独立VPC(共享账号)=3 独立集群+独立账号=1
[3] plan 动作：no-op=1 create=1 update=1 replace=1 destroy=1
[4] 漂移闭环：期望=info 手改=debug -> 差异 1 项，巡检 exit=2；回写后差异 0 项，巡检 exit=0
[5] state 切分：单本账锁 18 个资源，按环境切锁 6 个，放大 3 倍
```

五组数都是写死输入的教学算例，不是生产监控值；改 `main.go` 里的输入，输出会按同一公式变。

## 生产版跑法（远程 Linux）

```bash
# 在未使用过的目录里放入 terraform 二进制、.terraform 插件缓存、desired.tf 和 prod-run.sh
PROD_DIR=/root/luban-14.0-prod-b bash prod-run.sh
```

脚本依次做：`init` → `apply` 建基线 → `plan -detailed-exitcode` 报 0 → 手改 `runtime/app.env`
→ `plan` 报 2 → `apply` 收敛 → `plan` 再报 0 → 写入残缺 HCL 让 `validate` 报 1 → 从备份恢复再报 0。
完整原始回显见 `raw/terraform-prod.txt`，关键行：

```text
Apply complete! Resources: 1 added, 0 changed, 0 destroyed.
exit=0
No changes. Your infrastructure matches the configuration.
exit=0
Plan: 1 to add, 0 to change, 0 to destroy.
exit=2
Apply complete! Resources: 1 added, 0 changed, 0 destroyed.
exit=0
exit=1                         # 残缺 HCL 的 validate
Success! The configuration is valid.
exit=0                         # 从备份恢复后
```

漂移那一步用 `terraform plan -json` 另查过动作，得到 `"action":"delete"` 与 `"action":"create"`：
`local_file` 对内容变化按重建处理，文本 plan 里显示 `+ create`，退出码 2 才是巡检信号。

## 浮动说明

- 五笔账的数是算例，不随机器漂移；两端 sha1 一致。
- Terraform 的 `id=8d082dbb...` 是 `local_file` 按文件算出的标识，换路径或内容会变。
- 本文只跑 `local` provider 管本地文件；真实云资源的 provider、state 后端与锁配置见 14.2。
- `prod-run.sh` 只写脚本自己创建的目录，不删除任何已有文件；复跑请用新目录或先自行备份 state。
