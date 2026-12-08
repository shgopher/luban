package main

import (
	"errors"
	"fmt"
	"time"
)

// Retry 是 Control：试几次、每次等多久，与业务无关。
type Retry struct {
	Attempts int
	Base     time.Duration
}

func (r Retry) Do(op func() error) error {
	var err error
	for i := 0; i < r.Attempts; i++ {
		if err = op(); err == nil {
			return nil
		}
		if i == r.Attempts-1 {
			break
		}
		time.Sleep(r.Base << i) // 100ms、200ms：每次翻倍，即指数退避
	}
	return err
}

func runRetry() {
	r := Retry{Attempts: 3, Base: 100 * time.Millisecond}
	var calls int
	start := time.Now()

	// 业务只提供 Logic：前两次通道超时，第三次成功。
	err := r.Do(func() error {
		calls++
		if calls < 3 {
			return errors.New("通道超时")
		}
		return nil
	})

	fmt.Printf("扣款：调用了 %d 次，耗时 %v，err=%v\n",
		calls, time.Since(start).Round(time.Millisecond), err)
}
