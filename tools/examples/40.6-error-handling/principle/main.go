// 原理版：把「常态」和「意外」分开，只看两个问题——它会不会经常发生？它能不能在本函数内处理？
// 常态走 error 返回值，由调用方决定；意外立刻中断，交给边界兜住。
package main

import (
	"errors"
	"fmt"
)

// ErrNotFound 是「常态」：查不到是业务的正常结果，不是程序坏了。
var ErrNotFound = errors.New("not found")

// ValidationError 也是「常态」：用户传错参数，每天都会发生。
type ValidationError struct{ Field string }

func (e *ValidationError) Error() string { return "invalid " + e.Field }

// load 只处理常态；遇到程序自己都解释不了的状态，直接 panic（意外）。
func load(id string) error {
	if id == "" {
		return &ValidationError{Field: "id"} // 常态 ①：用户没传 id
	}
	if id == "bug" {
		panic("db connection is nil") // 意外：连接是 nil，程序自己坏了
	}
	if id != "9527" {
		return ErrNotFound // 常态 ②：查不到
	}
	return nil
}

// handle 把 error 按类型分派；没归类的错误一律当意外上抛。
func handle(id string) (code string) {
	defer func() {
		if r := recover(); r != nil {
			code = "500 unexpected:" + fmt.Sprint(r) // 边界兜住意外
		}
	}()
	if err := load(id); err != nil {
		var ve *ValidationError
		switch {
		case errors.As(err, &ve):
			return "400 " + ve.Error() // 用户的错：报给用户
		case errors.Is(err, ErrNotFound):
			return "404 " + err.Error() // 查不到：报给用户
		default:
			panic(err) // 没归类的错：当意外处理
		}
	}
	return "200 order-9527"
}

func main() {
	for _, id := range []string{"", "9527", "9999", "bug"} {
		fmt.Printf("id=%-6q -> %s\n", id, handle(id))
	}
}
