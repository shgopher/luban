package main

import (
	"fmt"
	"strconv"
	"strings"
)

// envelope 是外部系统送来的一条消息：type 决定交给谁，body 是待转换的字段。
// 真实 ESB 里它来自 HTTP 请求或消息队列；这里用结构体直接给，好把注意力放在总线上。
type envelope struct{ typ, body string }

type order struct {
	id          int64
	amountCents int64
}

// mapOrder 把外部字段 order_id=1001;amt=1299 转成内部结构（金额统一到分）。
// 这就是 ESB 里的「数据映射」：只改格式，不改业务含义。
func mapOrder(body string) (order, error) {
	var o order
	for _, kv := range strings.Split(body, ";") {
		p := strings.SplitN(kv, "=", 2)
		if len(p) != 2 {
			return o, fmt.Errorf("字段没有等号: %q", kv)
		}
		switch p[0] {
		case "order_id":
			n, err := strconv.ParseInt(p[1], 10, 64)
			if err != nil {
				return o, fmt.Errorf("order_id 不是整数: %q", p[1])
			}
			o.id = n
		case "amt":
			f, err := strconv.ParseFloat(p[1], 64)
			if err != nil {
				return o, fmt.Errorf("amt 不是数字: %q", p[1])
			}
			o.amountCents = int64(f * 100)
		}
	}
	return o, nil
}

func main() {
	inbox := []envelope{
		{"ORDER_CREATE", "order_id=1001;amt=1299"},
		{"REFUND", "order_id=1002;amt=499"},
		{"UNKNOWN", "order_id=1003;amt=1"},
		{"ORDER_CREATE", "order_id=1004;amt=abc"},
	}
	routed, dead := 0, 0
	for _, m := range inbox {
		o, err := mapOrder(m.body)
		if err != nil {
			dead++
			fmt.Printf("DLQ  type=%-12s reason=%s\n", m.typ, err)
			continue
		}
		if m.typ != "ORDER_CREATE" && m.typ != "REFUND" {
			dead++
			fmt.Printf("DLQ  type=%-12s reason=未知类型\n", m.typ)
			continue
		}
		handler := "create"
		if m.typ == "REFUND" {
			handler = "refund"
		}
		routed++
		fmt.Printf("ROUTE type=%-12s handler=%-6s id=%d amount_cents=%d\n", m.typ, handler, o.id, o.amountCents)
	}
	fmt.Printf("结算：路由 %d 条，死信 %d 条\n", routed, dead)
}
