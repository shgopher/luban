# 2.2-bpmn-path：把 BPMN 图变成可校验、可计算的模型

配套节：[2.2 业务流程建模：可解析模型、关键路径、生产校验](../../../v2/需求/2-业务与领域建模/2.2-业务流程建模.md)。

两层演示都在本目录：

- `principle/main.go`：原理版，纯标准库，固定输入把「串行相加、并行取最大、按概率加权」算成 55/97/65/63.56。
- `production/main.go`：生产版，读真实 BPMN 2.0 XML 文件与时长账本，查孤儿节点 / 悬空连线 / 网关类型，默认只读，`-apply` 才写报告。

## 跑法

```bash
cd tools/examples/2.2-bpmn-path
GO111MODULE=off go vet ./principle ./production
GO111MODULE=off go run principle/main.go
GO111MODULE=off go build -o /tmp/luban22-gate production/main.go
/tmp/luban22-gate -bpmn fixtures/fixed.bpmn -durations fixtures/durations.csv
/tmp/luban22-gate -bpmn fixtures/review.bpmn -durations fixtures/durations.csv            # 期望退出码 3
/tmp/luban22-gate -bpmn fixtures/bad-dangling.bpmn -durations fixtures/durations.csv     # 期望退出码 4
/tmp/luban22-gate -bpmn fixtures/bad-xml.bpmn -durations fixtures/durations.csv          # 期望退出码 2
```

远程 Ubuntu（需已配置公钥登录，脚本只向自建目录 `/root/luban22-20261216/` 写文件）：

```bash
bash run-remote.sh
```

`run-remote.sh` 先把源码传上远程，再在远程 Docker 的 `golang:1.24-alpine` 容器里编译并跑完全部夹具，最后在远程原生 Go 上做 `git commit → 门禁失败 → git revert → 门禁通过` 的可退实验，回显拉回 `raw/`。

## 真实回显

- `raw/local-principle-go127.txt`：本机 Go 1.27.1 / macOS 输出。
- `raw/remote-docker-principle.txt`：远程 Ubuntu 24.04.1 / Docker 29.10.2 / `golang:1.24-alpine`（go1.24.13）容器输出；与本机输出逐字一致，sha256 `584492b6d9a85b655b3de78133238760a2a84d52f7646729b64914866b1ea9a1`。
- `raw/remote-docker-run.log`：远程 Docker 里四个夹具的回显与真实退出码：`fixed` 0、`review` 3、`bad-dangling` 4、`bad-xml` 2。
- `raw/local-gate-fixed.txt`：本机 Go 1.27.1 编译二进制跑固定夹具，与远程 Docker 结论一致。
- `raw/remote-git-rollback.txt`：三次门禁 `0 → 3 → 0`，三次提交 `cb3614f → c954529 → 633b6d1`；每次重跑提交号会变，其余结论不变。
- `raw/remote-docker-apply.txt`、`raw/report.json`：默认 dry-run 不落盘；`-apply` 才写报告，内容 sha256 `aa33a7a7…`。

关键数字：三条路径 55 / 97 / 65 分钟；`E[T] = 0.72×55 + 0.18×97 + 0.10×65 = 63.56` 分钟；压缩财务复核省 9.00 分钟、压缩法务会签只省 1.00 分钟；驳回率 18%→8% 省 4.20 分钟。

## 边界与未验证项

- 0.72 / 0.18 / 0.10 是**算例假设**，不是线上统计；换成自己系统的单据分布，公式与代码结构不变。
- 本门禁只查结构（责任泳道、连线端点、网关类型）与固定三条路径的账，不替代完整 BPMN 2.0 语义验证器（条件表达式合法性、补偿边界事件、子流程等未实现）。
- 真实的 Camunda / Flowable 引擎未部署；没有编造引擎输出。需要引擎级校验时，另配相应运行时。
- 容器内 `go run` 会把子程序非零退出码包成 1，所以失败路径一律先 `go build` 成二进制再执行，以拿到真实退出码。
