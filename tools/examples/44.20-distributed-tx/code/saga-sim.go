// 补偿事务的最小现场：没有回滚，只有「反向再做一遍」，且必须幂等。
// go run saga-sim.go 即可运行，不依赖外部组件。
package main

import "fmt"

var done = map[string]bool{} // 幂等表：同一个动作做过就不再做

func once(name string, apply func()) {
	if done[name] {
		fmt.Printf("SKIP %s（已执行过，幂等命中）\n", name)
		return
	}
	apply()
	done[name] = true
}

func main() {
	fmt.Println("正向步骤 1：订单库创建订单")
	once("订单创建", func() { fmt.Println("DO 订单创建") })
	fmt.Println("正向步骤 2：账户库扣 100")
	once("账户扣款", func() { fmt.Println("DO 账户扣款") })

	fmt.Println("正向步骤 3：库存扣减失败")
	fmt.Println("FAIL 库存扣减：库存不足")

	fmt.Println("补偿按相反顺序执行")
	once("账户扣款补偿", func() { fmt.Println("DO 账户退款 100") })
	once("订单创建补偿", func() { fmt.Println("DO 订单取消") })

	fmt.Println("补偿重试：消息重复投递也不能退两次钱")
	once("账户扣款补偿", func() { fmt.Println("DO 账户退款 100") })
}
