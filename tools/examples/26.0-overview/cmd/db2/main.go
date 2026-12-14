package main

import (
	"context"
	"fmt"

	"luban260/domain"
	"luban260/infra/db2"
	"luban260/usecase"
)

func main() {
	svc := usecase.Service{Repo: db2.New()} // 只换这一行，业务文件不动
	o, err := svc.Place(context.Background(), domain.Order{ID: "o-1", Amount: 10000, Level: domain.Gold})
	if err != nil {
		panic(err)
	}
	fmt.Printf("组装点 db2：应付 %d 分\n", o.Payable)
}
