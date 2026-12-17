# 40.8 可复用性、技术债与可分析性：演示包

对应正文：[40.8 可复用性、技术债与可分析性](../../../v2/L3-质量属性/40-可维护性/40.8-可复用性、技术债与可分析性.md)

## 复跑

```bash
cd principle && go run .     # Go 1.24+，无第三方依赖
cd production && ./run.sh    # Go 1.27.1 + git；临时仓库在 /tmp
```

`raw/principle.txt` 与 `raw/production.txt` 是正文引用的真实回显。

## 目录

| 路径 | 是什么 |
|---|---|
| `principle/main.go` | 复用重试函数、技术债账本、结构化日志 |
| `production/main.go` | 用真实 `git log --numstat` 算作者分布、bus factor 与热点文件 |
| `production/run.sh` | 造 6 次提交的临时仓库并演示失败路径/浅克隆告警 |
| `raw/principle.txt`、`raw/production.txt` | 真实输出 |
