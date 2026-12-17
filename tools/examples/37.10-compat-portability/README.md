# 37.10 兼容性与可移植性：演示包

对应正文：[37.10 兼容性与可移植性](../../../v2/L3-质量属性/37-扩展性/37.10-兼容性与可移植性.md)

## 复跑

```bash
cd principle && go run .     # Go 1.24+，无第三方依赖
cd production && ./run.sh    # Go 1.27.1 + curl 8.7.1；监听 127.0.0.1:18081
```

`raw/principle.txt` 与 `raw/production.txt` 是正文引用的真实回显。

## 目录

| 路径 | 是什么 |
|---|---|
| `principle/main.go` | JSON 加字段/严格模式/缺字段/改名，以及 objectStore 接口隔离 |
| `production/server/main.go` | v1/v2 版本化 HTTP 服务、废弃响应头、ENABLE_V2 回退开关 |
| `production/client/main.go` | 严格模式客户端（DisallowUnknownFields） |
| `production/run.sh` | 真实启动服务、curl 与客户端对拍、回退演示 |
| `raw/principle.txt`、`raw/production.txt` | 真实输出 |
