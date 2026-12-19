// 原理版：入口幂等键（idem map）先挡重复，状态机（status 检查）再挡换键重放。
// 不依赖任何数据库，go run 即可；顺序调用是为了输出可复现，并发下的原子性由生产版的数据库行锁保证。
package main

import "fmt"

type order struct{ id, status string }
type record struct{ msg string }

func main() {
	orders := map[string]*order{"order-1001": {id: "order-1001", status: "PAYING"}}
	idem := map[string]record{} // 入口：同一个幂等键只留一条首次结果
	debit := 0                  // 资金流水条数：只应该加一次

	pay := func(key, orderID string) string {
		if r, ok := idem[key]; ok {
			return "重复请求，返回首次结果：" + r.msg
		}
		o := orders[orderID]
		if o.status != "PAYING" { // 状态机：把状态判断和修改放在一起，等价于 WHERE status = 'PAYING'
			return "状态不是 PAYING，拒绝扣款（当前 " + o.status + "）"
		}
		o.status = "PAID"
		debit++
		r := record{msg: "扣款成功，流水号 T20261031001"}
		idem[key] = r
		return r.msg
	}

	fmt.Println("第 1 次(键 PAY:order-1001):", pay("PAY:order-1001", "order-1001"))
	fmt.Println("第 2 次(键 PAY:order-1001):", pay("PAY:order-1001", "order-1001"))
	fmt.Println("第 3 次(换键 PAY:order-1001-retry):", pay("PAY:order-1001-retry", "order-1001"))
	fmt.Println("第 4 次(键 PAY:order-1001):", pay("PAY:order-1001", "order-1001"))
	fmt.Printf("实际扣款次数=%d，订单状态=%s\n", debit, orders["order-1001"].status)
}