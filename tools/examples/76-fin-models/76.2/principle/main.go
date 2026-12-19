package main

import "fmt"

type txn struct {
	payer, payee string
	amt          int64 // 分
}

// fee 按万六（6/10000）四舍五入到分，由付款方承担。
func fee(amt int64) int64 { return (amt*6 + 5000) / 10000 }

func main() {
	ts := []txn{{"A", "B", 12345}, {"B", "C", 80000}, {"C", "A", 250000},
		{"D", "A", 66666}, {"A", "D", 999}, {"B", "A", 1500000},
		{"C", "D", 43210}, {"D", "B", 70000}, {"A", "C", 550000}, {"B", "D", 100}}
	net := map[string]int64{"A": 0, "B": 0, "C": 0, "D": 0, "CC": 0}
	for _, t := range ts {
		f := fee(t.amt)
		net[t.payer] -= t.amt + f // 付款方付出本金与手续费
		net[t.payee] += t.amt     // 收款方只收本金
		net["CC"] += f            // 清算机构单独作为成员收手续费
	}
	pos := map[string]int64{"A": 800000, "B": 300000, "C": 2000000, "D": 100000}
	var sum int64
	for _, m := range []string{"A", "B", "C", "D", "CC"} {
		sum += net[m]
		fmt.Printf("%s 净额 %10.2f 元\n", m, float64(net[m])/100)
	}
	for _, m := range []string{"A", "B", "C", "D"} {
		if need := -net[m]; need > 0 {
			state := "足额"
			if pos[m] < need {
				state = "头寸不足，排队"
			}
			fmt.Printf("%s 需付 %.2f 头寸 %.2f %s\n", m, float64(need)/100, float64(pos[m])/100, state)
		}
	}
	fmt.Printf("Σ净额 = %.2f 元\n", float64(sum)/100)
}