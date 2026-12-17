# 58.9-legacy-modernization：遗留系统现代化（先织网，再动刀）

对应节：[58.9 遗留系统现代化](../../../v2/L5-工程效能/58-架构治理/58.9-遗留系统现代化.md)。

两件交付物都在：原理版回答「特征测试怎么冻住旧行为、长芽为什么敢不改旧函数」，生产版回答「真实 nginx 门面怎么做绞杀者灰度、快照怎么抓住边界 bug、棘轮怎么拦住删测试、出错怎么退」。

## 跑法

环境：按「优先远程 Docker」先确认了远程 Ubuntu 24.04.1 LTS（内核 6.8.0-48-generic）/ Docker 29.10.2 可用，但当时机器并发负载 16–20、镜像构建 8 分钟未完成，回退本机 Docker（macOS 15.6 arm64，Docker Desktop 29.9.2，镜像 `golang:1.27.1-bookworm`、`nginx:1.27-alpine` 本地已有）实跑，全部回显见 `raw/`。

```bash
# 原理版：40 行 Go，只用标准库，不需要 go mod
docker run --rm -v "$PWD/principle":/work -w /work golang:1.27.1-bookworm \
  sh -c 'gofmt -l .; GO111MODULE=off go run main.go'

# 生产版：旧/新计费服务（scratch 空镜像）+ nginx 1.27 绞杀者门面 + 12 条黄金快照
cd production
bash run.sh          # 织网录快照 → 100% legacy → 50% 灰度 → 100% modern → 棘轮门禁
bash failures.sh     # 两条失败路径：边界 bug 漂移 + 删测试被棘轮拦住
bash rollback.sh     # 可退：门面切回 100% legacy
bash cleanup.sh      # 清理本轮容器 / 网络 / 镜像
```

## 真实输出

完整回显见 `raw/principle.txt`、`raw/production-run.txt`、`raw/production-failures.txt`、`raw/production-rollback.txt`、`raw/production-env.txt`、`raw/cleanup.txt`。关键几行：

```
# 原理版 principle/main.go
织网：冻结旧行为: 6/6 一致
长芽（coupon=0）: 6/6 一致
新芽新行为: 12000,true,1000 -> 8100
  漂移: 10000,vip=0 快照=8000 现在=10000
  漂移: 10000,vip=1 快照=7200 现在=9000
动刀（>= 改成 >）: 4/6 一致
棘轮门禁: 快照不过，拒绝合入

# 生产版 run.sh
快照核对: 12/12 一致 (legacy=12 modern=0)
快照核对: 12/12 一致 (legacy=5 modern=7)
快照核对: 12/12 一致 (legacy=0 modern=12)
覆盖率基线 43.5% / 当前 43.5%
棘轮通过：覆盖率没有下降
```

## 失败路径

```
# 失败路径一：新服务把 >= 写成 >（BUGGY=1），50% 灰度期间快照对拍
  漂移 r02: 快照=8000 现在=10000 (source=modern)
  漂移 r03: 快照=7200 现在=9000 (source=modern)
快照核对: 10/12 一致 (legacy=5 modern=7)
回放退出码: 1
--> 止血：门面切回 100% 旧系统
快照核对: 12/12 一致 (legacy=12 modern=0)

# 失败路径二：删掉边界测试 buggy_test.go，覆盖率棘轮拦住
覆盖率基线 43.5% / 当前 21.7%
棘轮拒绝：覆盖率下降，禁止合入
棘轮退出码: 1
```

## 可退

```
# 门面切回 v1-100-legacy.conf 并 reload（不重建容器，不改旧系统）
快照核对: 12/12 一致 (legacy=12 modern=0)
```

## 清理

```bash
bash cleanup.sh   # 输出两行 0：残留容器 0、残留镜像 0（另已确认网络 0）
```