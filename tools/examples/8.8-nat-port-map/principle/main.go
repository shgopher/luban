// 原理版：把 NAT 的“查表改写”和端口账算成可手算的四笔。不联网、不取时间、不用随机数。
package main

import (
	"fmt"
	"strings"
)

type entry struct{ in, out, peer string }

func main() {
	table := []entry{
		{"10.0.1.5:53124", "203.0.113.7:40001", "203.0.113.9:443"},
		{"10.0.1.6:40000", "203.0.113.7:40002", "203.0.113.9:443"},
	}
	fmt.Println("[1] SNAT 查表：内部端点 -> 外部端点")
	for _, e := range table {
		// 真实设备按“内部四元组”找到外部端口，回包按外部四元组反查。
		fmt.Printf("出站 %s -> %s -> %s\n", e.in, e.out, e.peer)
	}
	fmt.Printf("回包 %s:443 -> 反查 %s -> %s\n", "203.0.113.9", table[0].out, table[0].in)
	fmt.Println("[2] DNAT 查表：公网端口 -> 内网端口")
	fmt.Println("入站 203.0.113.7:8443 -> 10.0.1.5:5432；源 IP 198.51.100.8 保持不变")

	fmt.Println("[3] 端口账：可用 40000-40009 共 10 个，12 条连接")
	used := make(map[int]bool)
	fail := 0
	for i := 0; i < 12; i++ {
		port := 40000 + i
		if port > 40009 {
			fail++
			continue
		}
		used[port] = true
	}
	next := "无（这段已用尽）"
	if 40000+len(used) <= 40009 {
		next = fmt.Sprintf("%d", 40000+len(used))
	}
	fmt.Printf("分配=%d 失败=%d 下一个可用端口=%s\n", len(used), fail, next)
	fmt.Println("整段 1024-65535 共 64512 个端口；同一源 IP 到同一目标 IP:port 共用这笔账")

	fmt.Println("[4] XFF 信任：原始头 1.2.3.4, 198.51.100.1")
	parts := strings.Split("1.2.3.4, 198.51.100.1", ",")
	fmt.Printf("取第一段=%s（可伪造） 取最后一跳=%s（自己那跳追加，可信）\n",
		strings.TrimSpace(parts[0]), strings.TrimSpace(parts[len(parts)-1]))
}
