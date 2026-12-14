# 多数派判定

[18.6 脑裂与防护](../../../v2/L1-分布式原理/18-数据复制/18.6-脑裂与防护.md) 的多数派判定，纯 Go 标准库。

```bash
cd tools/examples/18.6-fencing/quorum
go run .
```

`main.go` 用 `alive >= n/2+1` 算能否写；见证者只计入 alive，不存数据。输出见 `raw.txt`（本机）与 `raw-remote.txt`（远程），逐字一致。
