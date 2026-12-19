// 70.4 原理版：用 []byte 实现「谁赞了这条」的位图（SETBIT / GETBIT / BITCOUNT 的内部样子）。
// 运行：go run .（标准库，无需 Redis / MySQL）
package main

import "fmt"

// BitSet 是位图：1 个用户占 1 bit，8 个用户共用 1 字节（byte）。
type BitSet []byte

func (b BitSet) Set(uid int) { b[uid/8] |= 1 << (uid % 8) } // 第 uid/8 个字节的第 uid%8 位
func (b BitSet) Get(uid int) bool {
	return b[uid/8]&(1<<(uid%8)) != 0
}
func (b BitSet) Count() int {
	n := 0
	for _, v := range b {
		for ; v != 0; v &= v - 1 { // 每次清掉最低位的 1，清几次就有几个 1
			n++
		}
	}
	return n
}

func main() {
	b := make(BitSet, 1_000_000/8) // 100 万个用户 → 125000 字节
	for _, uid := range []int{0, 1, 6, 7, 42, 999999} {
		b.Set(uid)
	}
	fmt.Printf("user 42 -> byte %d, bit %d, mask 0x%02x\n", 42/8, 42%8, 1<<(42%8))
	fmt.Printf("byte[0]=%08b (%d)  byte[5]=%08b (%d)  byte[124999]=%08b (%d)\n",
		b[0], b[0], b[5], b[5], b[124999], b[124999])
	fmt.Printf("Get(41)=%v Get(42)=%v Get(43)=%v Count()=%d\n", b.Get(41), b.Get(42), b.Get(43), b.Count())
	fmt.Printf("100 万用户占用 %d 字节 (%.1f KiB)\n", len(b), float64(len(b))/1024)
}
