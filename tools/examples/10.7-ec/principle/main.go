// 原理版：先用一个按位异或例子看清「校验块怎么救回数据块」，再算 1PB 的三笔账。
// 只用标准库，不依赖任何组件；给定输入 → 手算表 → 输出三处数字一致。
package main

import "fmt"

func main() {
	// 最小例子：2 份数据 + 1 份校验（EC 2+1）。
	// 校验块 = 两个数据块逐位异或；坏掉其中一块，用「另一块 ^ 校验块」还原。
	a, b := 0b1010, 0b0110
	p := a ^ b
	fmt.Printf("编码：a=%04b b=%04b → 校验 p=a^b=%04b\n", a, b, p)
	fmt.Printf("坏掉 b：b=a^p=%04b，原值 b=%04b，相同=%v\n", a^p, b, a^p == b)

	// 真实参数：EC 8+3，原始数据 1PB，条带 128MiB；单价与带宽均为示例。
	const dataTB, stripeMiB = 1024.0, 128.0
	k, m := 8, 3
	overhead := float64(k+m) / float64(k) // (8+3)/8 = 11/8
	chunkMiB := stripeMiB / float64(k)    // 128/8 = 16MiB
	fmt.Printf("空间开销=(k+m)/k=%d/%d=%.3f；1PB 实存 %.0fTB（3 副本 %.0fTB）\n", k+m, k, overhead, dataTB*overhead, dataTB*3)
	fmt.Printf("条带切块=128/%d=%.0fMiB/块；%d 数据块 + %d 校验块 = %d 块\n", k, chunkMiB, k, m, k+m)
	fmt.Printf("修 1 块：副本读 1 块 %.0fMiB；EC 读 %d 块 %.0fMiB = %d 倍字节\n", stripeMiB, k, stripeMiB, k)
	repairEC := dataTB * overhead * 0.01 * float64(k)
	repairReplica := dataTB * 3 * 0.01
	fmt.Printf("年修复读(1%%故障)：副本 %.2fTB，EC %.2fTB = %.2f 倍\n", repairReplica, repairEC, repairEC/repairReplica)
}
