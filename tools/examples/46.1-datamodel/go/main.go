package main

import (
	"fmt"
	"sort"
)

type dimRow struct {
	key                int    // 代理键：事实表只引用它
	productID          string // 业务键：ERP 商品编码
	category           string
	validFrom, validTo string
}

// 一个业务键可以有多行：同一个商品的不同版本。
var dimProduct = []dimRow{
	{1, "P-100", "手机", "2023-01-01", "2024-05-31"},
	{2, "P-100", "智能设备", "2024-06-01", "9999-12-31"},
	{3, "P-200", "配件", "2023-01-01", "2024-03-31"},
	{4, "P-200", "智能配件", "2024-04-01", "9999-12-31"},
	{5, "P-300", "影音", "2023-01-01", "2024-09-30"},
	{6, "P-300", "智能影音", "2024-10-01", "9999-12-31"},
}

// 事实只存代理键；这里 amount 单位是万元。
type sale struct {
	productKey int
	amount     float64
}

var sales = []sale{
	{1, 100}, {3, 50}, // 2024-03-15
	{4, 30},          // 2024-05-20（迟到变更已回溯）
	{2, 80}, {4, 40}, // 2024-08-20
	{6, 70}, // 2024-11-05
}

func categoryOf(key int) string {
	for _, d := range dimProduct {
		if d.key == key {
			return d.category
		}
	}
	return "?"
}

func productIDOf(key int) string {
	for _, d := range dimProduct {
		if d.key == key {
			return d.productID
		}
	}
	return ""
}

// 回溯当前版本：is_current 在这里就是 validTo == "9999-12-31"。
func currentCategory(productID string) string {
	for _, d := range dimProduct {
		if d.productID == productID && d.validTo == "9999-12-31" {
			return d.category
		}
	}
	return "?"
}

// Go 的 map 遍历顺序随机；不排序，同一份数据每次输出的行序都不同。
func sumByCategory(rows map[string]float64) {
	keys := make([]string, 0, len(rows))
	for k := range rows {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %-8s %.0f\n", k, rows[k])
	}
}

func main() {
	fmt.Println("=== A. 按“当时”：事实表代理键 join 维度表 ===")
	byHistorical := map[string]float64{}
	for _, s := range sales {
		byHistorical[categoryOf(s.productKey)] += s.amount
	}
	sumByCategory(byHistorical)

	fmt.Println("\n=== B. 按“当前”：用业务键回溯最新版本 ===")
	byCurrent := map[string]float64{}
	for _, s := range sales {
		byCurrent[currentCategory(productIDOf(s.productKey))] += s.amount
	}
	sumByCategory(byCurrent)

	fmt.Println("\n=== C. 反例：事实表只存业务键 ===")
	byBusinessKey := map[string]float64{}
	for _, s := range sales {
		byBusinessKey[currentCategory(productIDOf(s.productKey))] += s.amount
	}
	sumByCategory(byBusinessKey)
}
