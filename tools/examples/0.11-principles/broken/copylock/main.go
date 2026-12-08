package main

import (
	"fmt"
	"sync"
)

type Counter struct {
	sync.Mutex
	n int
}

func (c *Counter) Inc() { c.Lock(); c.n++; c.Unlock() }

func main() {
	c := Counter{}
	c.Inc()
	c2 := c // 复制了一个可能已加锁的互斥量
	fmt.Println(c.n, c2.n)
}
