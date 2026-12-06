package main

import (
	"container/list"
	"testing"
)

var (
	benchSlice []item
	benchList  *list.List
	benchMap   map[int]int
	benchSkip  *skipList
	benchSum   int
	benchHit   int
)

const benchN = 1_000_000

func init() {
	benchSlice = make([]item, benchN)
	for i := range benchSlice {
		benchSlice[i] = item{i, i * 7919 % 100003}
	}
	benchList = list.New()
	for i := 0; i < benchN; i++ {
		benchList.PushBack(item{i, i * 7919 % 100003})
	}
	benchMap = make(map[int]int, benchN)
	benchSkip = newSkipList(42, 0.25)
	for i := 0; i < benchN; i++ {
		benchMap[i] = i
		benchSkip.Insert(i)
	}
}

func BenchmarkSliceSum1e6(b *testing.B) {
	b.ReportAllocs()
	s := 0
	for i := 0; i < b.N; i++ {
		for _, v := range benchSlice {
			s += v.score
		}
	}
	benchSum = s
}

func BenchmarkListSum1e6(b *testing.B) {
	b.ReportAllocs()
	s := 0
	for i := 0; i < b.N; i++ {
		for e := benchList.Front(); e != nil; e = e.Next() {
			s += e.Value.(item).score
		}
	}
	benchSum = s
}

// map 查 100 万次：每次一次哈希 + 一个桶内比较，指针跳 1–2 次。
func BenchmarkMapLookup1e6(b *testing.B) {
	b.ReportAllocs()
	hits := 0
	for i := 0; i < b.N; i++ {
		for j := 0; j < benchN; j++ {
			if _, ok := benchMap[j]; ok {
				hits++
			}
		}
	}
	benchHit = hits
}

// 跳表查 100 万次：从最高层往右走，比 map 多几次指针跳转。
func BenchmarkSkipSearch1e6(b *testing.B) {
	b.ReportAllocs()
	hits := 0
	for i := 0; i < b.N; i++ {
		for j := 0; j < benchN; j++ {
			if ok, _, _ := benchSkip.Search(j); ok {
				hits++
			}
		}
	}
	benchHit = hits
}

// 环形缓冲：固定容量数组 + 头尾下标，不用分配就能当队列用。
func BenchmarkRingPushPop1e6(b *testing.B) {
	b.ReportAllocs()
	const capacity = 1024
	buf := make([]item, capacity)
	head, tail := 0, 0
	total := 0
	for i := 0; i < b.N; i++ {
		for j := 0; j < benchN; j++ {
			if (tail+1)%capacity != head { // 留一个空位区分满/空
				buf[tail] = item{j, j}
				tail = (tail + 1) % capacity
			}
			if head != tail {
				total += buf[head].score
				head = (head + 1) % capacity
			}
		}
	}
	benchSum = total
}

// 同样的队列语义，用 container/list：每次入队一次分配，出队一次释放。
func BenchmarkListPushPop1e6(b *testing.B) {
	b.ReportAllocs()
	l := list.New()
	total := 0
	for i := 0; i < b.N; i++ {
		for j := 0; j < benchN; j++ {
			if l.Len() < 1024 {
				l.PushBack(item{j, j})
			}
			if e := l.Front(); e != nil {
				total += e.Value.(item).score
				l.Remove(e)
			}
		}
	}
	benchSum = total
}
