package main

import (
	"bytes"
	"encoding/json"
	"fmt"
)

type OrderPlaced struct {
	OrderID string `json:"order_id"`
	Status  string `json:"status"`
}

func main() {
	// 一条旧事件：带着新代码不认识的字段，以及一个已被删除的枚举值。
	raw := []byte(`{"order_id":"o-1","status":"partial_refund","coupon":"x"}`)

	var e OrderPlaced
	if err := json.Unmarshal(raw, &e); err != nil {
		panic(err)
	}
	switch e.Status {
	case "paid":
		fmt.Println("处理：已支付")
	case "refund":
		fmt.Println("处理：已退款")
	default:
		fmt.Printf("降级：未知状态 %q，记录告警并跳过\n", e.Status)
	}
	fmt.Printf("未知字段 coupon 被忽略，order_id=%s\n", e.OrderID)

	var strict OrderPlaced
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	err := dec.Decode(&strict)
	fmt.Printf("严格解析错误：%v\n", err)
}
