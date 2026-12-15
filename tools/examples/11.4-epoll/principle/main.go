// 11.4 原理版：把「每次问一遍所有 fd」与「只取就绪」的成本算成整数账。
// 这里不调用真的 epoll（Go 不直接暴露它），而是模拟三种模型每次 wait 要做的工作量：
// 用固定输入推导出 select / poll / epoll 的拷贝次数、扫描次数与返回解析次数。
// 目标：读者拿纸笔就能复算，且 go run 的输出与手算逐字一致。
package main

import "fmt"

const (
	totalFD  = 1000 // 关注的总 fd 数
	readyFD  = 10   // 每次真正就绪的 fd 数
	waitLoop = 10000 // wait 调用次数
	fdSetBit = 1024  // select 的 fd_set 固定位图大小（FD_SETSIZE）
	pollfdSz = 8     // 一个 pollfd 结构的字节数（int fd + short events + short revents）
	eventSz  = 12    // 一个 epoll_event 的字节数（uint32 events + 8 字节 data 联合体）
)

func main() {
	fmt.Println("== 输入 ==")
	fmt.Printf("总 fd=%d，每次就绪=%d，wait 次数=%d\n", totalFD, readyFD, waitLoop)

	fmt.Println("\n== 第一笔账：每次 wait 用户→内核拷贝的字节数 ==")
	// select 每次把整个 fd_set 位图拷进内核，与关注多少 fd 无关，固定 1024 bit = 128 B。
	selCopy := fdSetBit / 8
	// poll 每次把 pollfd 数组拷进内核，数组长度 = 关注 fd 数。
	pollCopy := totalFD * pollfdSz
	// epoll 只在 epoll_ctl 注册时拷一次每个 fd；wait 不传 fd 集合，只拿就绪事件。
	epollReg := totalFD * eventSz
	epollWait := readyFD * eventSz
	fmt.Printf("select：每次拷 %d B（固定位图），%d 次共 %d B\n", selCopy, waitLoop, selCopy*waitLoop)
	fmt.Printf("poll  ：每次拷 %d B（%d fd × %d B），%d 次共 %d B\n", pollCopy, totalFD, pollfdSz, waitLoop, pollCopy*waitLoop)
	fmt.Printf("epoll ：注册一次共 %d B（%d fd × %d B），wait 每次只拷就绪 %d B，%d 次共 %d B\n",
		epollReg, totalFD, eventSz, epollWait, waitLoop, epollWait*waitLoop)

	fmt.Println("\n== 第二笔账：内核检查的 fd 次数 ==")
	fmt.Printf("select/poll：每次线性扫 %d 个 fd，%d 次共 %d 次检查\n", totalFD, waitLoop, totalFD*waitLoop)
	fmt.Printf("epoll      ：回调只处理就绪 fd，每次 %d 个，%d 次共 %d 次检查\n", readyFD, waitLoop, readyFD*waitLoop)

	fmt.Println("\n== 第三笔账：用户态解析返回值的次数 ==")
	fmt.Printf("select/poll：位图/数组再扫一遍 %d 个才知道谁就绪，%d 次共 %d 次\n", totalFD, waitLoop, totalFD*waitLoop)
	fmt.Printf("epoll      ：返回数组里只有 %d 项，%d 次共 %d 次\n", readyFD, waitLoop, readyFD*waitLoop)

	fmt.Println("\n== 汇总：wait 阶段的总工作量（检查 + 解析，单位：次） ==")
	spPer := totalFD * 2
	epPer := readyFD * 2
	fmt.Printf("select/poll：%d 次/次 wait × %d = %d\n", spPer, waitLoop, spPer*waitLoop)
	fmt.Printf("epoll      ：%d 次/次 wait × %d = %d\n", epPer, waitLoop, epPer*waitLoop)
	fmt.Printf("差距       ：%d 倍\n", spPer/epPer)

	fmt.Println("\n== ET 的漏读账：一次事件只读 4096 B，对端发了 10000 B ==")
	bufSize := 4096
	sent := 10000
	left := sent
	reads := 0
	for left > 0 {
		if left >= bufSize {
			left -= bufSize
		} else {
			left = 0
		}
		reads++
	}
	fmt.Printf("读到 EAGAIN 需要 %d 次 read（%d = 4096 + 4096 + 1808）\n", reads, sent)
	fmt.Printf("LT 模式：只读 1 次就不读了，剩 %d B；下次 epoll_wait 还会通知，最终能读完\n", sent-bufSize)
	fmt.Printf("ET 模式：只读 1 次就不读了，剩 %d B；状态没变化，内核不再通知，连接挂死\n", sent-bufSize)
}
