// 8.18 原理版：把「二层剪树、三层多路径、收敛比」算成三笔可手算的账。
// 无外部依赖，go run main.go 即可跑。输入固定，输出逐字稳定。
package main

import "fmt"

// flow 是一股“流”：同一个源到同一个目的的一串包。真实交换机按五元组哈希，
// 这里只用源/目的 IP 的最后一字节做哈希，方便你手算核对。
type flow struct {
	name   string
	srcLast byte
	dstLast byte
}

// ecmpPath 返回这股流该走第几条等价路径。哈希 = 源末字节 XOR 目的末字节，
// 再对路径数取模——这就是 ECMP 把不同流摊到不同链路的核心动作。
func ecmpPath(f flow, paths int) int {
	return int(f.srcLast^f.dstLast) % paths
}

// 八股固定流，末字节两两不同，便于手算 XOR。
var flows = []flow{
	{"web→db-1", 11, 21},
	{"web→db-2", 12, 22},
	{"web→cache", 13, 23},
	{"api→db-1", 14, 21},
	{"api→db-2", 15, 22},
	{"job→log", 16, 23},
	{"web→api", 17, 24},
	{"job→db-1", 18, 21},
}

func main() {
	fmt.Println("=== 账 1：两条上行链路，STP 剪树 vs ECMP 双活 ===")
	fmt.Println("流            src^dst  末字节XOR  STP(只留p0)  ECMP(p0/p1)")
	stpUsed, ecmp0, ecmp1 := 0, 0, 0
	for _, f := range flows {
		xor := f.srcLast ^ f.dstLast
		p := ecmpPath(f, 2)
		pStp := 0 // STP 把图上其余链路阻塞，只留 p0 转发
		stpUsed++
		if p == 0 {
			ecmp0++
		} else {
			ecmp1++
		}
		fmt.Printf("%-12s  %3d^%-3d  %8d  %11d  p%d\n", f.name, f.srcLast, f.dstLast, xor, pStp, p)
	}
	fmt.Printf("合计：STP 走 p0 的流=%d，p1 永远空着（带宽只用一半）\n", stpUsed)
	fmt.Printf("合计：ECMP p0=%d 股、p1=%d 股，两条都在转发\n\n", ecmp0, ecmp1)

	fmt.Println("=== 账 2：加 spine 就是加路径，哈希自动摊开 ===")
	for _, paths := range []int{2, 4} {
		count := make([]int, paths)
		for _, f := range flows {
			count[ecmpPath(f, paths)]++
		}
		fmt.Printf("%d 条等价路径分布：", paths)
		for i, c := range count {
			fmt.Printf("p%d=%d ", i, c)
		}
		fmt.Println()
	}
	fmt.Println()

	fmt.Println("=== 账 3：收敛比 = 下行总带宽 / 上行总带宽 ===")
	// 一台 leaf：48 个 10G 下行口接服务器，上行若干条 40G。
	const downPorts, downGbps, upGbps = 48, 10, 40
	down := downPorts * downGbps
	fmt.Printf("下行总带宽 = %d 口 × %dG = %dG\n", downPorts, downGbps, down)
	for _, ups := range []int{2, 4, 12} {
		up := ups * upGbps
		fmt.Printf("上行 %d 条 × %dG = %3dG  →  收敛比 %d:1（%d 台满速互拷才堵）\n",
			ups, upGbps, up, down/up, down/up)
	}
	fmt.Println("1:1 无阻塞需要上行 =", down/upGbps, "条 40G；加 spine 就是把上行条数加上去。")
}
