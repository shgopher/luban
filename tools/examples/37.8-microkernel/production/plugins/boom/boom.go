// 会崩的插件：Handle 里 panic，验证宿主的 recover 兜底。
package main

import "example.com/luban/378/contract"

var SPI = contract.SPI

type boom struct{}

func (boom) Name() string                 { return "boom" }
func (boom) Handle(to, msg string) string { panic("simulated timeout") }
var Impl contract.Plugin = boom{}
