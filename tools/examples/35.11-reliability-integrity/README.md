# 35.11 可靠性与数据完整性：演示包

对应正文：[35.11 可靠性与数据完整性](../../../v2/L3-质量属性/35-可用性/35.11-可靠性与数据完整性.md)

## 复跑

```bash
cd principle && go run .        # Go 1.24+，无第三方依赖
cd production && ./run.sh       # sqlite3 3.43.2 + shasum 6.02
```

`raw/principle.txt` 与 `raw/production.txt` 是正文引用的真实回显，逐字粘贴自上面两条命令。

## 目录

| 路径 | 是什么 |
|---|---|
| `principle/main.go` | 双副本 + CRC32 校验 + scrub 修复 |
| `production/run.sh` | sqlite3 建库、备份校验、页损坏检测、恢复与篡改拦截 |
| `raw/principle.txt` | 原理版真实输出 |
| `raw/production.txt` | 生产版真实输出 |
