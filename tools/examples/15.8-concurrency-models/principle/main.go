package main

import (
	"fmt"
	"sync"
)

const workers = 4
const adds = 1000
const want = workers * adds

// 把两个 goroutine 的「读-改-写」交错排成一条确定序列，看丢更新怎么发生。
// 真实并发里这三步谁先谁后由调度器决定；这里摆出来只为把账算清。
func lostUpdate() {
	counter := 0
	fmt.Println("两次并发 +1 的交错（A、B 各加一次）:")
	fmt.Printf("  A load = %d\n", counter)
	a := counter
	fmt.Printf("  B load = %d   <- B 也读到旧值 0\n", counter)
	b := counter
	counter = a + 1
	fmt.Printf("  A store = %d\n", counter)
	counter = b + 1
	fmt.Printf("  B store = %d  <- 用旧值算，覆盖了 A 的写入\n", counter)
	fmt.Printf("两次 +1 后 counter=%d 期望=2 丢了=1\n", counter)
}

// 1) 线程模型：共享内存 + 锁
func mutexModel() int {
	var mu sync.Mutex
	counter := 0
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < adds; j++ {
				mu.Lock()
				counter++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return counter
}

// 2) CSP：channel 只传「加几次」，counter 只由一个 owner goroutine 碰
func cspModel() int {
	addsCh := make(chan int)
	done := make(chan int)
	go func() {
		counter := 0
		for n := range addsCh {
			counter += n
		}
		done <- counter
	}()
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < adds; j++ {
				addsCh <- 1
			}
		}()
	}
	wg.Wait()
	close(addsCh)
	return <-done
}

// 3) Actor：mailbox + 单 goroutine 消费，带 reply channel 保证顺序
type msg struct {
	n     int
	reply chan int
}

func actorModel() int {
	mailbox := make(chan msg)
	go func() {
		counter := 0
		for m := range mailbox {
			counter += m.n
			m.reply <- counter
		}
	}()
	var wg sync.WaitGroup
	var finalMu sync.Mutex
	final := 0
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < adds; j++ {
				r := make(chan int)
				mailbox <- msg{n: 1, reply: r}
				v := <-r
				finalMu.Lock()
				final = v
				finalMu.Unlock()
			}
		}()
	}
	wg.Wait()
	close(mailbox)
	return final
}

// 4) 数据流：每片私有计数，reduce 阶段求和
func dataflowModel() int {
	parts := make([]int, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(k int) {
			defer wg.Done()
			local := 0
			for j := 0; j < adds; j++ {
				local++
			}
			parts[k] = local
		}(i)
	}
	wg.Wait()
	sum := 0
	for _, p := range parts {
		sum += p
	}
	return sum
}

func main() {
	lostUpdate()
	fmt.Println()
	fmt.Printf("同一个计数器，四种串行化方式 —— %d worker × %d 次 +1，期望=%d\n", workers, adds, want)
	models := []struct {
		name string
		fn   func() int
		who  string
	}{
		{"Mutex(共享内存+锁)", mutexModel, "sync.Mutex"},
		{"CSP(channel交接)", cspModel, "owner goroutine"},
		{"Actor(mailbox)", actorModel, "mailbox 消费者"},
		{"数据流(map-reduce)", dataflowModel, "reduce 求和"},
	}
	for _, m := range models {
		got := m.fn()
		fmt.Printf("模型=%s 结果=%d 期望=%d 串行化者=%s\n", m.name, got, want, m.who)
	}
}
