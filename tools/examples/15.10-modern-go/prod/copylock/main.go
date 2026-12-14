// Command copylock 故意让方法接收者复制含 Mutex 的结构，供 go vet 抓现行。
// 只在示例区运行；生产代码要改成指针接收者。
package main

import (
	"fmt"
	"sync"
)

type counter struct {
	mu sync.Mutex
	n  int
}

func (c counter) inc() { // 值接收者：调用时会复制 mutex
	c.mu.Lock()
	c.n++
	c.mu.Unlock()
}

func main() {
	var c counter
	c.inc()
	fmt.Println("n =", c.n)
}
