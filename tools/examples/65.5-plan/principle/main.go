// go run .：4 个租户各 2 个用户，同一把 FNV-1a 桶函数，对比按用户切与按租户切。
package main

import "fmt"

func bucket(s string) uint32 { // FNV-1a 32 位哈希，对 100 取模得到 0–99 的桶号
	x := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		x = (x ^ uint32(s[i])) * 16777619
	}
	return x % 100
}

func main() {
	tenants := []string{"nova", "acme", "pulse", "quartz"}
	for _, t := range tenants {
		tb := bucket("tenant:" + t) // 整租户共用一个桶号
		fmt.Printf("%-6s 租户桶=%02d 走v2=%v | 用户桶:", t, tb, tb < 20)
		for _, u := range []string{"alice", "bob"} {
			ub := bucket("user:" + t + ":" + u) // 每个用户独立一个桶号
			fmt.Printf(" %s=%02d(走v2=%v)", u, ub, ub < 20)
		}
		fmt.Println()
	}
}
