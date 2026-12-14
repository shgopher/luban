// 19.2 哈希分区 · 原理版
// 纯 Go，固定输入；无随机数、无时间、无 map 遍历，本机与远程逐字一致。
package main

import (
	"fmt"
	"hash/fnv"
)

// fnv32a 把字符串 key 变成 32 位整数：FNV-1a 是常见的非加密哈希。
func fnv32a(s string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return h.Sum32()
}

// moved 统计 N→N+1 时重新映射的 key 比例（key 取 0..keys-1 的整数）。
func moved(n, keys int) float64 {
	m := 0
	for k := 0; k < keys; k++ {
		if k%n != k%(n+1) {
			m++
		}
	}
	return float64(m) * 100 / float64(keys)
}

// movedDouble 统计 N→2N 时重新映射的 key 比例。
func movedDouble(n, keys int) float64 {
	m := 0
	for k := 0; k < keys; k++ {
		if k%n != k%(2*n) {
			m++
		}
	}
	return float64(m) * 100 / float64(keys)
}

func main() {
	fmt.Println("19.2 哈希分区 · 原理版（固定输入，无随机数、无时间）")
	fmt.Println()

	// 账 1：整数 key 直接取模，读者可手算核对。
	fmt.Println("账 1 —— 整数 key 的取模落点（可手算：k%8 与 k%9）")
	fmt.Printf("%-8s %-8s %-8s\n", "key", "shard%8", "shard%9")
	for k := 1001; k <= 1008; k++ {
		fmt.Printf("%-8d %-8d %-8d\n", k, k%8, k%9)
	}
	fmt.Println("（N 从 8 变 9，整列落点都改——这就是取模的脆弱处）")
	fmt.Println()

	// 账 1b：字符串 key 走 FNV-1a 变成整数，再取模。
	fmt.Println("账 1b —— 字符串 key 先 FNV-1a 再 %8 / %9")
	fmt.Printf("%-12s %-12s %-8s %-8s\n", "key", "fnv32a", "%8", "%9")
	for _, k := range []string{"user:1001", "user:1002", "user:1003", "user:1004"} {
		h := fnv32a(k)
		fmt.Printf("%-12s 0x%08x   %-8d %-8d\n", k, h, h%8, h%9)
	}
	fmt.Println()

	// 账 2：扩容迁移比例。
	fmt.Println("账 2 —— N→N+1 迁移比例（key=0..999999，理论 N/(N+1)）")
	fmt.Printf("%-10s %-10s %-10s\n", "N→N+1", "理论", "实测")
	for _, n := range []int{8, 16, 64, 100, 1000} {
		fmt.Printf("%-10s %-10s %-10s\n",
			fmt.Sprintf("%d→%d", n, n+1),
			fmt.Sprintf("%.1f%%", float64(n)*100/float64(n+1)),
			fmt.Sprintf("%.1f%%", moved(n, 1000000)))
	}
	fmt.Println()

	// 账 3：翻倍迁移比例。
	fmt.Println("账 3 —— N→2N 迁移比例（翻倍只搬新增那一位为 1 的 key，50%）")
	fmt.Printf("%-10s %-10s %-10s\n", "N→2N", "理论", "实测")
	for _, n := range []int{8, 16, 64, 100} {
		fmt.Printf("%-10s %-10s %-10s\n",
			fmt.Sprintf("%d→%d", n, 2*n), "50.0%",
			fmt.Sprintf("%.1f%%", movedDouble(n, 1000000)))
	}
	fmt.Println()

	// 账 4：预分桶粒度。
	fmt.Println("账 4 —— 桶→分片的粒度（9 个分片，桶号 % 9）")
	fmt.Printf("%-8s %-18s %-10s\n", "桶数", "每片桶数(min-max)", "最大偏离")
	for _, b := range []int{16, 64, 256, 1024, 4096} {
		counts := make([]int, 9)
		for i := 0; i < b; i++ {
			counts[i%9]++
		}
		min, max := counts[0], counts[0]
		for _, c := range counts {
			if c < min {
				min = c
			}
			if c > max {
				max = c
			}
		}
		ideal := float64(b) / 9
		dev := (float64(max) - ideal) / ideal * 100
		fmt.Printf("%-8d %-18s %-10s\n", b,
			fmt.Sprintf("%d-%d", min, max), fmt.Sprintf("%.1f%%", dev))
	}
	fmt.Println()

	// 账 5：FNV-1a 对「只差后缀」的 key 雪崩不足。
	fmt.Println("账 5 —— FNV-1a 对「只差后缀」的 key 雪崩（看 hash 低 8 位 % 16 的落点）")
	fmt.Printf("%-12s %-12s %-8s\n", "key", "fnv32a", "%16")
	for i := 0; i < 8; i++ {
		k := fmt.Sprintf("node-1#%d", i)
		h := fnv32a(k)
		fmt.Printf("%-12s 0x%08x   %-8d\n", k, h, h%16)
	}
	fmt.Println("（低位是步长 3 的等差数列，不是随机散开 → 虚拟节点 token 挤成规整一列，见 19.5）")
}
