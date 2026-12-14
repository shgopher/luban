// 15.4 生产版：真实 Go runtime 读回 GOGC / GOMEMLIMIT，配 GODEBUG=gctrace=1 看目标堆与暂停。
// go build -o gcpacer main.go && GODEBUG=gctrace=1 ./gcpacer
package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
)

var sink []*[64 * 1024]byte // 全局根：保住这批 live heap，不被编译器回收

func envOr(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func intEnv(key string, fallback int) int {
	v, err := strconv.Atoi(envOr(key, strconv.Itoa(fallback)))
	if err != nil || v < 0 {
		return fallback
	}
	return v
}

func main() {
	// SetGCPercent 的参数为负会真的关掉 GC，所以先设 100 读回旧值，再原样写回。
	oldPercent := debug.SetGCPercent(100)
	debug.SetGCPercent(oldPercent)
	// SetMemoryLimit 传负数只读取，不修改。
	oldLimit := debug.SetMemoryLimit(-1)

	liveMiB := intEnv("LIVE_MIB", 8)
	churn := intEnv("CHURN", 200)
	fmt.Printf("version=%s/%s GOMAXPROCS=%d\n", runtime.Version(), runtime.GOARCH, runtime.GOMAXPROCS(0))
	fmt.Printf("env GOGC=%s GOMEMLIMIT=%s\n", envOr("GOGC", "unset"), envOr("GOMEMLIMIT", "unset"))
	fmt.Printf("runtime GOGC=%d GOMEMLIMIT=%d\n", oldPercent, oldLimit)

	for i := 0; i < liveMiB*16; i++ { // 16 × 64 KiB = 1 MiB
		p := new([64 * 1024]byte)
		p[0] = byte(i)
		sink = append(sink, p)
	}
	fmt.Printf("live-heap=%dMiB\n", liveMiB)

	for i := 0; i < churn; i++ {
		b := make([]byte, 1<<20) // 每次新分配 1 MiB，写完就丢，制造垃圾
		b[0] = byte(i)
	}
	fmt.Printf("done churn=%dx1MiB\n", churn)
}
