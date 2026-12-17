// 模拟一个真实运行的订单服务容器：常驻 48MiB 内存，周期性做一点 CPU 工作。
// 它不是生产业务代码，只是给 docker stats 提供真实可测的资源占用。
package main

import (
	"fmt"
	"time"
)

var held = make([]byte, 48<<20) // 48MiB 常驻，模拟“申请了 512MiB、实际只用了零头”

func main() {
	for i := 0; i < len(held); i += 4096 {
		held[i] = 1 // 触碰每个页，让内存真正计入 RSS
	}
	fmt.Println("order-service started, holding 48MiB")
	for {
		sum := 0
		for i := 0; i < 2_000_000; i++ {
			sum += i
		}
		if sum == 0 && held[0] == 0 {
			fmt.Println("unreachable")
		}
		time.Sleep(150 * time.Millisecond)
	}
}