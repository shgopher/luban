// 生产插件：编译成 .so，导出 SPI 常量与 Impl 变量给宿主 Lookup。
package main

import (
	"fmt"

	"example.com/luban/378/contract"
)

var SPI = contract.SPI

type email struct{}

func (email) Name() string                        { return "email" }
func (email) Handle(to, msg string) string        { return "email -> " + to + ": " + msg }
var Impl contract.Plugin = email{}

func init() { fmt.Println("[email.so init] registered") }
