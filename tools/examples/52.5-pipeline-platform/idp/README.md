# 52.5 内部开发者平台示例：服务目录与 Golden Path 评分

对应正文：[52.5 流水线平台十大特征](../../../../v2/L5-工程效能/52-持续集成/52.5-流水线平台十大特征.md) 的「从流水线平台到内部开发者平台」一节。

## 跑法

环境：Go 1.27.1 darwin/arm64，在 `tools/examples/52.5-pipeline-platform` 目录执行。

```bash
go run ./idp
```

## 真实输出

```console
$ go run ./idp
order-service  PASS 100%  owner=team-order tier=core
report-service FAIL  80%  缺: oncall
search-service FAIL  83%  缺: runbook
Golden Path 符合率: 1/3 (33%)
```

## 说明

- `services/<name>/catalog-info.yaml` 是 3 个服务的最小目录文件；`main.go` 按 Golden Path 清单（core 加 `slo`）逐项打分。
- 未验证边界：没有安装 Backstage，也没有在真实门户导入 YAML；实测的是目录文件 + 打分逻辑。
