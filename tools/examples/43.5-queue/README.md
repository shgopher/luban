# 43.5-queue：channel 会合 → list 缓冲（vendored）

[43.5 积压与背压](../../../v2/L4-组件与技术/43-消息队列/43.5-积压与背压.md) 与 [84.9](../../v2/附录/84-典型案例/84.9-onex生态九仓的可抄零件.md) 引用的 `go-sample-queue`：93 行实现 + 328 行测试，把 channel 的“会合”变成 list 的“缓冲”。

```bash
cd tools/examples/43.5-queue
go test ./...        # 上游自带测试，全绿
go run ./measure     # 正文引用的两个数字，都从这里来
```

这是**第三方仓库**（onexstack/go-sample-queue，MIT，见 `LICENSE.txt`），`queue/` 原样 vendored；`measure/` 是本仓库补的实测程序（不改上游代码），跑出正文引用的两个数：

```text
# 速率解耦：生产 200ms/条、消费 400ms/条，共 5 条
无缓冲 channel：最后一条发出于 1606ms，全部处理完于 2007ms
加一层队列  ：最后一条发出于 803ms，全部处理完于 2006ms

# 无界内存：塞 100 万条、不消费
堆：0.2MB → 84.1MB，涨 83.9MB，约 88 B/条
```

原始输出在 `raw-measure.txt`。

> 会漂的数：三个时刻（1606 / 803 / 2007 / 2006 毫秒）在三次复跑里跳动 ±3 毫秒；堆的绝对值取决于当时 GC 进度，量级（84MB、88 B/条）稳定。
