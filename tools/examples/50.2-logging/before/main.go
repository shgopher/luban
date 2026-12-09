// before：三个服务、一次下单，日志只有时间戳和自由文本。
// 跑起来看两件事：① 同一次请求在三个服务里各写一条，但没有任何字段能把它们串起来；
// ② 两条失败请求和两条成功请求混在同一屏，只能靠时间戳猜。
package main

import (
	"fmt"
	"time"
)

type req struct {
	id      int
	orderID string
	fail    bool
}

func main() {
	reqs := []req{
		{1, "o_8812", true},
		{2, "o_8813", false},
		{3, "o_8814", true},
		{4, "o_8815", false},
	}

	for _, r := range reqs {
		// 三个服务只是同一进程里的三个函数，方便复现；
		// 线上它们是三个进程，日志落进同一个采集端。
		gateway(r)
		order(r)
		stock(r)
	}
}

func gateway(r req) {
	now := time.Now().Format("2006-01-02 15:04:05.000")
	fmt.Printf("%s request /api/orders/%s start\n", now, r.orderID)
}

func order(r req) {
	now := time.Now().Format("2006-01-02 15:04:05.000")
	if r.fail {
		// 变量直接拼进文案：每条 msg 都不一样，既不能聚合也不能按订单号检索
		fmt.Printf("%s create order %s failed: context deadline exceeded\n", now, r.orderID)
		return
	}
	fmt.Printf("%s create order %s ok\n", now, r.orderID)
}

func stock(r req) {
	now := time.Now().Format("2006-01-02 15:04:05.000")
	if r.fail {
		fmt.Printf("%s stock check timeout for sku 6601\n", now)
		return
	}
	fmt.Printf("%s stock check ok for sku 6601\n", now)
}
