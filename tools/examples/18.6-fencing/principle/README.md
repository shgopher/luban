# 原理版：HTTP 存储层的 fencing 检查

[18.6 脑裂与防护](../../../v2/L1-分布式原理/18-数据复制/18.6-脑裂与防护.md) 的原理版，纯 Go 标准库。

```bash
cd tools/examples/18.6-fencing/principle
go vet ./...
go run .
```

`main.go` 起的 HTTP 服务把 epoch 写在临时目录的文件里；`/promote` 先把 epoch 升到 2，`/write?key=k_11&token=1` 在 token 小于 epoch 时返回 403。四个场景共用 t=1..13 / t=11 起的时间线，输出见 `raw.txt`（本机 Go 1.27.1/darwin）与 `raw-remote.txt`（远程 Go 1.24.5/linux），逐字一致。
