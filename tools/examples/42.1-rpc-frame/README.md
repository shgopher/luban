# 42.1-rpc-frame：用 net.Pipe 看清 RPC 的七步

[42.1 RPC 原理与 Stub](../../../v2/L4-组件与技术/42-远程调用/42.1-RPC原理与Stub.md) 的原理版配套代码。

这一版故意不用 gRPC：一条内存管道、一个 4 字节长度前缀、一层 JSON 序列化，把“序列化 → 组帧 → 传输 → 拆帧 → 分发 → 执行 → 回传”七步全部摊开。它证明协议本身长什么样，**不**证明生产环境的延迟与吞吐。

## 跑法

```bash
cd tools/examples/42.1-rpc-frame
go run .

# 2 字节长度前缀的截断实验
go test -v -run TestTwoByteLengthPrefixTruncates .
```

只需要 Go 1.27，无第三方依赖。

## 真实输出（本机：macOS / Apple M1 / Go 1.27.1）

```text
① 一次 Add(2,3)：请求 44 字节 + 响应 13 字节，结果 5
② 同一个 user：JSON 52 字节，二进制 17 字节（3.1 倍）
   JSON：{"ID":1001,"Name":"张三","Age":32,"City":"上海"}
```

```text
=== RUN   TestTwoByteLengthPrefixTruncates
    framing_test.go:20: 写入消息体 70000 字节，2 字节前缀写进去的是 4464
    framing_test.go:24: 读端按前缀只读 4464 字节，缓冲区还剩 65536 字节
    framing_test.go:25: 剩下的字节会被当成下一帧的长度前缀 → 整条连接的消息边界从此错位
    framing_test.go:29: 换成 4 字节前缀：写 70000，读回 70000
--- PASS: TestTwoByteLengthPrefixTruncates (0.00s)
```

## 每一段在证明什么

| 段 | 真实发生的事 | 证明的结论 |
|---|---|---|
| ① | 请求 44 B、响应 13 B，结果 5 | 一次 RPC 至少有一次序列化、两次 `Write`（头 + 体）、一次反序列化 |
| ② | JSON 52 B，固定宽度二进制 17 B | 字段名与数字转字符串是 JSON 的主要开销 |
| 测试 | 70000 截成 4464 | 2 字节长度前缀的上限是 65535，超了不报错、直接截断 |
