package main

import (
	"fmt"
	"runtime"
	"sort"
	"sync"
	"time"
)

const n = 10_000_000

var (
	sortedArr []int64         // 已排序：sortedArr[i] = 2*i
	keys      []int64         // 1000 个用来查的 key，全部存在
	idxMap    map[int64]int32 // 值 → 下标，单独建，便于测它的内存
	dataOnce  sync.Once
)

// ensureData 只建一次数据：main 与 benchmark 共用。
func ensureData() {
	dataOnce.Do(func() {
		sortedArr = make([]int64, n)
		for i := 0; i < n; i++ {
			sortedArr[i] = int64(2 * i)
		}
		keys = make([]int64, 1000)
		for i := range keys {
			keys[i] = int64(2 * (i * 9973 % n)) // 9973 与 n 互质，打散分布
		}
	})
}

// lowerBound 手写二分：返回第一个 a[i] >= x 的下标，全小于 x 时返回 len(a)。
func lowerBound(a []int, x int) int {
	lo, hi := 0, len(a)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1) // 无符号右移，避免 lo+hi 溢出成负
		if a[mid] < x {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

// upperBound：返回第一个 a[i] > x 的下标。两者相减 = x 的出现次数。
func upperBound(a []int, x int) int {
	lo, hi := 0, len(a)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if a[mid] <= x {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

// buggyEqual 是教科书式「找到就返回」：重复元素时可能返回中间那个。
func buggyEqual(a []int, x int) int {
	lo, hi := 0, len(a)-1
	for lo <= hi {
		mid := (lo + hi) / 2
		if a[mid] == x {
			return mid
		}
		if a[mid] < x {
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	return -1
}

// sortSearchInt64 用标准库 sort.Search 写同一个 lowerBound，作为对照。
func sortSearchInt64(a []int64, x int64) int {
	return sort.Search(len(a), func(i int) bool { return a[i] >= x })
}

// buildMap 建「值 → 下标」的哈希索引。
func buildMap() {
	idxMap = make(map[int64]int32, n)
	for i := 0; i < n; i++ {
		idxMap[sortedArr[i]] = int32(i)
	}
}

func readHeap() uint64 {
	runtime.GC()
	var s runtime.MemStats
	runtime.ReadMemStats(&s)
	return s.HeapAlloc
}

func main() {
	ensureData()
	fmt.Println("go1.27.1 darwin/arm64 / Apple M1")
	fmt.Println()
	fmt.Println("== ① 边界语义：同一份数据，四种写法给出不同答案 ==")
	a := []int{1, 3, 3, 3, 5, 8}
	fmt.Printf("%4s %10s %10s %14s %12s %6s\n", "x", "lowerBound", "upperBound", "sort.SearchInts", "buggyEqual", "存在")
	for _, x := range []int{0, 1, 3, 4, 5, 8, 9} {
		lb := lowerBound(a, x)
		ub := upperBound(a, x)
		si := sort.SearchInts(a, x)
		exists := "否"
		if lb < len(a) && a[lb] == x {
			exists = "是"
		}
		fmt.Printf("%4d %10d %10d %14d %12d %6s\n", x, lb, ub, si, buggyEqual(a, x), exists)
	}
	fmt.Println("注：lowerBound 与 sort.SearchInts 都是插入点；还要再判 a[i]==x 才算存在")
	fmt.Printf("x=3 出现次数 = upperBound-lowerBound = %d\n", upperBound(a, 3)-lowerBound(a, 3))

	fmt.Println()
	fmt.Println("== ② 越界：把插入点当下标用 ==")
	func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Printf("a[sort.SearchInts(a,9)] 直接 panic：%v\n", r)
			}
		}()
		_ = a[sort.SearchInts(a, 9)] // 9 比所有元素都大 → 返回 6，越界
	}()

	fmt.Println()
	fmt.Println("== ③ 同一份 1e7 数据，连跑 6 轮、每轮 1000 次查询 ==")
	var p, q int
	base := readHeap()
	buildMap()
	mapMB := float64(readHeap()-base) / 1e6
	fmt.Printf("%4s %14s %14s\n", "轮次", "二分 ns/次", "map ns/次")
	for round := 1; round <= 6; round++ {
		t0 := time.Now()
		p = 0
		for i := 0; i < 1000; i++ {
			lo, hi := 0, n
			for lo < hi {
				mid := int(uint(lo+hi) >> 1)
				if sortedArr[mid] < keys[i] {
					lo = mid + 1
				} else {
					hi = mid
				}
			}
			p += lo
		}
		bin := time.Since(t0)

		t0 = time.Now()
		q = 0
		for i := 0; i < 1000; i++ {
			q += int(idxMap[keys[i]])
		}
		mp := time.Since(t0)
		fmt.Printf("%4d %14.0f %14.0f\n", round,
			float64(bin.Nanoseconds())/1000, float64(mp.Nanoseconds())/1000)
	}
	fmt.Printf("校验命中位置一致：二分 %d，map %d\n", p/1000, q/1000)
	fmt.Printf("数组本体 %.0f MB；map 建表额外占 %.0f MB（%.1f B/条）\n",
		float64(n*8)/1e6, mapMB, mapMB*1e6/float64(n))

	fmt.Println()
	btreeDemo()
	lsmDemo()
	invertedDemo()
}
