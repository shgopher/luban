// 交易流程三件套：单据驱动状态机，状态机写流水，流水回放校验单据。
package main

import "fmt"

type doc struct {
	id, state string
	amount    int // 单位：分
}

type flow struct {
	seq           int
	docID         string
	from, to, why string
}

var allowed = map[string][]string{
	"INIT":      {"PAYING", "CLOSED"},
	"PAYING":    {"PAID", "PAY_FAILED"},
	"PAID":      {"REFUNDING", "SETTLED"},
	"REFUNDING": {"REFUNDED", "REFUND_FAILED"},
}

func can(from, to string) bool {
	for _, t := range allowed[from] {
		if t == to {
			return true
		}
	}
	return false
}

type txn struct {
	docs  map[string]*doc
	flows []flow
}

func (x *txn) move(id, to, reason string) bool {
	d := x.docs[id]
	if !can(d.state, to) {
		fmt.Printf("✗ 拒绝 %s: %s -> %s（%s）\n", id, d.state, to, reason)
		return false
	}
	x.flows = append(x.flows, flow{len(x.flows) + 1, id, d.state, to, reason})
	fmt.Printf("✓ %s: %s -> %s（%s）\n", id, d.state, to, reason)
	d.state = to
	return true
}

func (x *txn) replay(id string) string {
	state := "INIT"
	for _, f := range x.flows {
		if f.docID == id {
			state = f.to
		}
	}
	return state
}

func main() {
	x := &txn{docs: map[string]*doc{
		"P1": {id: "P1", state: "INIT", amount: 10000},
		"P2": {id: "P2", state: "INIT", amount: 8800},
	}}
	fmt.Println("初始化：P1=10000分/INIT，P2=8800分/INIT，流水=0")
	x.move("P1", "PAYING", "发起支付")
	x.move("P1", "PAID", "渠道回调成功")
	x.move("P1", "PAYING", "乱序回调")
	x.move("P1", "REFUNDING", "用户申请退款")
	x.move("P1", "REFUNDED", "退款回调成功")
	x.move("P1", "PAID", "已退款又支付")
	x.move("P2", "CLOSED", "超时关单")
	x.move("P2", "PAID", "已关单又支付")
	for _, id := range []string{"P1", "P2"} {
		fmt.Printf("对账 %s：单据=%s 流水回放=%s 一致=%v\n",
			id, x.docs[id].state, x.replay(id), x.docs[id].state == x.replay(id))
	}
	fmt.Printf("流水总条数=%d（只增不改）\n", len(x.flows))
}
