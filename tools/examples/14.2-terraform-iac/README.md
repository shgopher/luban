# 14.2 Terraform 与声明式基础设施 · 示例区

对应节：[14.2 Terraform 与声明式基础设施](../../../v2/L0-运行时底座/14-环境与基础设施即代码/14.2-Terraform与声明式基础设施.md)。

两层演示：

- **原理版**（`principle/main.go`）：30 多行 Go，把 Terraform plan 的核心逻辑——「期望态 vs 实际态逐字段比对，按字段属性产出四类动作」——独立跑通，不需要云账号、不需要 Terraform。
- **生产版**（`production/`）：真实 Terraform 1.9.8 + local provider 2.5.2，在远程 Linux 上真实跑通 init → plan（四类动作）→ 漂移检测与纠正 → import → 版本失败路径 → destroy 可退。

## 跑法

原理版（本机或任意装了 Go 的机器）：

```bash
cd principle
go run main.go
```

生产版（需要 Linux + Terraform 1.9.8；本机无 terraform，用远程）：

```bash
# 1. 装钉死版本的 Terraform（Linux amd64）
cd /root/luban142/terraform
curl -fsSL -o tf.zip https://releases.hashicorp.com/terraform/1.9.8/terraform_1.9.8_linux_amd64.zip
unzip -o tf.zip && ./terraform version   # Terraform v1.9.8

# 2. 把 production/ 两个文件放到 /root/luban142/prod/，改 run.sh 里 TF 路径后运行
cd /root/luban142/prod && bash run.sh
```

`run.sh` 每次从干净 state 开始（`rm -f terraform.tfstate*`），可反复跑。

## 真实输出

- `raw/principle-local.txt`：本机 Go 1.27.1 / darwin arm64 的原理版输出。
- `raw/principle-remote.txt`：远程 Go 1.24.5 / linux amd64 的原理版输出，两者逐字一致。
- `raw/remote-terraform-2026-12-14.txt`：远程真实 Terraform 九步完整回显。

## 关键读数（正文引用，均可复现）

| 动作 | plan 里的标记 | 真实回显 |
|---|---|---|
| 原地更新 | `~ update in-place` | `Plan: 0 to add, 1 to change, 0 to destroy.` |
| 强制重建 | `must be replaced` | `Plan: 1 to add, 0 to change, 1 to destroy.` |
| 新建 | `+ create` | `Apply complete! Resources: 2 added, 0 changed, 0 destroyed.` |
| 漂移（state 丢失） | 文件在、state 无 → create | `Plan: 1 to add, 0 to change, 0 to destroy.` |
| 无漂移 | `No changes. Your infrastructure matches the configuration.` | 基线 plan |
| 版本失败路径 | `Error: Unsupported Terraform Core version` | `required_version = "= 9.9.9"` |
| 可退 | `Destroy complete! Resources: 2 destroyed.` | `out-prod.json 已删除` |

## 浮动说明

- `terraform_data` 的 `id` 是每次 apply 生成的 UUID，绝对值每次不同，**看动作类型与 `Plan:` 计数，不看 id**。
- `local_file` 的 `id` 是内容哈希，改内容就变（这正是它触发 replace 的原因）；基线值 `2a65ef...` 只在本组输入下成立。
- provider 首次 init 会显示 `Installing`，之后显示 `Reusing previous version`；两者都表示版本被锁定。
- 原理版输出在 Go 1.24 与 1.27 上逐字一致（无浮点、无时间、无随机）。

## 为什么不依赖云账号

原稿用 `aws_db_instance` 举例，但 AWS 需要真实账号与密钥，读者无法复现。生产版改用两个等价的本地替身，把「四类 plan 动作 + 漂移 + import + 可退」这些**机制**完整跑出来：

- `terraform_data`（Terraform 1.4+ 内置）：`triggers_replace` 复刻 `multi_az` 这种 ForceNew 字段的强制重建语义。
- `local_file`：把「期望态 vs 真实文件」变成看得见的漂移。

云上资源的差异只在 provider 和字段名，plan/state/import 的行为一致。
