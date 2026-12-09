// 原理版 2：CPU 不高但很慢，pprof 到底看得见什么。
//
// 模拟一次“每次请求 20ms CPU + 200ms 等下游”的调用：
//   - CPU profile 只记录在 CPU 上跑的那 20ms；
//   - block profile 记录等 channel 那 200ms（需要先 SetBlockProfileRate）。
//
// 运行：go run ./principle/offcpu
// 产物：.cache/offcpu-cpu.pprof、.cache/offcpu-block.pprof
package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/pprof"
	"sync"
	"time"
)

// burnCPU：真的在算（sha 之类的热点会被 CPU profile 抓到）。
func burnCPU(d time.Duration) {
	end := time.Now().Add(d)
	x := 0
	for time.Now().Before(end) {
		for i := 0; i < 10000; i++ {
			x += i * i
		}
	}
	_ = x
}

// waitDownstream：等下游 200ms。这段时间线程不在 CPU 上，
// CPU profile 里几乎看不到它；block profile 里它才是大头。
func waitDownstream(d time.Duration) {
	ch := make(chan struct{})
	go func() {
		time.Sleep(d)
		close(ch)
	}()
	<-ch
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	// 关键开关：默认是 0（不采样），不开就永远看不到阻塞
	runtime.SetBlockProfileRate(1)

	cpuF, err := os.Create(".cache/offcpu-cpu.pprof")
	must(err)
	blockF, err := os.Create(".cache/offcpu-block.pprof")
	must(err)

	must(pprof.StartCPUProfile(cpuF))

	var wg sync.WaitGroup
	deadline := time.Now().Add(10 * time.Second)
	var reqs int
	for i := 0; i < 4; i++ { // 4 个并发“请求”
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(deadline) {
				burnCPU(20 * time.Millisecond)
				waitDownstream(200 * time.Millisecond)
				reqs++
			}
		}()
	}
	wg.Wait()
	pprof.StopCPUProfile()
	must(cpuF.Close())

	must(pprof.Lookup("block").WriteTo(blockF, 0))
	must(blockF.Close())

	fmt.Printf("完成 %d 次请求，每次约 20ms CPU + 200ms 等待\n", reqs)
	fmt.Println("CPU 占用约 4 × 20/220 ≈ 36%，但单次请求耗时约 220ms")
}
