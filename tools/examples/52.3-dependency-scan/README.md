# 52.3 依赖与漏洞扫描：许可证门禁示例

对应正文：[52.3 依赖与漏洞扫描](../../../v2/L5-工程效能/52-持续集成/52.3-依赖与漏洞扫描.md) 的「许可证合规」一节。

## 跑法

环境：Go 1.27.1 darwin/arm64。

```bash
cd tools/examples/52.3-dependency-scan/license
go run .
echo "exit=$?"
```

## 真实输出

```console
$ go run .
ALLOW    github.com/gin-gonic/gin                 v1.10.0      MIT
ALLOW    google.golang.org/grpc                   v1.67.1      Apache-2.0
WARN     github.com/hashicorp/go-plugin           v1.6.0       MPL-2.0
DENY     github.com/legacy/gpl-tool               v0.9.1       GPL-3.0-only
ALLOW    github.com/dual/licensed                 v1.2.0       MIT OR GPL-3.0-only
DENY     github.com/mixed/and                     v1.0.0       MIT AND GPL-3.0-only
汇总: ALLOW=3 WARN=1 DENY=2
许可证门禁: FAIL（存在 DENY 依赖，阻断合并）
exit status 1
```

## 说明

- `license/deps.json` 是 6 条依赖的最小清单；`license/main.go` 实现 SPDX `OR` / `AND` 表达式求值与 allow/warn/deny 判定。
- 未验证边界：没有运行 `go-licenses`、ScanCode、FOSSA，也没有采集真实依赖树的许可证元数据；实测的是判定逻辑本身。
