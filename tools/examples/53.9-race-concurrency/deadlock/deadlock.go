// Package deadlock 提供一个"会永久阻塞"的样本，用来演示 -timeout 如何打印所有 goroutine 栈。
package deadlock

// run 开启一条没人接收的 channel 发送，再永久阻塞 —— 典型死锁。
func run() {
	ch := make(chan int) // 无缓冲，没有接收方
	go func() { ch <- 1 }() // 这条 goroutine 会永远卡在发送
	<-make(chan int)       // 主 goroutine 也永远卡在接收
}
