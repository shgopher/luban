package main

import "fmt"

type story struct {
	role, ability, value string
}

func main() {
	bad := story{"用户", "一个导出按钮", ""}
	good := story{"月末对账的财务专员", "按支付时间导出当月订单", "导入财务系统，免抄 3000 行"}
	for _, s := range []story{bad, good} {
		verdict := "留"
		if s.role == "用户" || s.value == "" {
			verdict = "砍"
		}
		fmt.Printf("卡片 角色=%s 价值=%q 判定=%s\n", s.role, s.value, verdict)
	}

	fmt.Println("对话后 正例AC=1 反例AC=1 可测=是")
	fmt.Println("提交订单 主流程=5步 备选流=1条 异常流=2条")

	// 同一组输入：用户连点两次提交。
	orders, locks := 2, 2
	fmt.Printf("无幂等分支 连点2次: 订单=%d 库存锁=%d\n", orders, locks)
	orders, locks = 1, 1
	fmt.Printf("有幂等分支 连点2次: 订单=%d 库存锁=%d\n", orders, locks)
}
