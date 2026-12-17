# 38.13 审计、检测与漏洞管理：演示包

对应正文：[38.13 审计、检测与漏洞管理](../../../v2/L3-质量属性/38-安全/38.13-审计、检测与漏洞管理.md)

## 复跑

```bash
cd principle && go run .     # Go 1.24+，无第三方依赖
cd production && ./run.sh    # Go 1.27.1 + curl 8.7.1；监听 127.0.0.1:18092
```

`raw/principle.txt` 与 `raw/production.txt` 是正文引用的真实回显。

## 目录

| 路径 | 是什么 |
|---|---|
| `principle/main.go` | SHA-256 哈希链审计、失败登录检测、漏洞 SLA 计算 |
| `production/main.go` | 真实 HTTP 服务：追加审计事件、/verify 哈希链校验、/detect、/vulns |
| `production/run.sh` | 写入→校验→篡改→409→备份恢复对拍 |
| `raw/principle.txt`、`raw/production.txt` | 真实输出 |
