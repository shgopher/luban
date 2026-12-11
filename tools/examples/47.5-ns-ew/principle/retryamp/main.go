// 重试放大：三层都「失败重试 3 次」，一次用户请求会打到最下游多少次？
package main

import (
	"errors"
	"fmt"
)

const retries = 3 // 每层最多重试 3 次 = 最多 4 次尝试（1 次原始 + 3 次重试）

var leafCalls int

// 最下游：库存服务，每次都超时。
func leaf() error {
	leafCalls++
	return errors.New("库存服务超时")
}

// 一层服务：最多尝试 1 + retries 次，不做退避（把问题简化到只剩放大倍数）。
func callWithRetry(next func() error) error {
	var err error
	for i := 0; i <= retries; i++ {
		if err = next(); err == nil {
			return nil
		}
	}
	return err
}

func svcC() error { return callWithRetry(leaf) } // C 调库存
func svcB() error { return callWithRetry(svcC) } // B 调 C
func svcA() error { return callWithRetry(svcB) } // 网关调 A

func main() {
	leafCalls = 0
	_ = svcA()
	fmt.Printf("每层都重试 3 次：1 个用户请求 → 最下游被调用 %d 次\n", leafCalls)

	leafCalls = 0
	_ = callWithRetry(leaf) // 只在入口重试，内层快速失败
	fmt.Printf("只在入口重试 3 次：1 个用户请求 → 最下游被调用 %d 次\n", leafCalls)
}
