# 14.3 配置管理与漂移检测：示例区

对应节：[14.3 配置管理与漂移检测](../../v2/L0-运行时底座/14-环境与基础设施即代码/14.3-配置管理与漂移检测.md)

本目录给两层可复跑证据：

- 原理版：`main.go`，Go 标准库实现期望态与实际态的规范化 diff 与分级动作。
- 生产版：`desired.tf`，Terraform 1.9.8 + `hashicorp/local` 2.5.2，在 Linux 主机上检测真实文件配置的漂移。

## 前置

- 原理版本机：`go 1.21+`（实测 macOS/arm64 Go 1.27.1；远程 Ubuntu 24.04 Go 1.24.5）。
- 生产版远程：Linux 主机（实测 Ubuntu 24.04.1）、Terraform 1.9.8、网络可访问 Terraform Registry。
- 远程目录固定为 `/root/luban-14.3`，文中命令均在该目录执行。

## 原理版跑法

```bash
cd tools/examples/14.3-drift-detect
go run .
STRICT=1 go run . 2>&1 | tail -3
go build -o /tmp/drift-detect-143 .
STRICT=1 /tmp/drift-detect-143 >/dev/null 2>&1; echo "exit=$?"
```

真实回显：6 项输出中 5 项漂移、4 项告警、1 项自动纠正、忽略 4 个服务端字段；
`go run` 严格模式显示 `exit status 2`（进程退出码为 1），编译后二进制退出码为 2。

## 生产版跑法（远程 Linux）

```bash
# 远程：
cd /root/luban-14.3
./terraform init -input=false -no-color
./terraform apply -auto-approve -input=false -no-color
./terraform plan -detailed-exitcode -input=false -no-color; echo "exit=$?"   # 0

printf 'LOG_LEVEL=debug\nDB_POOL=20\nIMAGE=v1.2.0\n' > runtime/app.env
./terraform plan -detailed-exitcode -input=false -no-color | sed -n '1,10p'  # 漂移，exit=2

./terraform apply -auto-approve -input=false -no-color                       # 收敛，exit=0
./terraform plan -detailed-exitcode -input=false -no-color; echo "exit=$?" # 回到 0
```

失败路径 1（配置错误）：`badcfg/main.tf` 只有未闭合的资源块，`./terraform plan -detailed-exitcode`
报 `Unclosed configuration block`，退出码 1。

失败路径 2（状态丢失）：`./terraform state rm local_file.app_config` 后，真实文件仍在，
但状态里没有该资源，`./terraform plan -detailed-exitcode` 返回 2，提示将创建该资源。
恢复：`./terraform apply -auto-approve -input=false -no-color`。

## 浮动说明

- Terraform 会在升级时提示新版本；本示例固定 1.9.8，锁定文件固定 `hashicorp/local` 2.5.2。
- 时间戳、采样字段等数值会随环境变化；示例里写死是为了让两端输出逐字一致。
- 远程验证完成后，目录内保留 `runtime/app.env` 与 Terraform 状态作为可复查现场。
