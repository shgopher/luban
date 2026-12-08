package main

import (
	"context"
	"errors"
	"fmt"
)

type User struct{ Name string }

var ErrNotFound = errors.New("user not found")

type UserStore interface {
	Get(ctx context.Context, id string) (*User, error)
}

// badStore 把「找不到」实现成 (nil, nil)，收窄了接口约定。
type badStore struct{}

func (badStore) Get(context.Context, string) (*User, error) { return nil, nil }

// goodStore 遵守约定：找不到就返回 ErrNotFound。
type goodStore struct{}

func (goodStore) Get(context.Context, string) (*User, error) { return nil, ErrNotFound }

func main() {
	var s UserStore = badStore{}
	u, err := s.Get(context.Background(), "u1")
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println("user:", u.Name) // 调用方以为成功，u 是 nil
}
