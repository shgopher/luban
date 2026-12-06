package main

import (
	"fmt"
	"math/rand"
	"slices"
)

// 本文件是「五种经典排序」的演示：插入、归并、快排、堆排。
// 计数排序在 main.go 里（窄值域那一组），这里不重复。
// 每个实现都只保留「理解所需的最小版本」，不是生产实现。

// ---------- 插入排序 ----------
// 像整理手里的牌：左边永远是一手已经排好的牌，每次抽一张插到正确位置。
// 数据基本有序时几乎不用搬牌，所以它在小段和近似有序数据上非常快。
func insertionSort(a []int) {
	for i := 1; i < len(a); i++ {
		v := a[i]
		j := i - 1
		for j >= 0 && a[j] > v { // 比 v 大的都往右挪一格
			a[j+1] = a[j]
			j--
		}
		a[j+1] = v // 空出来的位置放 v
	}
}

// ---------- 归并排序 ----------
// 两队各自按身高站好，每次从两个队头取矮的那个进结果队。
// 稳定：相等时先取左边，所以同键元素的原始顺序不会乱。
func mergeInts(x, y []int) []int {
	out := make([]int, 0, len(x)+len(y))
	i, j := 0, 0
	for i < len(x) && j < len(y) {
		if x[i] <= y[j] { // <= 保证稳定
			out = append(out, x[i])
			i++
		} else {
			out = append(out, y[j])
			j++
		}
	}
	return append(append(out, x[i:]...), y[j:]...)
}

// mergeSort：递归版。buf 是复用的临时缓冲，只分配一次，
// 这样「额外内存 O(n)」这句话才对得上——每层都 new 一遍会变成 O(n log n) 次分配。
func mergeSort(a []int) []int {
	out := slices.Clone(a)
	buf := make([]int, len(out))
	mergeSortRec(out, buf, 0, len(out))
	return out
}

func mergeSortRec(a, buf []int, lo, hi int) {
	if hi-lo <= 1 {
		return
	}
	mid := (lo + hi) / 2
	mergeSortRec(a, buf, lo, mid)
	mergeSortRec(a, buf, mid, hi)
	i, j, k := lo, mid, lo
	for i < mid && j < hi {
		if a[i] <= a[j] {
			buf[k] = a[i]
			i++
		} else {
			buf[k] = a[j]
			j++
		}
		k++
	}
	for ; i < mid; i, k = i+1, k+1 {
		buf[k] = a[i]
	}
	for ; j < hi; j, k = j+1, k+1 {
		buf[k] = a[j]
	}
	copy(a[lo:hi], buf[lo:hi]) // 写回原数组，下一层才读得到
}

// ---------- 快速排序 ----------
// 选一个基准（pivot），比它小的放左边、大的放右边，再对两边分别重复。
// 这里用「最后一个元素当基准」的 Lomuto 分区，最好懂，但已排序输入会退化成 O(n²)。
func quickSort(a []int) {
	if len(a) < 2 {
		return
	}
	p := a[len(a)-1]
	i := 0
	for j := 0; j < len(a)-1; j++ {
		if a[j] < p {
			a[i], a[j] = a[j], a[i]
			i++
		}
	}
	a[i], a[len(a)-1] = a[len(a)-1], a[i] // 基准归位：左边全 < p，右边全 > p
	quickSort(a[:i])
	quickSort(a[i+1:])
}

// ---------- 堆排序 ----------
// 先建大顶堆（堆顶最大），再把堆顶换到末尾、堆缩小一格、重新下滤。
// 和 Top-K 的堆区别：Top-K 只装 k 个候选；堆排要装全部 n 个，所以是 O(n log n)。
func heapSort(a []int) {
	for i := len(a)/2 - 1; i >= 0; i-- { // 建堆：从最后一个非叶节点往前下滤
		siftDown(a, i, len(a))
	}
	for end := len(a) - 1; end > 0; end-- {
		a[0], a[end] = a[end], a[0] // 最大的放到它最终的位置
		siftDown(a, 0, end)         // 剩下的部分重新维护堆
	}
}

func siftDown(a []int, i, n int) {
	for {
		l := 2*i + 1
		if l >= n {
			return
		}
		m := l
		if r := l + 1; r < n && a[r] > a[l] {
			m = r
		}
		if a[i] >= a[m] {
			return
		}
		a[i], a[m] = a[m], a[i]
		i = m
	}
}

// classicDemo：同一份小数组，四种算法各排一遍，再对账。
func classicDemo() {
	base := []int{5, 3, 8, 1, 9, 2, 7}
	fmt.Printf("\n⑧ 五种经典排序（计数排序见 ③），输入 %v\n", base)
	run := func(name string, f func([]int)) []int {
		x := slices.Clone(base)
		f(x)
		fmt.Printf("   %s → %v\n", name, x)
		return x
	}
	a1 := run("插入", insertionSort)
	a2 := run("归并", func(x []int) { copy(x, mergeSort(x)) })
	a3 := run("快排", quickSort)
	a4 := run("堆排", heapSort)

	// 快排第一次分区长什么样，用同一份数据单独展示
	x := slices.Clone(base)
	p := x[len(x)-1]
	i := 0
	for j := 0; j < len(x)-1; j++ {
		if x[j] < p {
			x[i], x[j] = x[j], x[i]
			i++
		}
	}
	x[i], x[len(x)-1] = x[len(x)-1], x[i]
	fmt.Printf("   快排第一次分区（pivot=%d）：%v → %v\n", p, base, x)

	ok := slices.Equal(a1, a2) && slices.Equal(a1, a3) && slices.Equal(a1, a4)
	fmt.Printf("   对账：四种算法结果一致 %v\n", ok)
}

// classicBench：n=1e4 和 n=1e6 各跑一遍。
// 插入排序在 1e6 上要 1e12 次量级，跳过——这个「跳过」本身就是结论。
func classicBench() {
	fmt.Println("\n⑨ 经典排序对比（随机 int，3 次取最快值）")
	for _, n := range []int{10_000, 1_000_000} {
		mk := func() []int {
			r := rand.New(rand.NewSource(int64(n)))
			x := make([]int, n)
			for i := range x {
				x[i] = r.Intn(n)
			}
			return x
		}
		reps := 3
		fmt.Printf("   n=%-8d", n)
		if n <= 10_000 {
			d := bench(reps, mk, insertionSort)
			fmt.Printf("插入 %6.1fms / ", dur(d))
		} else {
			fmt.Printf("插入 %8s / ", "跳过")
		}
		dMerge := bench(reps, mk, func(x []int) { copy(x, mergeSort(x)) })
		dQuick := bench(reps, mk, quickSort)
		dHeap := bench(reps, mk, heapSort)
		dGo := bench(reps, mk, slices.Sort)
		fmt.Printf("归并 %6.1fms / 快排 %6.1fms / 堆排 %6.1fms / slices.Sort %6.1fms\n",
			dur(dMerge), dur(dQuick), dur(dHeap), dur(dGo))
	}
	// 分配量：输入数组在测量窗口外造好（prep），窗口内只测排序自己分配的字节。
	// 每次都重新造随机数据，避免「第二次拿到已排好的数组」把快排逼进退化路径。
	var scratch []int
	prep := func() {
		r := rand.New(rand.NewSource(99))
		scratch = make([]int, 1_000_000)
		for i := range scratch {
			scratch[i] = r.Intn(1_000_000)
		}
	}
	fmt.Printf("   额外分配（n=1e6）：归并 %d B / 快排 %d B / 堆排 %d B\n",
		allocMin(3, prep, func() { _ = mergeSort(scratch) }),
		allocMin(3, prep, func() { quickSort(scratch) }),
		allocMin(3, prep, func() { heapSort(scratch) }))
}
