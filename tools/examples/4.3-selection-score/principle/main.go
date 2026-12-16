// 原理版：只用固定输入演示三步——先定尺子、先过否决、再算分与敏感度。
// 分数是演示假设，不是对 Kafka / RocketMQ / RabbitMQ 的产品评测。
package main

import "fmt"

type dim struct {
	name                  string
	weight                float64
	kafka, rocket, rabbit float64
}

func total(ds []dim, which string) float64 {
	sum := 0.0
	for _, d := range ds {
		s := d.kafka
		if which == "RocketMQ" {
			s = d.rocket
		}
		if which == "RabbitMQ" {
			s = d.rabbit
		}
		sum += s / 5 * d.weight // 标尺 5 分，归一化到 100 分制
	}
	return sum
}

func main() {
	ds := []dim{
		{"功能匹配", 25, 3, 4.5, 3.5},
		{"成熟度", 20, 5, 4.5, 5},
		{"性能与容量", 15, 5, 4, 2.5},
		{"生态与人才", 15, 5, 4, 4.5},
		{"运维复杂度", 10, 4, 3, 4.5},
		{"成本", 10, 4, 4, 3.5},
		{"可迁移性", 5, 5, 4, 4},
	}
	wsum := 0.0
	for _, d := range ds {
		wsum += d.weight
	}
	fmt.Printf("=== 先定尺子 ===\n权重和=%.0f 标尺=5 平手带=10%%\n", wsum)

	fmt.Println("=== 先过否决 ===")
	fmt.Println("NewMQ 各维满分=100.0，但维护=false、支持=false → 否决，不参与打分")

	fmt.Println("=== 打分与平手 ===")
	k, r, b := total(ds, "Kafka"), total(ds, "RocketMQ"), total(ds, "RabbitMQ")
	fmt.Printf("Kafka=%.1f RocketMQ=%.1f RabbitMQ=%.1f\n", k, r, b)
	gap, ratio := k-r, (k-r)/k
	fmt.Printf("首名=Kafka 次名=RocketMQ 分差=%.1f 相对分差=%.1f%% → 平手（带=10%%）\n", gap, ratio*100)

	fmt.Println("=== 敏感度 ===")
	moved := append([]dim(nil), ds...)
	for i := range moved {
		if moved[i].name == "成熟度" {
			moved[i].weight -= 10
		}
		if moved[i].name == "功能匹配" {
			moved[i].weight += 10
		}
	}
	k2, r2 := total(moved, "Kafka"), total(moved, "RocketMQ")
	fmt.Printf("成熟度-10 → 功能匹配+10：Kafka=%.1f RocketMQ=%.1f → 首名=%s\n", k2, r2, winner(k2, r2))
}

func winner(a, b float64) string {
	if a > b {
		return "Kafka"
	}
	return "RocketMQ"
}
