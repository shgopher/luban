package main

import (
	"errors"
	"fmt"
)

// Step 是一步本地事务和它的补偿。补偿产生新动作，不改写历史。
type Step struct {
	name     string
	attempts int // 执行重试次数；>1 就是向前恢复
	do       func() error
	undo     func() error
}

// run 顺序执行；某步重试耗尽仍失败，就逆序补偿已完成的步骤。
func run(steps []Step) (string, error) {
	done := make([]Step, 0, len(steps))
	for _, s := range steps {
		tries := s.attempts
		if tries < 1 {
			tries = 1
		}
		var err error
		for i := 1; i <= tries; i++ {
			if err = s.do(); err == nil {
				break
			}
			if i < tries {
				fmt.Printf("↻ %s 第 %d 次失败：%v\n", s.name, i, err)
			}
		}
		if err != nil {
			fmt.Printf("✗ %s 失败：%v\n", s.name, err)
			for i := len(done) - 1; i >= 0; i-- {
				if e := done[i].undo(); e != nil {
					fmt.Printf("⚠ %s 补偿失败：%v → 死信 + 告警\n", done[i].name, e)
					continue
				}
				fmt.Printf("↩ %s 已补偿\n", done[i].name)
			}
			return "COMPENSATED", err
		}
		done = append(done, s)
		fmt.Printf("✓ %s\n", s.name)
	}
	return "DONE", nil
}

func main() {
	fmt.Println("== 场景 1：第 3 步失败 ==")
	status, err := run([]Step{
		{name: "预订机票", do: func() error { return nil }, undo: func() error { return nil }},
		{name: "预订酒店", do: func() error { return nil }, undo: func() error { return nil }},
		{name: "租车", do: func() error { return errors.New("车辆已租完") }, undo: func() error { return nil }},
	})
	fmt.Printf("结果：%s / %v\n\n", status, err)

	fmt.Println("== 场景 2：补偿自己失败 ==")
	status, err = run([]Step{
		{name: "创建订单", do: func() error { return nil },
			undo: func() error { return errors.New("订单库主从延迟") }},
		{name: "核销优惠券", do: func() error { return errors.New("券已被核销") }, undo: func() error { return nil }},
	})
	fmt.Printf("结果：%s / %v\n\n", status, err)

	fmt.Println("== 场景 3：向前恢复 ==")
	try := 0
	status, err = run([]Step{
		{name: "支付", attempts: 3, do: func() error {
			try++
			if try < 3 {
				return errors.New("支付网关 503")
			}
			return nil
		}, undo: func() error { return nil }},
	})
	fmt.Printf("结果：%s / %v\n", status, err)
}
