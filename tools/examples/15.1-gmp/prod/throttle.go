// 在 cgroup CPU 配额下制造可观测的节流：对比 GOMAXPROCS 与 cpu.stat。
package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"
)

var sink int64

func cpuMax() string {
	b, err := os.ReadFile("/sys/fs/cgroup/cpu.max")
	if err != nil {
		return "unavailable"
	}
	return string(b[:len(b)-1])
}

func stat() string {
	b, err := os.ReadFile("/sys/fs/cgroup/cpu.stat")
	if err != nil {
		return "unavailable"
	}
	lines := []string{}
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "nr_periods ") || strings.HasPrefix(l, "nr_throttled ") || strings.HasPrefix(l, "throttled_usec ") {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, " | ")
}

func main() {
	fmt.Printf("go=%s numcpu=%d gomaxprocs=%d cpu.max=%s\n",
		runtime.Version(), runtime.NumCPU(), runtime.GOMAXPROCS(0), cpuMax())
	fmt.Printf("before %s\n", stat())
	deadline := time.Now().Add(700 * time.Millisecond)
	for i := 0; i < runtime.GOMAXPROCS(0)*2; i++ {
		go func() {
			for time.Now().Before(deadline) {
				sink++
			}
		}()
	}
	time.Sleep(900 * time.Millisecond)
	fmt.Printf("after  %s\n", stat())
}
