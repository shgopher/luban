# 38.3 授权：可复跑示例

对应节：[38.3 授权：RBAC、ABAC、ReBAC、权限模型](../../../v2/L3-质量属性/38-安全/38.3-授权.md)。

## 环境

- macOS，Apple M1，Go 1.27.1。
- 原理版只用 Go 标准库；生产版钉 `github.com/casbin/casbin/v2 v2.103.0`（`go.mod` / `go.sum` 已入库）。

## 原理版：三种判定各跑一遍

```bash
cd principle
go run .
```

真实回显见 [`raw/principle-raw.txt`](raw/principle-raw.txt)。六行输出依次对应：RBAC 映射表命中、角色数相乘、ABAC 服务端属性放行、自报属性也放行（演示为什么属性必须可信）、ReBAC 两跳可达、删边后不可达。

没有网络或外部组件也能跑；数字由 `dims := []int{10, 5, 3, 3, 4}` 算出来，不随时间漂移。

## 生产版：Casbin 2.103.0 的 ABAC 规则

```bash
cd production
go run .                  # 正常策略 + 两条失败路径
AUTHZ_ABAC=off go run .   # 可退：关掉 ABAC，回退静态 RBAC 角色表
```

真实回显见 [`raw/production-raw.txt`](raw/production-raw.txt)。配置全文在 `production/model.conf` 与 `production/policy.csv`。

必须注意的口径：

1. `policy.csv` 里的规则值包含双引号，CSV 字段要用两层双引号转义；写成裸引号会报 `parse error ... bare " in non-quoted-field`。
2. 策略被清空后，`eval(...)` 会返回 `please make sure rule exists in policy when using eval() in matcher`。`main.go` 里把 `err != nil` 显式改成拒绝；生产代码不能只看返回的 bool。
3. `source=client` 那行故意让策略放行：Casbin 只能按拿到的属性求值，分辨不了属性来自数据库还是请求体。修复办法在正文的「ABAC 的三个前提」一节。
4. `AUTHZ_ABAC=off` 是演示用的降级开关：触发条件是属性同步故障或策略灰度出错；代价是只能按岗位粗粒度放行，退回后要尽快修复属性源。

## 插图

五张 SVG 在 `assets/38.3/`：认证与授权的分工、RBAC 映射、ABAC 属性求值、ReBAC 关系路径、数据权限的行与列。
