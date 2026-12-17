package main

import (
	"flag"
	"fmt"
	"math"
)

type res struct {
	key     string
	name    string
	testedQ float64
}

func nodes(demand float64, rs []res, safe float64) (int, string) {
	need, who := 0, ""
	for _, r := range rs {
		if r.testedQ <= 0 {
			continue
		}
		if n := int(math.Ceil(demand / (r.testedQ * safe))); n > need {
			need, who = n, r.name
		}
	}
	return need, who
}

func main() {
	peak := flag.Float64("peak", 236, "峰值 QPS（来自 Prometheus 峰值查询）")
	growth := flag.Float64("growth", 0.2, "需求侧增长/预测误差余量")
	safe := flag.Float64("safe", 0.7, "单节点安全水位（70% = 压测拐点 × 0.7）")
	redundant := flag.Int("redundant", 1, "额外冗余节点数，N+1 填 1")
	azs := flag.Int("azs", 3, "可用区数；1 表示不分 AZ")
	cpu := flag.Float64("cpu", 1840, "CPU 单资源可承受的 QPS（由实测 CPU 用量外推）")
	mem := flag.Float64("mem", 4088, "内存单资源可承受的 QPS（由实测 RSS 外推）")
	conn := flag.Float64("conn", 200, "连接数单资源可承受的 QPS（连接池 / Little 定律）")
	io := flag.Float64("io", 900000, "带宽/IOPS 单资源可承受的 QPS")
	only := flag.String("only", "", "只算某个资源（cpu/mem/conn/io），用于演示单资源盲区")
	dryRun := flag.Bool("dry-run", false, "只打印假设和结果，不改任何配置")
	flag.Parse()
	if *dryRun {
		fmt.Println("dry-run：只读计算，未修改任何线上配置")
	}

	rs := []res{{"cpu", "CPU", *cpu}, {"mem", "内存", *mem}, {"conn", "连接数", *conn}, {"io", "带宽/IOPS", *io}}
	if *only != "" {
		for _, r := range rs {
			if r.key == *only {
				rs = []res{r}
			}
		}
	}
	demand := *peak * (1 + *growth)
	fmt.Printf("输入：峰值 %.0f QPS × (1+%.0f%%) = %.0f QPS；安全水位 %.0f%%；冗余 +%d；AZ 数 %d\n",
		*peak, *growth*100, demand, *safe*100, *redundant, *azs)
	for _, r := range rs {
		n, _ := nodes(demand, []res{r}, *safe)
		fmt.Printf("%s：单节点压测 %.0f QPS × %.0f%% = %.0f QPS → 基础 %d 台\n", r.name, r.testedQ, *safe*100, r.testedQ**safe, n)
	}
	base, who := nodes(demand, rs, *safe)
	fmt.Printf("瓶颈资源：%s，基础 %d 台；单机房 + N+1 = %d 台\n", who, base, base+*redundant)
	azFactor := 1.0
	if *azs > 1 {
		azFactor = 1 / (1 - 1/float64(*azs))
	}
	azBase, _ := nodes(demand*azFactor, rs, *safe)
	total := azBase + *redundant
	if total < *azs {
		total = *azs
	}
	fmt.Printf("跨 %dAZ：系数 %.2f，需求 %.0f QPS；基础 %d 台 + N+1 = %d 台\n", *azs, azFactor, demand*azFactor, azBase, total)
	if *dryRun {
		fmt.Println("dry-run 完成：确认假设无误后再改副本数；任一实测值偏差超过 20% 就重算")
	}
}