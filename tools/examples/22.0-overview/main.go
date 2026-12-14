// 22.0 第 22 章概论：故障模型与理论边界的五笔整数账。
// 只用标准库，不取系统时间、不联网、不用随机数，任何机器输出逐字一致。
package main

import (
	"fmt"
	"math"
)

type fault struct {
	name  string
	voice string // 坏节点对别人呈现的样子
	fix   string // 对应的兜底动作
}

type quorumCase struct {
	label string
	f     int
	n     int
	q     int
}

type detectorCase struct {
	label   string
	elapsed int // 距上一次心跳的毫秒数
	period  int // 预期心跳周期（毫秒）
	limit   float64
}

func main() {
	fmt.Println("=== 22.0 故障模型与理论边界：五笔整数账 ===")
	faultLedger()
	flpLedger()
	detectorLedger()
	partialSyncLedger()
	costLedger()
	fmt.Println("=== 完 ===")
}

// 账 1：四种坏法在外界看来是「沉默」还是「说谎」，决定能不能靠重试兜住。
func faultLedger() {
	fmt.Println()
	fmt.Println("[1] 故障分类：坏法不同，兜法不同")
	rows := []fault{
		{"崩溃", "沉默：不回话，也不说错话", "换一台副本重试即可"},
		{"遗漏", "丢消息或重发：该到的没到、到了两遍", "重传加去重：同一请求号只认一次"},
		{"时序", "迟到：没死，但 reply 超过期限", "超时判死；短了误判，长了恢复慢"},
		{"拜占庭", "说谎：对不同人给不同答案", "重试没用：多数表决加签名，n>=3f+1"},
	}
	for _, r := range rows {
		fmt.Printf("  %-8s voice=%-28s fix=%s\n", r.name, r.voice, r.fix)
	}
	fmt.Println("  读法：前三类遵守协议、只是没做到；第四类主动破坏协议，+n 台才挡得住")
}

// 账 2：FLP 三条前提同时成立时，不能保证有限步终止——不是「共识做不了」。
func flpLedger() {
	fmt.Println()
	fmt.Println("[2] FLP 三前提与一条教学轨迹（示意，不是形式证明）")
	fmt.Println("  异步 = 消息延迟没有上界；可崩溃 = 至少一个进程可能沉默；确定性 = 同一输入同一调度得同一结果")
	fmt.Println("  初始 p,q 都可见 0 和 1  -> 二价（两种决定都还和已知信息相容）")
	fmt.Println("  调度 A: p 把自己的 0 送到 q -> q 可以定 0")
	fmt.Println("  调度 B: p 沉默（可能是慢，也可能是死，q 分不出）")
	fmt.Println("  若 q 在 B 里定 0，而 p 实际持 1 -> 两个正确进程决定不同，破坏一致性")
	fmt.Println("  结论: q 不敢在有限步内定；FLP 否的是『保证终止』，不是『共识解存在』")
}

// 账 3：φ 值随「距上次心跳多久」增长，阈值一到就判死；快慢与误判同一枚硬币。
func detectorLedger() {
	fmt.Println()
	fmt.Println("[3] 故障检测器：phi 值教学账（指数到达间隔模型，非生产阈值）")
	fmt.Println("  phi = -log10(exp(-t/T)) = t / (T * ln10)")
	cases := []detectorCase{
		{"0.5 个周期", 500, 1000, 3},
		{"1 个周期", 1000, 1000, 3},
		{"3 个周期", 3000, 1000, 3},
		{"7 个周期", 7000, 1000, 3},
	}
	for _, c := range cases {
		phi := -math.Log10(math.Exp(-float64(c.elapsed) / float64(c.period)))
		fmt.Printf("  t=%4dms T=%4dms phi=%.3f 判死=%t (阈值 %.0f)\n",
			c.elapsed, c.period, phi, phi >= c.limit, c.limit)
	}
	fmt.Println("  同一 T 下 t 越大越敢判；T 调小则同样 t 得到更大 phi：更快也更容易误判")
}

// 账 4：GST 之后延迟才有上界 Delta；超时取 Delta + 余量，两轮消息给出决定时刻上界。
func partialSyncLedger() {
	fmt.Println()
	fmt.Println("[4] 部分同步：GST 之后才敢定超时")
	gst := 5000
	delta := 200
	timeout := 300 // > Delta，留 100ms 余量
	fmt.Printf("  GST 之前: 无延迟上界，任何固定超时都可能误判\n")
	fmt.Printf("  GST 之后: Delta=%dms，超时=%dms (>Delta，余量 %dms)\n", delta, timeout, timeout-delta)
	fmt.Printf("  两轮消息: 2 x %dms = %dms\n", timeout, 2*timeout)
	fmt.Printf("  决定时刻 <= GST + %dms = %dms\n", 2*timeout, gst+2*timeout)
	fmt.Println("  读法：部分同步换的是『最终有上界』，不是『一直有上界』")
}

// 账 5：同一笔容错预算，在不同故障模型下买到的副本数与代价。
func costLedger() {
	fmt.Println()
	fmt.Println("[5] 成本：故障模型决定副本数，假设决定承诺")
	cases := []quorumCase{
		{"叛徒 f=1 配 3 台（错）", 1, 3, 2},
		{"口头消息 f=1", 1, 4, 3},
		{"口头消息 f=2", 2, 7, 5},
	}
	for _, c := range cases {
		overlap := 2*c.q - c.n
		fmt.Printf("  %-22s f=%d n=%d q=%d 交集下界=2q-n=%d=f%+d 安全=%t\n",
			c.label, c.f, c.n, c.q, overlap, overlap-c.f, overlap >= c.f+1)
	}
	fmt.Println("  签名把下界从 3m+1 降到 m+2（m=1: 4 -> 3），但前提是私钥不外泄")
	fmt.Println("  工程仍按 3f+1 + 2f+1 quorum：签名证明『谁签过』，不证明『说的真』")
	fmt.Println("  f=1：崩溃模型 2f+1=3 台；拜占庭模型 3f+1=4 台，多的一台买的是『有人故意说谎』")
}
