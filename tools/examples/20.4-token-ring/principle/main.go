// 20.4 原理版：令牌环的「一跳 = 一条消息」与平均等待跳数。
// 不联网、不起进程；固定种子的 LCG 生成请求节点，保证本机与远程逐字一致。
package main

import "fmt"

const rounds = 200000

func meanHops(n int) float64 {
	var x uint64 = 20261213 // 固定种子：同一串请求节点，可复跑
	holder, total := 0, 0
	for i := 0; i < rounds; i++ {
		x = x*6364136223846793005 + 1442695040888963407
		req := int((x >> 33) % uint64(n)) // 取高位，低位在大 N 下周期偏短
		d := req - holder
		if d < 0 {
			d += n // 环只能单向走，不能倒着走
		}
		total += d
		holder = req
	}
	return float64(total) / rounds
}

func main() {
	fmt.Println("== 令牌环互斥·原理版（纯 Go，无网络） ==")
	fmt.Println("规则：一次进入 = 令牌沿环走到请求者，发 1 条消息；跳数 = 经过的节点间隔数")
	for _, n := range []int{3, 5, 10, 50} {
		fmt.Printf("N=%-3d 理论均值=(N-1)/2=%.2f 实测均值=%.2f 最坏=%d 消息/次=1\n",
			n, float64(n-1)/2, meanHops(n), n-1)
	}
	fmt.Println("手算 N=5：距离只可能是 0/1/2/3/4，均值 (0+1+2+3+4)/5=2.00")
}
