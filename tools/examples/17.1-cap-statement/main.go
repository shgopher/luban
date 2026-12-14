package main

import (
	"fmt"
	"math"
)

type replica struct {
	name  string
	value int
}

func main() {
	a, b := replica{"A", 0}, replica{"B", 0}
	fmt.Printf("[1] 分区前：%s=%d %s=%d，两边同步\n", a.name, a.value, b.name, b.value)

	// 分区只丢消息：A 写成功，B 不知道这次写
	a.value = 1
	fmt.Printf("[2] 分区后 W(x=1) 落到 %s：%s=%d；消息丢失：%s=%d\n", a.name, a.name, a.value, b.name, b.value)

	// AP：每个请求都回答，代价是可能回答旧值
	fmt.Printf("[3] AP 读 %s：回答 %d（每个请求都有回答，但线性一致要求读到 1）\n", b.name, b.value)
	// CP：不回答旧值，代价是这次请求没有结果
	fmt.Printf("[3] CP 读 %s：拒绝回答 UNAVAILABLE（没有返回旧值，但这个请求没得到结果）\n", b.name)
	fmt.Printf("[3] 控制组：先同步再读 -> %s=1，C 与 A 同时成立\n", b.name)

	// 1000 条链路、单链路年故障率 0.1%：至少一次分区的概率
	links, rate := 1000, 0.001
	exact := 1.0
	for i := 0; i < links; i++ {
		exact *= 1 - rate
	}
	fmt.Printf("[4] 精确 P(至少一次)=1-(1-%.4f)^%d=%.2f%%\n", rate, links, (1-exact)*100)
	fmt.Printf("[4] 泊松近似 1-e^-(%d*%.4f)=%.2f%%（e 是自然常数，约 2.71828）\n", links, rate, (1-math.Exp(-float64(links)*rate))*100)
}
