package main

import (
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

const (
	tasks      = 120
	serialIter = 60_000  // 串行段 ≈ 总工作量的 1/5 → p = 0.8
	parIter    = 240_000
	reps       = 5 // 每组跑 5 次取最快，压掉被抢占的样本
)

var sink float64

// 固定迭代数的 CPU 工作：工作量可复现，不依赖 sleep 的调度粒度
func work(iters int) float64 {
	x := 0.0
	for i := 0; i < iters; i++ {
		x += math.Sqrt(float64(i))
	}
	return x
}

// 模式 A 同步批：先串行做完所有串行段，再开 n 个 worker 做并行段。
// 串行段执行时并行资源全部空转 —— 这正是 Amdahl 的假设。
func barrierMode(n int) time.Duration {
	start := time.Now()
	acc := 0.0
	for i := 0; i < tasks; i++ {
		acc += work(serialIter)
	}
	var wg sync.WaitGroup
	var pulled int64
	res := make(chan float64, n)
	for w := 0; w < n; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := 0.0
			for atomic.AddInt64(&pulled, 1) <= tasks {
				local += work(parIter)
			}
			res <- local
		}()
	}
	wg.Wait()
	close(res)
	for v := range res {
		acc += v
	}
	sink += acc
	return time.Since(start)
}

// 模式 B 流水线：每个任务自己"先抢锁做串行段，再做并行段"。
// 任务 i 的串行段可以和任务 i-1 的并行段重叠，串行资源只是限流，不是全员空转。
func pipelineMode(n int) time.Duration {
	var mu sync.Mutex
	var wg sync.WaitGroup
	jobs := make(chan struct{}, tasks)
	for i := 0; i < tasks; i++ {
		jobs <- struct{}{}
	}
	close(jobs)
	res := make(chan float64, n)
	start := time.Now()
	for w := 0; w < n; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := 0.0
			for range jobs {
				mu.Lock()
				local += work(serialIter) // 全局唯一的串行资源
				mu.Unlock()
				local += work(parIter)
			}
			res <- local
		}()
	}
	wg.Wait()
	close(res)
	acc := 0.0
	for v := range res {
		acc += v
	}
	sink += acc
	return time.Since(start)
}

func minOf(k int, f func() time.Duration) time.Duration {
	best := time.Duration(1<<62 - 1)
	for i := 0; i < k; i++ {
		if d := f(); d < best {
			best = d
		}
	}
	return best
}

func amdahl(p float64, n int) float64 { return 1 / ((1 - p) + p/float64(n)) }

// 由 S(n) 反推 p：S = 1/((1-p)+p/n) => p = n(S-1)/((n-1)S)
func inferP(s float64, n int) float64 { return float64(n) * (s - 1) / (float64(n-1) * s) }

func main() {
	p := float64(parIter) / float64(serialIter+parIter)
	ns := []int{1, 2, 4, 8, 16}
	tb := map[int]time.Duration{}
	tp := map[int]time.Duration{}
	for _, n := range ns {
		tb[n] = minOf(reps, func() time.Duration { return barrierMode(n) })
		tp[n] = minOf(reps, func() time.Duration { return pipelineMode(n) })
	}

	fmt.Printf("M=%d 个任务，每任务 串行段 %d 迭代 + 并行段 %d 迭代 → p = %.3f，1/(1-p) = %.2f\n\n",
		tasks, serialIter, parIter, p, 1/(1-p))
	fmt.Printf("%-4s %-24s %-24s %s\n", "n", "同步批(实测/Amdahl)", "流水线(实测/上限)", "流水线上限")
	for _, n := range ns {
		sb := float64(tb[1]) / float64(tb[n])
		sp := float64(tp[1]) / float64(tp[n])
		bound := math.Min(1/(1-p), float64(n)/p) // 串行段与并行段可重叠时的上界
		fmt.Printf("%-4d %7v  %.2f / %.2f      %7v  %.2f / %.2f      %.2f\n",
			n, tb[n].Round(time.Millisecond), sb, amdahl(p, n),
			tp[n].Round(time.Millisecond), sp, bound, bound)
	}

	fmt.Println("\n== 从 n=2、4 反推串行占比 p ==")
	for _, m := range []struct {
		name string
		t    map[int]time.Duration
	}{{"同步批", tb}, {"流水线", tp}} {
		s2 := float64(m.t[1]) / float64(m.t[2])
		s4 := float64(m.t[1]) / float64(m.t[4])
		fmt.Printf("  %s：S(2)=%.2f → p=%.3f   S(4)=%.2f → p=%.3f\n",
			m.name, s2, inferP(s2, 2), s4, inferP(s4, 4))
	}
	fmt.Println("\n理论 p 真值 0.800：负载平稳时同步批能反推到真值附近，噪声大时会明显偏离；")
	fmt.Println("流水线会把 p 反推得偏高（它违反了 Amdahl 的假设）。反推值 >1 说明模型或测量出了问题。")
}
