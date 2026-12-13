// 反例：另一个模块想直接复用目录的 domain 类型。Go 的 internal 规则会拒绝。
package main

import _ "example.com/luban291/production/internal/catalog"

func main() {}
