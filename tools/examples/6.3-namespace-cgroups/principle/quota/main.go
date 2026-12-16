// 原理版：cgroups 暴露给用户的接口就是文件。
// 读当前进程所属 cgroup 的两个额度文件，把字节数换成 MiB、把 quota/period 换成核数。
// 不写任何文件、不需要特权；在宿主上读到 max，在受限容器里读到具体数字。
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func read(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return "<unreadable: " + err.Error() + ">"
	}
	return strings.TrimSpace(string(b))
}

func main() {
	cg := read("/proc/self/cgroup") // v2 形如 "0::/docker/<id>"
	parts := strings.SplitN(cg, ":", 3)
	if len(parts) < 3 {
		fmt.Println("cgroup_line =", cg)
		return
	}
	base := "/sys/fs/cgroup" + parts[2]
	mem, cpu := read(base+"/memory.max"), read(base+"/cpu.max")
	fmt.Println("cgroup_path =", parts[2])
	fmt.Println("memory.max_raw =", mem)
	fmt.Println("cpu.max_raw =", cpu)
	if n, err := strconv.ParseInt(mem, 10, 64); err == nil {
		fmt.Printf("memory_limit_MiB = %d  (=%d/1048576)\n", n/1048576, n)
	} else {
		fmt.Println("memory_limit_MiB = unlimited  (memory.max=max)")
	}
	q := strings.Fields(cpu)
	if len(q) == 2 {
		quota, e1 := strconv.ParseInt(q[0], 10, 64)
		period, e2 := strconv.ParseInt(q[1], 10, 64)
		if e1 == nil && e2 == nil && period > 0 {
			fmt.Printf("cpu_limit_cores = %.2f  (=%d/%d)\n", float64(quota)/float64(period), quota, period)
		}
	} else {
		fmt.Println("cpu_limit_cores = unlimited  (cpu.max=max ...)")
	}
}
