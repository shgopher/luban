// 契约不兼容的插件：SPI 是 v2，宿主是 v1，应被拒绝加载。
package main

import "example.com/luban/378/contract"

var SPI = "notify/v2"

type bad struct{}

func (bad) Name() string                 { return "bad" }
func (bad) Handle(to, msg string) string { return "bad" }
var Impl contract.Plugin = bad{}
