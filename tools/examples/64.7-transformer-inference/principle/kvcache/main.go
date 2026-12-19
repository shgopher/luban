// 原理版二：算两笔账——KV Cache 占多少显存，decode 单 token 的理论下界。
package main

import "fmt"

type cfg struct {
	name                 string
	layers, kvHeads, dim int
	weightsGB            float64
}

func main() {
	ms := []cfg{
		{"7B", 32, 32, 128, 14},
		{"70B", 80, 64, 128, 140},
		{"70B-GQA(8 KV heads)", 80, 8, 128, 140},
	}
	fmt.Println("模型                   KV/token    8k        32k        权重(fp16)")
	for _, m := range ms {
		// K、V 各一份；fp16 每个数占 2 字节。
		perToken := 2 * m.layers * m.kvHeads * m.dim * 2
		mib := float64(perToken) / (1 << 20)
		fmt.Printf("%-22s %6.2f MiB %6.1f GiB %6.1f GiB  %.0f GB\n",
			m.name, mib, mib*8192/1024, mib*32768/1024, m.weightsGB)
	}
	fmt.Println("\ndecode 单 token 下界 = 权重字节 / 显存带宽（按 2 TB/s）：")
	for _, m := range []cfg{{"7B fp16", 0, 0, 0, 14}, {"70B fp16", 0, 0, 0, 140}, {"70B int4", 0, 0, 0, 35}} {
		fmt.Printf("  %-9s %5.0f GB -> %5.1f ms\n", m.name, m.weightsGB, m.weightsGB/2000*1000)
	}
}
