package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type spinlock struct{ v int32 }

func (s *spinlock) Lock() int64 {
	var spins int64
	for !atomic.CompareAndSwapInt32(&s.v, 0, 1) {
		spins++
		runtime.Gosched()
	}
	return spins
}
func (s *spinlock) Unlock() { atomic.StoreInt32(&s.v, 0) }

func cswch() (v, nv int) {
	b, _ := os.ReadFile("/proc/self/status")
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "voluntary_ctxt_switches:") {
			v, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "voluntary_ctxt_switches:")))
		}
		if strings.HasPrefix(line, "nonvoluntary_ctxt_switches:") {
			nv, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "nonvoluntary_ctxt_switches:")))
		}
	}
	return
}

func main() {
	mode := os.Getenv("MODE")
	if mode == "litmus" {
		var data, ready int32
		stale := 0
		for i := 0; i < 200000; i++ {
			atomic.StoreInt32(&ready, 0)
			atomic.StoreInt32(&data, 0)
			done := make(chan struct{})
			go func() {
				data = 42
				atomic.StoreInt32(&ready, 1)
				close(done)
			}()
			for atomic.LoadInt32(&ready) == 0 {
			}
			if atomic.LoadInt32(&data) != 42 {
				stale++
			}
			<-done
		}
		fmt.Printf("litmus pairs=200000 stale=%d\n", stale)
		return
	}
	if mode == "futex" {
		var mu sync.Mutex
		before, _ := cswch()
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := 0; j < 2000; j++ {
					mu.Lock()
					time.Sleep(20 * time.Microsecond)
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		after, afterNV := cswch()
		fmt.Printf("mutex contended: voluntary_delta=%d nonvoluntary_now=%d\n", after-before, afterNV)
		return
	}
	var sl spinlock
	var counter, totalSpins int64
	var wg sync.WaitGroup
	start := time.Now()
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100000; j++ {
				atomic.AddInt64(&totalSpins, sl.Lock())
				counter++
				sl.Unlock()
			}
		}()
	}
	wg.Wait()
	fmt.Printf("spinlock counter=%d spins=%d elapsed_ms=%d\n", counter, totalSpins, time.Since(start).Milliseconds())
	var mu sync.Mutex
	counter = 0
	start = time.Now()
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100000; j++ {
				mu.Lock()
				counter++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	fmt.Printf("mutex counter=%d elapsed_ms=%d\n", counter, time.Since(start).Milliseconds())
}
