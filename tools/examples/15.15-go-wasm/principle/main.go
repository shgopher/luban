//go:build js && wasm

package main

import "syscall/js"

func main() {
	js.Global().Set("goAdd", js.FuncOf(func(_ js.Value, args []js.Value) any {
		return args[0].Int() + args[1].Int()
	}))
	js.Global().Set("goEcho", js.FuncOf(func(_ js.Value, args []js.Value) any {
		return "echo:" + args[0].String()
	}))
	select {} // 让 Go 运行时活着，等待 JS 调用导出的函数
}
