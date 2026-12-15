// 10.9 原理版：同样 100TB 数据，块 / 文件 / 对象 / 库 / 对象+生命周期的月成本与 3 年 TCO。
// 全部用整数「毫元」（1 毫元 = 0.001 元）计算，避免浮点漂移；单价是公开量级假设，不是报价。
package main

import "fmt"

const gbPerTB = 1024
const months = 12

// 单价，单位：毫元。块 1.0 元/GB·月，文件 0.4，对象 0.12，库 1.5。
const (
	pBlock, pFile, pObj, pDB = 1000, 400, 120, 1500
	pReq                     = 10   // 每万次请求 0.01 元
	pEgress                  = 500  // 公网出口 0.5 元/GB
	pNodeHour                = 5000 // 5 元/节点·小时
	pRetrieval               = 60   // 归档取回 0.06 元/GB
	dbTBPerNode              = 25
	hoursPerMonth            = 730
)

var caps = [3]int{100, 150, 225}       // 容量每年 ×1.5
var reqs = [3]int{20000, 30000, 45000} // 请求每年 ×1.5，单位万次

func egressGB(gb int) int { return gb * 30 / 100 * 30 / 100 } // 读30% × 公网30%

func monthly(capTB, reqWan int, kind string) int64 {
	gb := int64(capTB) * gbPerTB
	egress := int64(egressGB(capTB*gbPerTB)) * pEgress
	switch kind {
	case "块":
		return gb * pBlock
	case "文件":
		return gb * pFile
	case "对象":
		return gb*pObj + int64(reqWan)*pReq + egress
	case "对象+生命周期":
		storage := gb*10/100*pObj + gb*60/100*80 + gb*30/100*33
		retrieval := gb * 30 / 100 * pRetrieval / 100
		return storage + int64(reqWan)*pReq + egress + retrieval
	case "库":
		nodes := (capTB + dbTBPerNode - 1) / dbTBPerNode
		return gb*pDB + int64(nodes)*pNodeHour*hoursPerMonth
	}
	return 0
}

func yuan(milli int64) string { return fmt.Sprintf("%d.%03d", milli/1000, milli%1000) }

func main() {
	kinds := []string{"块", "文件", "对象", "库", "对象+生命周期"}
	fmt.Println("同样 100TB，月成本与 3 年 TCO（毫元整数算，单位：元）")
	for _, k := range kinds {
		var tco int64
		for i := range caps {
			tco += monthly(caps[i], reqs[i], k) * months
		}
		fmt.Printf("%-8s 月成本=%10s  3年TCO=%12s\n", k, yuan(monthly(100, 20000, k)), yuan(tco))
	}
	fees := int64(20000)*pReq + int64(egressGB(100*gbPerTB))*pEgress
	fmt.Printf("对象账单拆解：请求+出口=%s，占对象月成本 %d%%\n",
		yuan(fees), fees*100/monthly(100, 20000, "对象"))
}
