package main

import (
	"sync"
	"sync/atomic"
	"time"
)

// fakeDB 模拟一个连接池：这里只记一个连接数，真实系统里是一次 TCP 握手 + 鉴权。
type fakeDB struct{ conns int }

var (
	dbOnce    sync.Once
	dbInst    *fakeDB
	onceOpens int32 // 初始化函数真正执行了几次
)

// DB 是进程内唯一实例。sync.Once 保证：无论多少 goroutine 同时进来，
// 初始化只做一次，其余 goroutine 阻塞到初始化完成，不会拿到半成品。
func DB() *fakeDB {
	dbOnce.Do(func() {
		atomic.AddInt32(&onceOpens, 1)
		time.Sleep(10 * time.Millisecond) // 模拟建连接池：慢，竞争窗口足够宽
		dbInst = &fakeDB{conns: 10}
	})
	return dbInst
}

var (
	dbUnsafe    *fakeDB
	unsafeOpens int32
)

// DBUnsafe 是「先看看是不是 nil」的经典写法：检查与赋值之间有一整个慢操作那么宽的窗口。
func DBUnsafe() *fakeDB {
	if dbUnsafe == nil {
		atomic.AddInt32(&unsafeOpens, 1)
		time.Sleep(10 * time.Millisecond)
		dbUnsafe = &fakeDB{conns: 10}
	}
	return dbUnsafe
}

// 初始化完成后的读路径：三种写法。plainVal 模拟已经建好的实例。
type client struct{ addr string }

var (
	readOnce   sync.Once
	readOnceV  *client
	readPlain  = &client{addr: "x"}
	readMu     sync.RWMutex
	readAtomic atomic.Pointer[client]
)

func init() {
	readOnce.Do(func() { readOnceV = readPlain })
	readAtomic.Store(readPlain)
}
