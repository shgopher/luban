// 原理版：把「一次业务动作」的往返次数与契约版本检查算清楚。
// 它不发包；真实 HTTP 进程在 production/ 里。
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

func main() {
	hops := flag.Int("hops", 7, "细粒度调用次数")
	rtt := flag.Int("rtt-ms", 30, "一次往返的毫秒数")
	service := flag.String("service", "v1", "服务端提供的契约版本，逗号分隔")
	client := flag.String("client", "v1", "客户端声明的契约版本")
	flag.Parse()

	steps := make([]string, 0, *hops)
	budget := 0
	for i := 1; i <= *hops; i++ {
		budget += *rtt
		steps = append(steps, fmt.Sprintf("%d", budget))
	}
	fmt.Printf("输入：%d 次细粒度调用，每次 1 RTT=%dms\n", *hops, *rtt)
	fmt.Printf("逐次累计（ms）：%s\n", strings.Join(steps, " "))
	fmt.Printf("细粒度：%d×%dms=%dms；粗粒度：1×%dms=%dms；省 %dms\n",
		*hops, *rtt, budget, *rtt, *rtt, budget-*rtt)

	for _, v := range strings.Split(*service, ",") {
		if strings.TrimSpace(v) == *client {
			fmt.Printf("契约：client=%s 在 service=%s 内 → 通过\n", *client, *service)
			return
		}
	}
	fmt.Printf("拒绝：client=%s 不在 service=%s 内 → 先升级契约再调用\n", *client, *service)
	os.Exit(1)
}
