// 35.9 自动切换与故障恢复 的配套演示。四段输出全部用固定输入与虚拟时钟，没有随机数：
//
//	① 状态机：租约 + fencing 下，换主期间的双写窗口与新主可写延迟
//	② 重连风暴：10 万客户端同时重连，加 jitter 前后 SYN 队列的差异
//	③ 自动重启：单点、连续 3 点、5 取 3 三种防抖规则的判定差异
//
// 跑法：go run . -demo=detect|lease|storm|restart（不带参数默认 lease）
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	demo := flag.String("demo", "lease", "detect | lease | storm | restart")
	flag.Parse()

	switch *demo {
	case "detect":
		runDetect()
	case "lease":
		runLease()
	case "storm":
		runStorm()
	case "restart":
		runRestart()
	default:
		fmt.Fprintf(os.Stderr, "unknown demo %q\n", *demo)
		os.Exit(2)
	}
}
