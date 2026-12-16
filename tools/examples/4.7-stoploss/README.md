# 4.7 技术风险与止损：可运行示例

对应节：[4.7 技术风险与止损](../../v2/需求/4-技术决策与ROI/4.7-技术风险与止损.md)

## 原理版

```bash
cd tools/examples/4.7-stoploss
GO111MODULE=off go vet main.go
GO111MODULE=off go run main.go
```

`main.go` 把两条判定压成确定性输出：四条风险按 `EL = P × L` 排序并给处置；一组 10 天 P99 观测分别按「任何一天超 500ms」和「连续 3 天超阈」判定首次触发日。数字为演示构造值，不是任何真实项目的统计。

三端逐字一致（sha1 `bb23f7edb5679bddbe6be4b52901c80ebe457013`）：

| 环境 | 回显 |
|---|---|
| 本机 Go 1.27.1 / darwin | `raw/local-go1.27.txt` |
| 远程 Ubuntu 24.04.1 / Go 1.24.5 原生 | `raw/remote-go1.24-native.txt` |
| 远程 Docker 29.10.2 / alpine:3.20 跑静态二进制 | `raw/remote-docker-go1.24.txt` |

## 生产版：Prometheus 告警规则

环境：远程 Ubuntu 24.04.1 / Docker 29.10.2 / `prom/prometheus:v2.54.1`（promtool 2.54.1，revision e6cfa720fbe6280153fab13090a483dbd40bece3）。

```bash
cd tools/examples/4.7-stoploss/production
# 规则语法校验
docker run --rm --entrypoint promtool -v "$PWD":/cfg:ro -w /cfg prom/prometheus:v2.54.1 check rules stoploss.rules.yml
# 单元测试：严格止损线
docker run --rm --entrypoint promtool -v "$PWD":/cfg:ro -w /cfg prom/prometheus:v2.54.1 test rules test-ok.yml
# 两条反例（预期 FAILED）
docker run --rm --entrypoint promtool -v /root/luban47-20261216:/cfg:ro -w /cfg prom/prometheus:v2.54.1 test rules test-noise.yml
docker run --rm --entrypoint promtool -v /root/luban47-20261216:/cfg:ro -w /cfg prom/prometheus:v2.54.1 test rules test-silent.yml
```

四条真实回显见 `production/raw/promtool-all.txt`：

- `check-ok`：`SUCCESS: 1 rules found`，EXIT=0。
- `test-ok`：连续 3 分钟超阈，`t=5m` 才 firing，EXIT=0；`t=3m`/`t=4m` 期望不告，也通过。
- `test-noise`（无 `for`）：期望 t=3m 不告，`got` 里出现告警，`EXIT=1` —— 没有时间窗，单次噪声也会叫。
- `test-silent`（序列名 `_sec` vs 规则查 `_ms`）：期望触发，`got:[]`，`EXIT=1` —— 指标没接监控，规则静默。

坑：告警会继承序列上的 `job="order"` 标签，`exp_labels` 漏写会 `FAILED`（第一次真实回显就踩到，已写入正文）。

## 可退

远程只建 `/root/luban47-20261216/`，全部容器用 `--rm`，没有常驻服务、没有改系统配置；要回退只需删这个自建目录，不动任何既有内容。镜像 `prom/prometheus:v2.54.1`、`alpine:3.20` 是本节拉取的公共镜像，未删远程任何既有内容。

## 未验证

真实生产告警的路由（Alertmanager 接收人、值班表、电话升级链路）与真实线上 P99 序列未验证——缺 Prometheus 实例与告警通道接入；这里只验证「规则能被机器校验 + 时间窗与指标名决定行为」这一层。
