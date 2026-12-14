//go:build go1.25

// Go 1.25+ 才能用 SetDefaultGOMAXPROCS：演示显式设值后如何恢复 cgroup 自适应。
package main

import (
	"fmt"
	"os"
	"runtime"
)

func main() {
	fmt.Printf("go=%s numcpu=%d before=%d env_GOMAXPROCS=%s\n",
		runtime.Version(), runtime.NumCPU(), runtime.GOMAXPROCS(0), os.Getenv("GOMAXPROCS"))
	runtime.SetDefaultGOMAXPROCS()
	fmt.Printf("after_SetDefaultGOMAXPROCS=%d\n", runtime.GOMAXPROCS(0))
}
