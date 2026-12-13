# 29.7 从模型到服务边界：共变率示例区

对应书稿：[29.7 从模型到服务边界](../../../v2/L2-架构风格/29-领域建模与边界/29.7-从模型到服务边界.md)

本示例只回答一个问题：**两个上下文是不是总在同一个提交里被改？** 示例数据固定为 20 次提交，路径第一段是上下文名。

## 目录

- `main.go`：原理版，提交数据写在源码里，纯 Go 标准库，`go run main.go` 即可跑。
- `production/main.go`：生产版，从 `git log --name-only` 读真实提交；`-dry-run` 只计数不下结论；`-min-commits` 控制最少提交数。
- `raw/principle-raw.txt`：原理版真实回显。
- `raw/production-local-raw.txt`：本地 Git 仓库上的真实回显与 dry-run 回显。
- `raw/production-remote-raw.txt`：远程 Linux（Ubuntu 24.04，x86_64）上的真实回显。
- `raw/failure-paths-raw.txt`：两条真实失败路径的回显。

## 跑法

### 原理版

```bash
cd tools/examples/29.7-service-boundary
go run main.go
```

### 生产版

在本地建一个演示仓库（20 次提交，路径第一段为上下文名），然后运行：

```bash
repo=/tmp/luban-297-gitdemo
mkdir -p "$repo"
git init -q "$repo"
rows=(
  "trade/order.go trade/order_test.go pricing/price.go"
  "trade/order.go pricing/price.go"
  "trade/cancel.go pricing/refund_rule.go"
  "pricing/price.go pricing/coupon.go"
  "trade/order.go trade/cancel.go pricing/price.go"
  "inventory/stock.go trade/order.go"
  "inventory/stock.go inventory/lock.go"
  "fulfillment/ship.go fulfillment/ship_test.go"
  "fulfillment/ship.go notification/sms.go"
  "trade/order.go fulfillment/ship.go"
  "pricing/price.go pricing/coupon_test.go"
  "inventory/stock.go fulfillment/ship.go"
  "notification/sms.go notification/template.go"
  "trade/order.go pricing/price.go inventory/stock.go"
  "catalog/product.go catalog/product_test.go"
  "catalog/product.go pricing/price.go"
  "trade/cancel.go pricing/refund_rule.go fulfillment/ship.go"
  "fulfillment/ship.go trade/order_test.go"
  "notification/sms.go trade/order.go"
  "inventory/lock.go inventory/stock.go trade/order.go"
)
i=1
for row in "${rows[@]}"; do
  for f in $row; do
    mkdir -p "$repo/$(dirname "$f")"
    printf '%s #%s\n' "$f" "$i" > "$repo/$f"
  done
  git -C "$repo" add -A
  git -C "$repo" -c user.name=luban -c user.email=luban@example.com commit -q -m "commit $i"
  i=$((i+1))
done

ex=tools/examples/29.7-service-boundary
git -C "$repo" log --pretty=format:__COMMIT__ --name-only | go -C "$ex" run ./production
git -C "$repo" log --pretty=format:__COMMIT__ --name-only | go -C "$ex" run ./production -dry-run
```

`git log --name-only` 会把一次提交的多个路径放在同一行、用空格分隔；生产版按空白切分，并按路径第一段归上下文。

### 失败路径

```bash
mkdir -p /tmp/luban-297-notrepo
git -C /tmp/luban-297-notrepo log --pretty=format:__COMMIT__ --name-only
# fatal: not a git repository (or any of the parent directories): .git

# 在一个只有 2 次提交的仓库上运行生产版：
# 数据不足：只有 2 次可用提交，少于 -min-commits=3；不下边界结论
```

## 真实回显

原理版与生产版在本地得到同一组数字：

```text
pricing      × trade        共同改  6 次，共变率 0.67  ← 边界可疑：合并，或加防腐层
inventory    × trade        共同改  3 次，共变率 0.60  ← 边界可疑：合并，或加防腐层
```

远程 Linux 复核用同一组输入，数字一致；完整逐字回显见 `raw/` 目录。

## 浮动说明

- 共变率是提交历史的统计量。换成你的仓库、时间窗口或路径切分规则，数字会变；本章阈值 `0.6` 是经验线，不是数学定理。
- 示例只把路径第一段当上下文；真实仓库若有 `pkg/` 之类的共享目录，需先按团队约定映射，否则统计会把无关目录算成上下文。
- 演示仓库与临时二进制留在 `/tmp` 下，便于复核；示例程序只读 `git log`，不写仓库、不删文件。
