package main

import (
	"context"
	"fmt"

	"luban260/direct/service"
	"luban260/domain"
	"luban260/infra/db1"
)

func main() {
	svc := service.Service{Repo: db1.New()}
	o, err := svc.Place(context.Background(), domain.Order{ID: "o-1", Amount: 10000, Level: domain.Gold})
	if err != nil {
		panic(err)
	}
	fmt.Printf("直连 db1：应付 %d 分\n", o.Payable)
}
