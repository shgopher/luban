// ④ 最外圈：组装点。全程序只有这里知道「用哪个具体仓库、哪个时钟」。
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"clean262/principle/adapter"
	"clean262/principle/entity"
	"clean262/principle/usecase"
)

func main() {
	dir, err := os.MkdirTemp("", "clean-26.3-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "orders.jsonl")
	clock := adapter.FixedClock{T: time.Date(2026, 10, 24, 15, 0, 0, 0, time.UTC)}

	// 先放一条 CREATED 订单进文件（真实落盘）。
	repo := &adapter.FileOrderRepo{Path: path}
	if err := repo.Save(context.Background(),
		&entity.Order{ID: "A1001", Amount: 9900, Status: "CREATED"}); err != nil {
		panic(err)
	}

	// 组装点：换成 FailingRepo 只改这一行，②层 usecase 一个字不动。
	uc := usecase.NewPayOrder(repo, clock)

	got, err := uc.Handle(context.Background(), usecase.PayCommand{OrderID: "A1001"})
	fmt.Printf("① 首次支付：%+v err=%v\n", got, err)
	_, err = uc.Handle(context.Background(), usecase.PayCommand{OrderID: "A1001"})
	fmt.Printf("② 重复支付：err=%v\n", err)
	_, err = uc.Handle(context.Background(), usecase.PayCommand{OrderID: "B404"})
	fmt.Printf("③ 订单不存在：err=%v\n", err)

	uc2 := usecase.NewPayOrder(&adapter.FailingRepo{Err: errors.New("磁盘只读")}, clock)
	_, err = uc2.Handle(context.Background(), usecase.PayCommand{OrderID: "A1001"})
	fmt.Printf("④ 换实现后：err=%v（业务代码零改动）\n", err)
}
