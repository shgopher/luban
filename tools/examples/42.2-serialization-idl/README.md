# 42.2 序列化与 IDL：可复跑示例

对应正文：[42.2 序列化与 IDL](../../v2/L4-组件与技术/42-远程调用/42.2-序列化与IDL.md)

## 环境

本机实测（macOS / Apple M1，2026-12-12）：

- Go 1.27.1（`go version`）
- `protoc --version` → `libprotoc 36.2`；生成文件头写的是 `protoc v7.36.2`（同一工具的新版编号，两种写法都来自本机输出）
- `protoc-gen-go v1.26.0`（`protoc-gen-go --version`，也写在生成文件头）
- `google.golang.org/protobuf v1.32.0`（`go.mod` / `go.sum` 钉死）

## 跑法

```bash
cd tools/examples/42.2-serialization-idl

# 1) 生成代码：把 .proto 变成 Go 类型（生成结果已入库，不生成也能跑第 2、3 步）
protoc -I proto --go_out=. --go_opt=module=idldemo \
  proto/order/v1/order.proto proto/order/v2/order.proto \
  proto/order/bad/order.proto proto/order/badsame/order.proto

# 2) 原理版：不装 protoc、不用第三方依赖，手算 varint / zigzag / tag / 跳过未知字段
GOPROXY=off go run ./principle        # 完整原理版，输出见 raw-principle.txt
GOPROXY=off go run ./principle/mini   # 正文里那段 20–40 行最小实现，输出见 raw-mini.txt

# 3) 生产版：真实 protoc 生成类型 + proto.Marshal/Unmarshal 的 v1/v2 对拍
GOPROXY=off go run .                  # 输出见 raw.txt

# 4) 保留编号失败：想复用 reserved 的编号 3，编译期就被拦住（预期失败，退出码 1）
protoc -I proto --go_out=. --go_opt=module=idldemo \
  proto/order/reservedfail/order.proto # 输出见 raw-reserved.txt
```

有网络时把 `GOPROXY=off` 去掉即可；本机离线跑通，所以保留 `off` 证明没有偷偷下载依赖。

## 这次实测回答了什么

| 问题 | 证据文件 | 结论 |
|---|---|---|
| `int32 -1` 为什么 11 字节、`sint32 -1` 为什么 2 字节 | `raw-mini.txt` / `raw-principle.txt` | `ffffffffffffffffff01` 十字节 + tag 一字节；zigzag 后只剩 `01` |
| 编号 1–15 的 tag 是否真只占一字节 | `raw-principle.txt` | `field 1 → 08`、`field 15 → 78`、`field 16 → 8001` |
| v1/v2 字节到底差在哪 | `raw.txt` | 公共前缀 12 字节；v2 的字段 4、5 追加在后面 |
| 旧代码读新消息会不会报错、回滚会不会丢新字段 | `raw.txt` | 不报错；未知字段原样保存在 `GetUnknown()`；再序列化与 v2 原始字节完全相同 |
| 复用编号、类型变了会怎样 | `raw.txt` | 线格式不同 → 字段被当未知值丢掉；线格式相同 → 静默安到新字段上；两者都不报错 |
| 什么错误才会真的报错 | `raw.txt` / `raw-reserved.txt` | 消息截断 → `proto: cannot parse invalid wire-format data`；复用 reserved 编号 → `protoc` 编译失败 |

## 注意

- `raw.txt` 里的中文按 UTF-8 编成 6 字节（`e5bca0e4b889`），改了消息内容数值会跟着变；tag 与整数编码不会变。
- `bad` / `badsame` / `reservedfail` 是**故意写错**的反面 proto，只在示例里演示事故，不要拿去当模板。
- 示例只演示序列化与 IDL 的字节契约，不含网络传输；RPC 的帧、超时、重试见 `42.1-rpc-stub`。
