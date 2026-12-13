# 生产版：SQLite 落盘的事件流与快照

版本：SQLite 引擎 3.46.0（`SELECT sqlite_version()` 实测），Go 驱动 `modernc.org/sqlite v1.34.5`，示例用 `go 1.24` 语法，本机 Go 1.27.1 编译验证。

```bash
go mod download
rm -f es324.db
go run . -cmd init
go run . -cmd append -type deposited -delta 100
go run . -cmd append -type withdrew -delta -30
go run . -cmd append -type deposited -delta 30
go run . -cmd rebuild
go run . -cmd snapshot
go run . -cmd append -type deposited -delta 5
go run . -cmd rebuild
```

完整命令序列与真实回显见上级 `../README.md` 和 `raw.txt`。表结构在 `initDB`：`events` 用 `(stream_id, seq)` 主键保证同一流里序号不重；`snapshots` 同主键，额外存 `driver` 字段，格式升级后旧快照会被拒绝而不是算错。

失败路径与可退：`dup` 触发 UNIQUE 约束报错（rc=1）；`bad-snapshot` 写入旧格式快照后 `rebuild` 拒绝加载（rc=1）；`rollback -seq 2` 删除 `seq>2` 的事件和快照，余额从 105 退到 70。
