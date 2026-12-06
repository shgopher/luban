package main

import "sync"

func sumSerial(a []int64) int64 {
	var s int64
	for _, v := range a {
		s += v
	}
	return s
}

// sumParallel 切成 p 片各自求和再合并：片与片之间没有依赖，合并只要一次加法。
func sumParallel(a []int64, p int) int64 {
	part := (len(a) + p - 1) / p
	res := make([]int64, p)
	var wg sync.WaitGroup
	for i := 0; i < p; i++ {
		lo, hi := i*part, min((i+1)*part, len(a))
		if lo >= hi {
			continue
		}
		wg.Add(1)
		go func(i int, seg []int64) {
			defer wg.Done()
			var s int64
			for _, v := range seg {
				s += v
			}
			res[i] = s // 每个分片只写自己的槽，合并时不需要锁
		}(i, a[lo:hi])
	}
	wg.Wait()
	var s int64
	for _, v := range res {
		s += v
	}
	return s
}
