// 35.8 故障隔离 的配套演示。四段输出全部用虚拟时钟和固定输入，没有随机数：
//
//	① 线程级：共享 200 线程池 vs 10 个 20 线程池，一个下游 RT 涨到 3s
//	② 进程级：同一进程里一个 goroutine panic vs 10 个独立子进程各自 panic
//	③ 资源级：共享 100 QPS vs 按租户配额 90/10，大户打满时小户还能不能活
//	④ 集群级：单集群 vs 4 个单元，一个单元挂掉的影响面与容量碎片
//
// 跑法：go run . -demo=pool|panic|quota|cells（不带参数默认 pool）
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	demo := flag.String("demo", "pool", "pool | erlang | panic | quota | cells | child-group | child-worker")
	id := flag.Int("id", 0, "child worker id")
	flag.Parse()

	switch *demo {
	case "pool":
		runPool()
	case "erlang":
		runErlang()
	case "panic":
		runPanic()
	case "quota":
		runQuota()
	case "cells":
		runCells()
	case "child-group":
		childGroup()
	case "child-worker":
		childWorker(*id)
	default:
		fmt.Fprintf(os.Stderr, "unknown demo %q\n", *demo)
		os.Exit(2)
	}
}
