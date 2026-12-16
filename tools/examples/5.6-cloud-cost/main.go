package main

// 原理版：把一张云账单按四类维度拆开，算单位成本与影子成本。
// 数据来自 tools/examples/5.6-cloud-cost/bill.csv / volume.csv（示例账单，非真实厂商导出）。
import "fmt"

type line struct {
	category, tag string
	amount        float64
}

func sum(ls []line, cat string) float64 {
	var t float64
	for _, l := range ls {
		if cat == "" || l.category == cat {
			t += l.amount
		}
	}
	return t
}

func main() {
	nov := []line{
		{"compute", "svc/checkout", 86.40}, {"storage", "svc/checkout", 10.00},
		{"storage", "svc/media", 46.00}, {"network", "svc/checkout", 13.50},
		{"network", "svc/media", 72.00}, {"requests", "svc/checkout", 36.00},
	}
	dec := []line{
		{"compute", "svc/checkout", 259.20}, {"storage", "svc/checkout", 10.00},
		{"storage", "svc/media", 46.00}, {"network", "svc/checkout", 135.00},
		{"network", "svc/media", 72.00}, {"requests", "svc/checkout", 39.60},
		{"storage", "UNTAGGED", 50.00}, {"network", "UNTAGGED", 26.28},
		{"storage", "UNTAGGED", 15.00},
	}
	fmt.Println("== 四类维度（12月, 美元）==")
	for _, c := range []string{"compute", "network", "storage", "requests"} {
		fmt.Printf("  %-9s %8.2f\n", c, sum(dec, c))
	}
	novTotal, decTotal := sum(nov, ""), sum(dec, "")
	unitNov := novTotal / 1.0  // 100万单
	unitDec := decTotal / 1.1  // 110万单
	var sh float64
	for _, l := range dec {
		if l.tag == "UNTAGGED" {
			sh += l.amount
		}
	}
	fmt.Printf("\n11月总账单 %.2f / 100万单 -> 单位成本 %.4f 美元/百万单\n", novTotal, unitNov)
	fmt.Printf("12月总账单 %.2f / 110万单 -> 单位成本 %.4f 美元/百万单\n", decTotal, unitDec)
	fmt.Printf("账单增长 %.1f%%, 单量增长 %.1f%%, 单位成本增长 %.1f%%\n",
		(decTotal/novTotal-1)*100, 10.0, (unitDec/unitNov-1)*100)
	fmt.Printf("影子成本(UNTAGGED) %.2f 美元, 占12月账单 %.1f%%\n", sh, sh/decTotal*100)
	fmt.Printf("关掉闲置后 12月账单 %.2f -> 单位成本 %.4f 美元/百万单\n",
		decTotal-sh, (decTotal-sh)/1.1)
}
