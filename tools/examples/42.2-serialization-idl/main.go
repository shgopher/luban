// 生产版演示：真实 protoc 生成的类型 + proto.Marshal/Unmarshal。
// 四件事：v1/v2 对拍、旧读新、两种编号复用失败、回滚时未知字段是否保真。
package main

import (
	"bytes"
	"encoding/hex"
	"fmt"

	orderbad "idldemo/gen/order/bad"
	orderbadsame "idldemo/gen/order/badsame"
	orderv1 "idldemo/gen/order/v1"
	orderv2 "idldemo/gen/order/v2"

	"google.golang.org/protobuf/proto"
)

func main() {
	v1msg := &orderv1.Order{OrderId: "order-9", AmountCents: 1999, Buyer: "张三"}
	v1b, err := proto.Marshal(v1msg)
	check(err, "marshal v1")

	v2msg := &orderv2.Order{
		OrderId:     "order-9",
		AmountCents: 1999,
		CouponCode:  "SAVE5",
		DeltaCents:  -2,
	}
	v2b, err := proto.Marshal(v2msg)
	check(err, "marshal v2")

	fmt.Println("=== 对拍 1：同一条订单，v1 / v2 的字节 ===")
	fmt.Printf("v1 %2d B: %s\n", len(v1b), hex.EncodeToString(v1b))
	fmt.Printf("v2 %2d B: %s\n", len(v2b), hex.EncodeToString(v2b))
	common := 0
	for common < len(v1b) && common < len(v2b) && v1b[common] == v2b[common] {
		common++
	}
	fmt.Printf("公共前缀 %d 字节；从第一个新字段开始分叉\n", common)

	fmt.Println("\n=== 对拍 2：旧代码读新消息 ===")
	old := &orderv1.Order{}
	err = proto.Unmarshal(v2b, old)
	check(err, "v1 unmarshal v2 bytes")
	fmt.Printf("order_id=%q amount_cents=%d buyer=%q\n", old.GetOrderId(), old.GetAmountCents(), old.GetBuyer())
	unknown := old.ProtoReflect().GetUnknown()
	fmt.Printf("v1 不认识的原始字节（字段 4、5）= %s\n", hex.EncodeToString(unknown))
	again, err := proto.Marshal(old)
	check(err, "re-marshal v1")
	fmt.Printf("v1 再序列化 = %s\n", hex.EncodeToString(again))
	fmt.Printf("与 v2 原始字节逐字节相同 = %v（回滚不会丢新字段）\n", bytes.Equal(again, v2b))

	fmt.Println("\n=== 失败路径 1：编号 3 从 string 换成 uint64（线格式不同）===")
	bad := &orderbad.Order{}
	err = proto.Unmarshal(v1b, bad)
	fmt.Printf("unmarshal 返回：%v（不报错）\n", err)
	fmt.Printf("前半段仍可读：order_id=%q amount_cents=%d；item_count=%d（丢了）\n",
		bad.GetOrderId(), bad.GetAmountCents(), bad.GetItemCount())
	fmt.Printf("那 8 字节被塞进未知字段：%s\n", hex.EncodeToString(bad.ProtoReflect().GetUnknown()))

	fmt.Println("\n=== 失败路径 2：编号 3 从 buyer 换成 sku（线格式相同）===")
	badsame := &orderbadsame.Order{}
	err = proto.Unmarshal(v1b, badsame)
	fmt.Printf("unmarshal 返回：%v（不报错）\n", err)
	fmt.Printf("sku=%q —— v1 发来的其实是 buyer，值被静默安到新字段上\n", badsame.GetSku())

	fmt.Println("\n=== 失败路径 3：截断了消息，才会真的报错 ===")
	truncated := v1b[:len(v1b)-2]
	err = proto.Unmarshal(truncated, &orderv1.Order{})
	fmt.Printf("unmarshal 返回：%v\n", err)
}

func check(err error, what string) {
	if err != nil {
		panic(fmt.Sprintf("%s: %v", what, err))
	}
}
