# 38.8 零信任示例区

对应正文：[38.8 零信任：身份、设备、策略判定](../../v2/L3-质量属性/38-安全/38.8-零信任.md)。

两层演示：

- `principle/`：Go 标准库，34 行，把「用户 + 网络 + 设备健康 + 令牌年龄」写成一次布尔求值；不依赖 OPA。
- `production/`：OPA 1.4.2（Rego v1）当 PDP，Go `net/http` 客户端当 PEP，策略文件全文可抄；`run.sh` 一键起停本地容器（容器 `--rm`，脚本不改动任何远程对象）。

## 跑法

```bash
cd tools/examples/38.8-zero-trust/principle && go run .
cd ../production && sh run.sh
```

前置：Go 1.27+、Docker。拉取镜像用 `docker.m.daocloud.io` 前缀只是本机网络兜底，容器内是官方 `openpolicyagent/opa` 1.4.2；`docker run --rm image version` 回显 `Version: 1.4.2 / Rego Version: v1`。

## 真实回显

- `raw/principle-raw.txt`：四条判定 + 暴露窗口模型。
- `raw/production-raw.txt`：OPA 在线时五条判定与本机耗时。
- `raw/production-fail-closed-raw.txt`：PDP 不可达、`ZT_FAIL_MODE=closed` 全拒。
- `raw/production-fail-open-raw.txt`：PDP 不可达、`ZT_FAIL_MODE=open` 仅公开文档放行，工资单仍拒绝。

## 数字边界

- 判定结果是真实回显；`cost=` 是本机一次 HTTP 往返耗时，受容器冷启动影响（第一次 203.983ms，后续 3–17ms），不是生产基准。
- `1000 × TTL` 的暴露窗口是**明示假设的模型**，不是企业实测；正文已写明。
- 示例没有接真实 SSO、设备证书、mTLS 与审计日志；真实上线时这四样缺一不可，主场分别在 38.2、49.6、38.4 和 38.11。
