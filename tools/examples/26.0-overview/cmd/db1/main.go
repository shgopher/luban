package main

import (
	"context"
	"fmt"

	"luban260/domain"
	"luban260/infra/db1"
	"luban260/usecase"
)

func main() {
	svc := usecase.Service{Repo: db1.New()} // 唯一的「用谁」决定在这里
	o, err := svc.Place(context.Background(), domain.Order{ID: "o-1", Amount: 10000, Level: domain.Gold})
	if err != nil {
		panic(err)
	}
	fmt.Printf("组装点 db1：应付 %d 分\n", o.Payable)
}
