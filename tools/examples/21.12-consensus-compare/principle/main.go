package main

// 21.12 共识算法对比——原理版：把正文里"能算的账"跑出来。
// 无外部依赖、无网络、无随机数，go run . 每次输出逐字一致。
// 四笔账：① 单 leader 串行吞吐 = 批大小/RTT ② CFT 与 BFT 的副本/ quorum /消息量
//         ③ 多数派 quorum 交两次 vs 读写 quorum 交一次 ④ 三种读路径的 RTT 与一致性
import "fmt"

// majority 返回 N 个副本里的最小多数派 q = floor(N/2)+1。
func majority(n int) int { return n/2 + 1 }

func main() {
	type rttCase struct {
		name string
		ms   float64
	}
	rtts := []rttCase{
		{"同 AZ", 0.5},
		{"同城跨 AZ", 1},
		{"北京–上海", 30},
		{"中美", 180},
	}
	batches := []int{1, 10, 100, 1000}

	fmt.Println("=== 账1：单 leader 串行提交吞吐上限 = 批大小 / RTT (ops/s) ===")
	fmt.Printf("%-14s", "RTT")
	for _, b := range batches {
		fmt.Printf("%10s", fmt.Sprintf("批=%d", b))
	}
	fmt.Println()
	for _, r := range rtts {
		fmt.Printf("%-14s", fmt.Sprintf("%s(%.1fms)", r.name, r.ms))
		for _, b := range batches {
			fmt.Printf("%10.0f", float64(b)/(r.ms/1000))
		}
		fmt.Println()
	}
	fmt.Printf("跨城 30ms 单 key 串行提交 = %.0f ops/s (1/0.03)\n", 1/0.03)

	fmt.Println()
	fmt.Println("=== 账2：崩溃容错(2f+1) 与 拜占庭容错(3f+1) 的副本 / quorum / 消息量 ===")
	fmt.Println("f  CFT副本 CFTquorum  BFT副本 BFTquorum  CFT消息(2n) BFT粗算(2n^2) BFT逐项(2n(n-1)+n)")
	for f := 1; f <= 3; f++ {
		cn, cq := 2*f+1, f+1
		bn, bq := 3*f+1, 2*f+1
		fmt.Printf("%d  %8d %10d  %8d %10d  %10d %12d %18d\n", f, cn, cq, bn, bq, 2*cn, 2*bn*bn, 2*bn*(bn-1)+bn)
	}
	fmt.Printf("n=4: CFT=%d BFT粗算=%d BFT逐项=%d ; n=7: CFT=%d BFT粗算=%d BFT逐项=%d\n",
		2*4, 2*4*4, 2*4*3+4, 2*7, 2*7*7, 2*7*6+7)

	fmt.Println()
	fmt.Println("=== 账3：quorum 交集（N=5，q=3）===")
	q := majority(5)
	fmt.Printf("多数派: q=%d, 提交集∩选举集 最小交集 = 2q-N = %d（交两次，保已提交不丢）\n", q, 2*q-5)
	fmt.Printf("读写 quorum: W=2,R=4, 写集合∩读集合 最小交集 = W+R-N = %d（交一次，只保读己之写）\n", 2+4-5)

	fmt.Println()
	fmt.Println("=== 账4：三种读路径的额外 RTT 与一致性 ===")
	fmt.Println("从 leader 直接读 : 0 RTT  | 不保证（可能旧值）")
	fmt.Println("ReadIndex        : 1 RTT  | 线性一致（多数派确认Leader身份）")
	fmt.Println("租约读(lease)    : 0 RTT  | 线性一致（依赖时钟漂移 < 租约）")
}
